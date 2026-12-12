package catalog

// AI layer: a vision model (OpenAI or Gemini, chosen by the superadmin) that checks whether a scraped
// cover really is this game's box art and whether a screenshot really is gameplay of this game.
// Keys live only on the server (DataDir/ai.json, mode 0600, or OPENAI_API_KEY / GEMINI_API_KEY);
// the admin API never returns them, only whether one is set and its last 4 characters.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // decoders for image.Decode
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	ProviderOpenAI = "openai"
	ProviderGemini = "gemini"

	defaultOpenAIModel = "gpt-4.1-mini"
	defaultGeminiModel = "gemini-2.5-flash"
)

// AIConfig is what the superadmin sets in the "Revisão por IA" tab.
type AIConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"` // openai | gemini
	// Keys are never sent back to the browser (see AIConfigView).
	OpenAIKey   string `json:"openaiKey,omitempty"`
	GeminiKey   string `json:"geminiKey,omitempty"`
	OpenAIModel string `json:"openaiModel,omitempty"`
	GeminiModel string `json:"geminiModel,omitempty"`
	// AutoReview reviews new and changed images after every scraper run.
	AutoReview bool `json:"autoReview"`
	// MinConfidence (0..1): an image is accepted only when the model is at least this sure.
	MinConfidence float64 `json:"minConfidence"`
	// MaxShots = gameplay screenshots kept per game; MaxCandidates = images judged per game/cover at most.
	MaxShots      int       `json:"maxShots"`
	MaxCandidates int       `json:"maxCandidates"`
	UpdatedAt     time.Time `json:"updatedAt,omitempty"`
}

func (c AIConfig) withDefaults() AIConfig {
	if c.Provider != ProviderGemini {
		c.Provider = ProviderOpenAI
	}
	if c.OpenAIModel == "" {
		c.OpenAIModel = defaultOpenAIModel
	}
	if c.GeminiModel == "" {
		c.GeminiModel = defaultGeminiModel
	}
	if c.MinConfidence <= 0 || c.MinConfidence > 1 {
		c.MinConfidence = 0.6
	}
	if c.MaxShots <= 0 {
		c.MaxShots = 4
	}
	c.MaxShots = min(c.MaxShots, 8)
	if c.MaxCandidates <= 0 {
		c.MaxCandidates = 6
	}
	c.MaxCandidates = min(c.MaxCandidates, 12)
	return c
}

func (c AIConfig) key() string {
	if c.Provider == ProviderGemini {
		return c.GeminiKey
	}
	return c.OpenAIKey
}

func (c AIConfig) model() string {
	if c.Provider == ProviderGemini {
		return c.GeminiModel
	}
	return c.OpenAIModel
}

// Ready = enabled, with a key for the chosen provider.
func (c AIConfig) Ready() bool { return c.Enabled && c.key() != "" }

// AIConfigView is the config as the admin sees it (no keys).
type AIConfigView struct {
	Enabled       bool      `json:"enabled"`
	Provider      string    `json:"provider"`
	OpenAIModel   string    `json:"openaiModel"`
	GeminiModel   string    `json:"geminiModel"`
	AutoReview    bool      `json:"autoReview"`
	MinConfidence float64   `json:"minConfidence"`
	MaxShots      int       `json:"maxShots"`
	MaxCandidates int       `json:"maxCandidates"`
	OpenAIKey     KeyInfo   `json:"openaiKey"`
	GeminiKey     KeyInfo   `json:"geminiKey"`
	Ready         bool      `json:"ready"`
	UpdatedAt     time.Time `json:"updatedAt,omitempty"`
}

type KeyInfo struct {
	Set  bool   `json:"set"`
	Hint string `json:"hint,omitempty"` // last 4 characters
	Env  bool   `json:"env,omitempty"`  // comes from the server environment
}

func keyInfo(k, env string) KeyInfo {
	if k == "" {
		return KeyInfo{}
	}
	ki := KeyInfo{Set: true, Env: k == env && env != ""}
	if len(k) > 8 {
		ki.Hint = k[len(k)-4:]
	}
	return ki
}

func (c AIConfig) view() AIConfigView {
	return AIConfigView{Enabled: c.Enabled, Provider: c.Provider, OpenAIModel: c.OpenAIModel, GeminiModel: c.GeminiModel,
		AutoReview: c.AutoReview, MinConfidence: c.MinConfidence, MaxShots: c.MaxShots, MaxCandidates: c.MaxCandidates,
		OpenAIKey: keyInfo(c.OpenAIKey, os.Getenv("OPENAI_API_KEY")), GeminiKey: keyInfo(c.GeminiKey, os.Getenv("GEMINI_API_KEY")),
		Ready: c.Ready(), UpdatedAt: c.UpdatedAt}
}

// AIConfigPatch is a PUT body: nil fields stay as they are. A key "" keeps the saved key; "-" erases it.
type AIConfigPatch struct {
	Enabled       *bool    `json:"enabled"`
	Provider      *string  `json:"provider"`
	OpenAIKey     *string  `json:"openaiKey"`
	GeminiKey     *string  `json:"geminiKey"`
	OpenAIModel   *string  `json:"openaiModel"`
	GeminiModel   *string  `json:"geminiModel"`
	AutoReview    *bool    `json:"autoReview"`
	MinConfidence *float64 `json:"minConfidence"`
	MaxShots      *int     `json:"maxShots"`
	MaxCandidates *int     `json:"maxCandidates"`
}

func (p AIConfigPatch) apply(c AIConfig) (AIConfig, error) {
	if p.Provider != nil {
		if *p.Provider != ProviderOpenAI && *p.Provider != ProviderGemini {
			return c, fmt.Errorf("provedor inválido: %s (use openai ou gemini)", *p.Provider)
		}
		c.Provider = *p.Provider
	}
	key := func(dst *string, v *string) {
		if v == nil {
			return
		}
		switch k := strings.TrimSpace(*v); k {
		case "":
		case "-":
			*dst = ""
		default:
			*dst = k
		}
	}
	key(&c.OpenAIKey, p.OpenAIKey)
	key(&c.GeminiKey, p.GeminiKey)
	if p.OpenAIModel != nil {
		c.OpenAIModel = strings.TrimSpace(*p.OpenAIModel)
	}
	if p.GeminiModel != nil {
		c.GeminiModel = strings.TrimSpace(*p.GeminiModel)
	}
	if p.Enabled != nil {
		c.Enabled = *p.Enabled
	}
	if p.AutoReview != nil {
		c.AutoReview = *p.AutoReview
	}
	if p.MinConfidence != nil {
		c.MinConfidence = *p.MinConfidence
	}
	if p.MaxShots != nil {
		c.MaxShots = *p.MaxShots
	}
	if p.MaxCandidates != nil {
		c.MaxCandidates = *p.MaxCandidates
	}
	c = c.withDefaults()
	if c.Enabled && c.key() == "" {
		return c, errors.New("informe a chave do provedor escolhido antes de ativar a IA")
	}
	return c, nil
}

// aiConfigStore persists the config in DataDir/ai.json (0600). Environment keys fill empty slots.
type aiConfigStore struct {
	mu   sync.Mutex
	path string
	cfg  AIConfig
}

func (st *aiConfigStore) load(dir string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.path = filepath.Join(dir, "ai.json")
	var c AIConfig
	if b, err := os.ReadFile(st.path); err == nil {
		_ = json.Unmarshal(b, &c)
	} else if p := strings.ToLower(os.Getenv("AI_PROVIDER")); p != "" {
		// first boot: the environment may already choose a provider and enable it
		c.Provider = p
		c.Enabled = envBool("AI_REVIEW_ENABLED", false)
		c.AutoReview = envBool("AI_AUTO_REVIEW", false)
	}
	if c.OpenAIKey == "" {
		c.OpenAIKey = os.Getenv("OPENAI_API_KEY")
	}
	if c.GeminiKey == "" {
		c.GeminiKey = os.Getenv("GEMINI_API_KEY")
	}
	st.cfg = c.withDefaults()
}

func (st *aiConfigStore) get() AIConfig {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cfg
}

func (st *aiConfigStore) update(p AIConfigPatch) (AIConfig, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	next, err := p.apply(st.cfg)
	if err != nil {
		return st.cfg, err
	}
	next.UpdatedAt = time.Now()
	if st.path != "" {
		if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
			return st.cfg, err
		}
		b, _ := json.MarshalIndent(next, "", "  ")
		tmp := st.path + ".tmp"
		if err := os.WriteFile(tmp, b, 0o600); err != nil {
			return st.cfg, err
		}
		if err := os.Rename(tmp, st.path); err != nil {
			return st.cfg, err
		}
	}
	st.cfg = next
	return next, nil
}

// ---------------------------------------------------------------------------
// Provider calls
// ---------------------------------------------------------------------------

// aiImage is an image ready to send to the model (downscaled JPEG when possible).
type aiImage struct {
	Mime string
	Data []byte
	W, H int // original size, 0 when unknown
}

type aiUsage struct{ In, Out int }

// ErrAIQuota = the provider refused for rate limit / quota: the review run pauses instead of failing every item.
var ErrAIQuota = errors.New("limite ou cota do provedor de IA")

type aiHTTPError struct {
	Status int
	Body   string
}

func (e *aiHTTPError) Error() string {
	msg := e.Body
	// OpenAI and Gemini both answer {"error":{"message":...}}
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(e.Body), &body) == nil && body.Error.Message != "" {
		msg = body.Error.Message
	}
	return fmt.Sprintf("provedor de IA respondeu %d: %s", e.Status, shorten(strings.TrimSpace(msg), 300))
}

// aiAsk sends a prompt (+ optional image) and decodes the model's JSON answer into out.
func (s *Service) aiAsk(ctx context.Context, cfg AIConfig, system, prompt string, img *aiImage, out any) (aiUsage, error) {
	var (
		text  string
		usage aiUsage
		err   error
	)
	for attempt := 0; attempt < 3; attempt++ {
		if cfg.Provider == ProviderGemini {
			text, usage, err = s.geminiCall(ctx, cfg, system, prompt, img)
		} else {
			text, usage, err = s.openAICall(ctx, cfg, system, prompt, img)
		}
		var he *aiHTTPError
		if err == nil || !errors.As(err, &he) || (he.Status != 429 && he.Status < 500) {
			break
		}
		select { // 429 / 5xx: back off and retry
		case <-ctx.Done():
			return usage, ctx.Err()
		case <-time.After(time.Duration(2+attempt*6) * time.Second):
		}
	}
	s.recordAIUsage(usage, err)
	if err != nil {
		var he *aiHTTPError
		if errors.As(err, &he) && he.Status == 429 {
			return usage, fmt.Errorf("%w: %v", ErrAIQuota, err)
		}
		return usage, err
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```")
	text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	if i, j := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}'); i >= 0 && j > i {
		text = text[i : j+1]
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		return usage, fmt.Errorf("resposta da IA não é JSON: %s", shorten(text, 200))
	}
	return usage, nil
}

func (s *Service) aiPost(ctx context.Context, u string, hdr http.Header, body any) ([]byte, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header[k] = v
	}
	ctx2, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	resp, err := s.client.Do(req.WithContext(ctx2))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, &aiHTTPError{Status: resp.StatusCode, Body: string(raw)}
	}
	return raw, nil
}

func (s *Service) openAICall(ctx context.Context, cfg AIConfig, system, prompt string, img *aiImage) (string, aiUsage, error) {
	content := []map[string]any{{"type": "text", "text": prompt}}
	if img != nil {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{
			"url": "data:" + img.Mime + ";base64," + base64.StdEncoding.EncodeToString(img.Data), "detail": "low"}})
	}
	body := map[string]any{
		"model": cfg.OpenAIModel,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": content},
		},
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, err := s.aiPost(ctx, s.cfg.OpenAIAPI+"/chat/completions", http.Header{"Authorization": {"Bearer " + cfg.OpenAIKey}}, body)
	if err != nil {
		return "", aiUsage{}, err
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || len(r.Choices) == 0 {
		return "", aiUsage{}, fmt.Errorf("resposta inesperada da OpenAI: %s", shorten(string(raw), 200))
	}
	u := aiUsage{In: r.Usage.Prompt, Out: r.Usage.Completion}
	if r.Choices[0].Message.Refusal != "" {
		return "", u, errors.New("a OpenAI recusou: " + r.Choices[0].Message.Refusal)
	}
	return r.Choices[0].Message.Content, u, nil
}

func (s *Service) geminiCall(ctx context.Context, cfg AIConfig, system, prompt string, img *aiImage) (string, aiUsage, error) {
	parts := []map[string]any{{"text": prompt}}
	if img != nil {
		parts = append(parts, map[string]any{"inline_data": map[string]string{
			"mime_type": img.Mime, "data": base64.StdEncoding.EncodeToString(img.Data)}})
	}
	body := map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": system}}},
		"contents":          []map[string]any{{"role": "user", "parts": parts}},
		"generationConfig":  map[string]any{"responseMimeType": "application/json", "temperature": 0},
	}
	u := s.cfg.GeminiAPI + "/models/" + cfg.GeminiModel + ":generateContent"
	raw, err := s.aiPost(ctx, u, http.Header{"X-Goog-Api-Key": {cfg.GeminiKey}}, body)
	if err != nil {
		return "", aiUsage{}, err
	}
	var r struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		Usage struct {
			Prompt     int `json:"promptTokenCount"`
			Candidates int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", aiUsage{}, fmt.Errorf("resposta inesperada do Gemini: %s", shorten(string(raw), 200))
	}
	us := aiUsage{In: r.Usage.Prompt, Out: r.Usage.Candidates}
	if r.PromptFeedback.BlockReason != "" {
		return "", us, errors.New("o Gemini bloqueou: " + r.PromptFeedback.BlockReason)
	}
	if len(r.Candidates) == 0 {
		return "", us, errors.New("o Gemini não respondeu")
	}
	var sb strings.Builder
	for _, p := range r.Candidates[0].Content.Parts {
		sb.WriteString(p.Text)
	}
	return sb.String(), us, nil
}

// aiModels lists the models of a provider that can answer with images (for the admin's model picker).
func (s *Service) aiModels(ctx context.Context, provider, key string) ([]string, error) {
	if key == "" {
		return nil, errors.New("sem chave para este provedor")
	}
	var (
		u   string
		hdr = http.Header{}
	)
	if provider == ProviderGemini {
		u = s.cfg.GeminiAPI + "/models?pageSize=200"
		hdr.Set("X-Goog-Api-Key", key)
	} else {
		u = s.cfg.OpenAIAPI + "/models"
		hdr.Set("Authorization", "Bearer "+key)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name    string   `json:"name"`
			Methods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if e := s.getJSON(ctx, u, hdr, 4<<20, &body); e != nil {
		return nil, errors.New(e.Detail)
	}
	var out []string
	for _, m := range body.Data {
		id := strings.ToLower(m.ID)
		if (strings.HasPrefix(id, "gpt-") || strings.HasPrefix(id, "o")) && !strings.Contains(id, "audio") &&
			!strings.Contains(id, "realtime") && !strings.Contains(id, "tts") && !strings.Contains(id, "transcribe") &&
			!strings.Contains(id, "search") && !strings.Contains(id, "image") && !strings.Contains(id, "embedding") {
			out = append(out, m.ID)
		}
	}
	for _, m := range body.Models {
		name := strings.TrimPrefix(m.Name, "models/")
		gen := false
		for _, x := range m.Methods {
			gen = gen || x == "generateContent"
		}
		if gen && strings.HasPrefix(name, "gemini") && !strings.Contains(name, "embedding") && !strings.Contains(name, "tts") &&
			!strings.Contains(name, "image") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ---------------------------------------------------------------------------
// Image preparation
// ---------------------------------------------------------------------------

const aiMaxSide = 768

var errSVG = errors.New("imagem vetorial (SVG): é logo/ícone, não capa nem gameplay")

// prepareAIImage reads a stored blob and makes it small: JPEG/PNG/GIF are decoded, downscaled to
// aiMaxSide and re-encoded as JPEG; WebP/AVIF (no stdlib decoder) go as they are when small enough.
func prepareAIImage(path, contentType string) (*aiImage, error) {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if strings.Contains(ct, "svg") {
		return nil, errSVG
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(b[:min(len(b), 512)], []byte("<svg")) {
		return nil, errSVG
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		switch {
		case ct == "image/webp" || ct == "image/avif" || ct == "image/jpeg" || ct == "image/png":
			if len(b) > 4<<20 {
				return nil, errors.New("imagem grande demais para enviar à IA sem converter")
			}
			w, h := webpSize(b)
			return &aiImage{Mime: ct, Data: b, W: w, H: h}, nil
		default:
			return nil, fmt.Errorf("formato de imagem não suportado (%s)", ct)
		}
	}
	bd := src.Bounds()
	w, h := bd.Dx(), bd.Dy()
	dst := downscale(src, aiMaxSide)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return &aiImage{Mime: "image/jpeg", Data: buf.Bytes(), W: w, H: h}, nil
}

// downscale shrinks img so its longest side is at most max (box filter, good enough to judge content).
func downscale(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return img
	}
	nw, nh := max, h*max/w
	if h > w {
		nw, nh = w*max/h, max
	}
	nw, nh = maxInt(nw, 1), maxInt(nh, 1)
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0, y1 := b.Min.Y+y*h/nh, b.Min.Y+(y+1)*h/nh
		for x := 0; x < nw; x++ {
			x0, x1 := b.Min.X+x*w/nw, b.Min.X+(x+1)*w/nw
			var r, g, bl, a, n uint64
			// sample at most 4x4 pixels per output pixel
			sy, sx := maxInt((y1-y0)/4, 1), maxInt((x1-x0)/4, 1)
			for yy := y0; yy < maxInt(y1, y0+1); yy += sy {
				for xx := x0; xx < maxInt(x1, x0+1); xx += sx {
					cr, cg, cb, ca := img.At(xx, yy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(a/n>>8)
		}
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// webpSize reads the canvas size of a WebP (VP8X/VP8/VP8L); 0,0 when unknown.
func webpSize(b []byte) (int, int) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0
	}
	switch string(b[12:16]) {
	case "VP8X":
		w := 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
		h := 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
		return w, h
	case "VP8 ":
		return int(b[26]) | int(b[27]&0x3f)<<8, int(b[28]) | int(b[29]&0x3f)<<8 // (| and << bind as expected)
	case "VP8L":
		bits := uint32(b[21]) | uint32(b[22])<<8 | uint32(b[23])<<16 | uint32(b[24])<<24
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
	}
	return 0, 0
}
