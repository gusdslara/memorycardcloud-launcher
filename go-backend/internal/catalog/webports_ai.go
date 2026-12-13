package catalog

// AI check of the web ports: is each one a real port of the game (decomp, recomp, port of the released source,
// faithful engine reimplementation that loads the original data) or a remake / clone / fan replica?
//
// The list of web ports lives in the front-end (src/lib/data/webPorts.ts), so the admin page sends it when it
// starts a run. For each port the bot reads the GitHub repository (description, topics, README) and the play page
// (title, description, visible text), asks the configured provider (OpenAI or Gemini, same config as the image
// review) and keeps the verdict in state.AI.WebPorts. The site and the app hide what GET /api/catalog/webports
// marks as hidden: rejected by the AI with enough confidence, or by the superadmin.
//
//	GET  /api/catalog/webports                              public: {"hidden":{"id":"reason"}}
//	GET  /api/admin/scrape/ai/webports                      verdicts + progress
//	POST /api/admin/scrape/ai/webports/run?fresh=1          {"items":[WebPortInput]} → 202 (409 running)
//	POST /api/admin/scrape/ai/webports/stop
//	POST /api/admin/scrape/ai/webports/{id}                 {"action":"port|notport|clear"} (or "review")

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// WebPortInput = what the admin page sends about each web port.
type WebPortInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Game        string `json:"game"`
	URL         string `json:"url"`
	Repo        string `json:"repo,omitempty"`
	Description string `json:"description,omitempty"`
}

// Web port kinds the model may answer.
var webPortRealKinds = map[string]bool{"decomp": true, "recomp": true, "source_port": true, "engine_reimplementation": true, "official": true, "emulation": true}

type WebPortVerdict struct {
	WebPortInput
	RealPort     bool      `json:"realPort"`
	Kind         string    `json:"kind,omitempty"` // decomp | recomp | source_port | engine_reimplementation | official | emulation | remake | clone | fan_replica | inspired | other
	OriginalGame string    `json:"originalGame,omitempty"`
	UsesOriginal bool      `json:"usesOriginal"` // runs the original code or loads the original data
	Confidence   float64   `json:"confidence"`
	Reason       string    `json:"reason,omitempty"`
	Provider     string    `json:"provider,omitempty"`
	Model        string    `json:"model,omitempty"`
	Manual       string    `json:"manual,omitempty"` // superadmin decision: port | notport
	Evidence     string    `json:"evidence,omitempty"`
	Error        string    `json:"error,omitempty"`
	At           time.Time `json:"at"`
}

// Hidden says whether the site and the app should hide this web port.
func (v *WebPortVerdict) Hidden(minConf float64) bool {
	switch v.Manual {
	case "port":
		return false
	case "notport":
		return true
	}
	return v.Error == "" && !v.RealPort && v.Confidence >= minConf
}

func (v *WebPortVerdict) status(minConf float64) string {
	switch {
	case v.Manual == "port":
		return "manual_port"
	case v.Manual == "notport":
		return "manual_notport"
	case v.Error != "":
		return "error"
	case v.Confidence < minConf:
		return "doubtful"
	case v.RealPort:
		return "port"
	}
	return "notport"
}

type wpRunner struct {
	running atomic.Bool
	mu      sync.Mutex
	cancel  context.CancelFunc
	stats   WebPortRunStats
	current []string
}

type WebPortRunStats struct {
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitempty"`
	Provider   string    `json:"provider"`
	Model      string    `json:"model"`
	Items      int       `json:"items"`
	Done       int       `json:"done"`
	Ports      int       `json:"ports"`
	NotPorts   int       `json:"notPorts"`
	Doubtful   int       `json:"doubtful"`
	Errors     int       `json:"errors"`
	Error      string    `json:"error,omitempty"`
}

// StartWebPortReview checks the given web ports in the background. Without fresh, ports already judged for the
// same URL and repository are skipped (manual decisions are always kept).
func (s *Service) StartWebPortReview(items []WebPortInput, fresh bool) (int, error) {
	cfg := s.ai.get()
	if !cfg.Ready() {
		return 0, ErrAIDisabled
	}
	var todo []WebPortInput
	seen := map[string]bool{}
	s.mu.Lock()
	for _, in := range items {
		in.ID, in.URL, in.Repo = strings.TrimSpace(in.ID), strings.TrimSpace(in.URL), strings.TrimSpace(in.Repo)
		if in.ID == "" || seen[in.ID] || (!strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://")) {
			continue
		}
		seen[in.ID] = true
		in.Name, in.Game, in.Description = shorten(in.Name, 200), shorten(in.Game, 200), shorten(in.Description, 600)
		prev := s.aiLocked().WebPorts[in.ID]
		if prev != nil && prev.Manual != "" {
			prev.WebPortInput = in // keep the decision, refresh the data
			continue
		}
		if !fresh && prev != nil && prev.Error == "" && prev.URL == in.URL && prev.Repo == in.Repo {
			continue
		}
		todo = append(todo, in)
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return 0, nil
	}
	if !s.wpRun.running.CompareAndSwap(false, true) {
		return 0, ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.wpRun.mu.Lock()
	s.wpRun.cancel = cancel
	s.wpRun.stats = WebPortRunStats{StartedAt: time.Now(), Provider: cfg.Provider, Model: cfg.model(), Items: len(todo)}
	s.wpRun.current = nil
	s.wpRun.mu.Unlock()
	go s.runWebPortReview(ctx, cfg, todo)
	return len(todo), nil
}

func (s *Service) StopWebPortReview() bool {
	s.wpRun.mu.Lock()
	defer s.wpRun.mu.Unlock()
	if !s.wpRun.running.Load() || s.wpRun.cancel == nil {
		return false
	}
	s.wpRun.cancel()
	return true
}

func (s *Service) runWebPortReview(ctx context.Context, cfg AIConfig, items []WebPortInput) {
	defer s.wpRun.running.Store(false)
	defer func() {
		s.wpRun.mu.Lock()
		s.wpRun.cancel, s.wpRun.current = nil, nil
		s.wpRun.stats.FinishedAt = time.Now()
		s.wpRun.mu.Unlock()
		s.saveAndPublish()
	}()
	var (
		wg   sync.WaitGroup
		next atomic.Int64
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for w := 0; w < max(1, min(s.cfg.Concurrency, 3)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= len(items) {
					return
				}
				in := items[i]
				s.wpRun.mu.Lock()
				s.wpRun.current = append(s.wpRun.current, in.ID)
				s.wpRun.mu.Unlock()
				v, err := s.reviewWebPort(ctx, cfg, in)
				s.wpRun.mu.Lock()
				s.wpRun.current = without(s.wpRun.current, in.ID)
				st := &s.wpRun.stats
				if ctx.Err() != nil {
					s.wpRun.mu.Unlock()
					return
				}
				st.Done++
				switch {
				case v.Error != "":
					st.Errors++
				case v.Confidence < cfg.MinConfidence:
					st.Doubtful++
				case v.RealPort:
					st.Ports++
				default:
					st.NotPorts++
				}
				if errors.Is(err, ErrAIQuota) {
					st.Error = err.Error()
					cancel() // stop instead of failing every port
				}
				done := st.Done
				s.wpRun.mu.Unlock()
				s.mu.Lock()
				if prev := s.aiLocked().WebPorts[in.ID]; prev == nil || prev.Manual == "" {
					s.aiLocked().WebPorts[in.ID] = v
				}
				s.mu.Unlock()
				if done%10 == 0 {
					s.saveAndPublish()
				}
			}
		}()
	}
	wg.Wait()
}

const webPortSystem = `You audit a catalog of games that run in the web browser. For one entry you decide whether it is a REAL PORT of the named original commercial/classic game, or something else.

REAL PORT (realPort=true) means the browser build runs the original game itself:
- decomp: decompilation / reverse-engineered source of the original game compiled to WebAssembly/JS;
- recomp: static recompilation of the original binary;
- source_port: port of the original source code (officially released or leaked into public use);
- engine_reimplementation: faithful reimplementation of the original engine that loads the original game's data files (user-provided or shareware), e.g. OpenLara, OpenJazz, Augustus, DevilutionX, KotOR.js, SDLPAL;
- official: the original developer's own web build of the game;
- emulation: an emulator or interpreter running the original game binary/bytecode.

NOT A PORT (realPort=false):
- remake: new game recreating the original with new or ripped art but not the original engine/code (even if faithful);
- clone: a different game in the same style ("Pac-Man clone", "Bomberman-like");
- fan_replica: a partial reconstruction, e.g. a three.js scene replicating a few levels, a tech demo, a CSS experiment;
- inspired: a game "inspired by" or an "homage to" the original;
- other: chat rooms, level editors, engines for making similar games, unrelated pages.

Also realPort=false when the entry is not about the named game (wrong game: "Digger" listed as "Boulder Dash").
Use the evidence only. Words like "port" in a title are not proof: a repository that says "remake", "clone", "inspired by", "recreation in three.js" or "rewritten from scratch with new assets" is not a port. Decompilation/recompilation projects, projects that require the user's original files (ROM, ISO, DAT, MPQ, pak) and projects that state they run the original code are ports.
Answer only with JSON: {"realPort":bool,"kind":"decomp|recomp|source_port|engine_reimplementation|official|emulation|remake|clone|fan_replica|inspired|other","originalGame":"title of the game it really is","usesOriginal":bool,"confidence":0..1,"reason":"one short sentence in Brazilian Portuguese"}`

func (s *Service) reviewWebPort(ctx context.Context, cfg AIConfig, in WebPortInput) (*WebPortVerdict, error) {
	v := &WebPortVerdict{WebPortInput: in, Provider: cfg.Provider, Model: cfg.model(), At: time.Now()}
	ev := s.webPortEvidence(ctx, in)
	v.Evidence = shorten(ev, 4000)
	var ans struct {
		RealPort     bool    `json:"realPort"`
		Kind         string  `json:"kind"`
		OriginalGame string  `json:"originalGame"`
		UsesOriginal bool    `json:"usesOriginal"`
		Confidence   float64 `json:"confidence"`
		Reason       string  `json:"reason"`
	}
	u, err := s.aiAsk(ctx, cfg, webPortSystem, ev, nil, &ans)
	s.recordAIUsage(u, err)
	if err != nil {
		v.Error = shorten(err.Error(), 300)
		return v, err
	}
	v.Kind = strings.ToLower(strings.TrimSpace(ans.Kind))
	v.RealPort = ans.RealPort && (v.Kind == "" || webPortRealKinds[v.Kind]) // "realPort":true with "kind":"remake" is not a port
	v.OriginalGame = shorten(strings.TrimSpace(ans.OriginalGame), 200)
	v.UsesOriginal = ans.UsesOriginal
	v.Confidence = min(max(ans.Confidence, 0), 1)
	v.Reason = shorten(strings.TrimSpace(ans.Reason), 400)
	return v, nil
}

// webPortEvidence builds the prompt: catalog data, the repository and the play page.
func (s *Service) webPortEvidence(ctx context.Context, in WebPortInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Catalog entry\n- id: %s\n- project name: %s\n- listed as a port of: %s\n- play URL: %s\n", in.ID, in.Name, in.Game, in.URL)
	if in.Repo != "" {
		fmt.Fprintf(&b, "- repository: https://github.com/%s\n", in.Repo)
	}
	if in.Description != "" {
		fmt.Fprintf(&b, "- catalog description (written by us, may be wrong): %s\n", in.Description)
	}
	if in.Repo != "" {
		b.WriteString("\nGitHub repository\n")
		b.WriteString(s.githubEvidence(ctx, in.Repo))
	}
	b.WriteString("\nPlay page\n")
	b.WriteString(s.pageEvidence(ctx, in.URL))
	return b.String()
}

func (s *Service) githubHeaders(accept string) http.Header {
	h := http.Header{"Accept": {accept}}
	if s.cfg.GitHubToken != "" {
		h.Set("Authorization", "Bearer "+s.cfg.GitHubToken)
	}
	return h
}

func (s *Service) githubEvidence(ctx context.Context, repo string) string {
	var b strings.Builder
	var meta struct {
		Description string   `json:"description"`
		Topics      []string `json:"topics"`
		Homepage    string   `json:"homepage"`
		Fork        bool     `json:"fork"`
		Archived    bool     `json:"archived"`
		Language    string   `json:"language"`
	}
	if e := s.getJSON(ctx, s.cfg.GitHubAPI+"/repos/"+repo, s.githubHeaders("application/vnd.github+json"), 1<<20, &meta); e != nil {
		fmt.Fprintf(&b, "- (could not read the repository: %s)\n", e.Detail)
		return b.String()
	}
	fmt.Fprintf(&b, "- description: %s\n- topics: %s\n- language: %s\n- homepage: %s\n- fork: %v, archived: %v\n",
		meta.Description, strings.Join(meta.Topics, ", "), meta.Language, meta.Homepage, meta.Fork, meta.Archived)
	if readme := s.fetchText(ctx, s.cfg.GitHubAPI+"/repos/"+repo+"/readme", s.githubHeaders("application/vnd.github.raw"), 256<<10); readme != "" {
		fmt.Fprintf(&b, "- README (start):\n%s\n", shorten(collapseSpace(stripMarkdownNoise(readme)), 3500))
	}
	return b.String()
}

var (
	reTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMetaDsc = regexp.MustCompile(`(?is)<meta[^>]+(?:name|property)=["'](?:og:)?description["'][^>]*content=["']([^"']*)["']`)
	reNoText  = regexp.MustCompile(`(?is)<(script|style|noscript|svg|template)[^>]*>.*?</(script|style|noscript|svg|template)>`)
	reTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reSpace   = regexp.MustCompile(`\s+`)
	reMdNoise = regexp.MustCompile(`(?m)!\[[^\]]*\]\([^)]*\)|<img[^>]*>|\[!\[[^\]]*\]\([^)]*\)\]\([^)]*\)`)
)

func collapseSpace(s string) string { return strings.TrimSpace(reSpace.ReplaceAllString(s, " ")) }

func stripMarkdownNoise(s string) string { return reMdNoise.ReplaceAllString(s, "") }

func (s *Service) pageEvidence(ctx context.Context, u string) string {
	if _, err := url.Parse(u); err != nil {
		return "- (invalid URL)\n"
	}
	page := s.fetchText(ctx, u, http.Header{"Accept": {"text/html,*/*;q=0.5"}}, 768<<10)
	if page == "" {
		return "- (the page could not be read)\n"
	}
	var b strings.Builder
	if m := reTitle.FindStringSubmatch(page); m != nil {
		fmt.Fprintf(&b, "- title: %s\n", collapseSpace(html.UnescapeString(m[1])))
	}
	if m := reMetaDsc.FindStringSubmatch(page); m != nil {
		fmt.Fprintf(&b, "- meta description: %s\n", collapseSpace(html.UnescapeString(m[1])))
	}
	text := collapseSpace(html.UnescapeString(reTag.ReplaceAllString(reNoText.ReplaceAllString(page, " "), " ")))
	fmt.Fprintf(&b, "- visible text (start): %s\n", shorten(text, 1500))
	return b.String()
}

// fetchText GETs u and returns up to limit bytes of the body ("" on any failure).
func (s *Service) fetchText(ctx context.Context, u string, hdr http.Header, limit int64) string {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := s.newRequest(ctx, http.MethodGet, u)
	if err != nil {
		return ""
	}
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
	return string(body)
}

// ---------------------------------------------------------------------------
// Views and routes
// ---------------------------------------------------------------------------

// WebPortsHidden = the public list the site and the app use to hide what is not a real port.
func (s *Service) WebPortsHidden() map[string]string {
	minConf := s.ai.get().MinConfidence
	out := map[string]string{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, v := range s.aiLocked().WebPorts {
		if v.Hidden(minConf) {
			r := v.Reason
			if v.Manual == "notport" {
				r = "não é port (decisão do admin)"
			}
			out[id] = r
		}
	}
	return out
}

type WebPortRow struct {
	*WebPortVerdict
	Status string `json:"status"`
	Hidden bool   `json:"hidden"`
}

type WebPortsOverview struct {
	Running bool            `json:"running"`
	Current []string        `json:"current,omitempty"`
	Run     WebPortRunStats `json:"run"`
	Ready   bool            `json:"ready"`
	MinConf float64         `json:"minConfidence"`
	Counts  map[string]int  `json:"counts"`
	Items   []WebPortRow    `json:"items"`
}

func (s *Service) webPortsOverview() WebPortsOverview {
	cfg := s.ai.get()
	out := WebPortsOverview{Ready: cfg.Ready(), MinConf: cfg.MinConfidence, Counts: map[string]int{}, Items: []WebPortRow{}}
	s.wpRun.mu.Lock()
	out.Running, out.Current, out.Run = s.wpRun.running.Load(), append([]string(nil), s.wpRun.current...), s.wpRun.stats
	s.wpRun.mu.Unlock()
	s.mu.Lock()
	for _, v := range s.aiLocked().WebPorts {
		c := *v
		c.Evidence = "" // GET .../webports/{id} has it
		row := WebPortRow{WebPortVerdict: &c, Status: v.status(cfg.MinConfidence), Hidden: v.Hidden(cfg.MinConfidence)}
		out.Counts[row.Status]++
		if row.Hidden {
			out.Counts["hidden"]++
		}
		out.Items = append(out.Items, row)
	}
	s.mu.Unlock()
	// what needs a look first: hidden, doubtful, errors; then by name
	rank := map[string]int{"notport": 0, "doubtful": 1, "error": 2, "manual_notport": 3, "port": 4, "manual_port": 5}
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if rank[a.Status] != rank[b.Status] {
			return rank[a.Status] < rank[b.Status]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

// OverrideWebPort records the superadmin's decision (port, notport) or clears it.
func (s *Service) OverrideWebPort(id, action string, in *WebPortInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.aiLocked().WebPorts[id]
	if v == nil {
		if in == nil || action == "clear" {
			return ErrNotFound
		}
		v = &WebPortVerdict{WebPortInput: *in, At: time.Now()}
		v.ID = id
		s.aiLocked().WebPorts[id] = v
	}
	switch action {
	case "port", "notport":
		v.Manual = action
	case "clear":
		v.Manual = ""
	default:
		return errors.New("ação inválida (port, notport ou clear)")
	}
	return nil
}

func (s *Service) mountWebPortsAdmin(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/scrape/ai/webports", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.webPortsOverview())
	})
	mux.HandleFunc("GET /api/admin/scrape/ai/webports/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		v := s.aiLocked().WebPorts[r.PathValue("id")]
		var c WebPortVerdict
		if v != nil {
			c = *v
		}
		s.mu.Unlock()
		if v == nil {
			writeMsg(w, http.StatusNotFound, "este web port ainda não foi analisado")
			return
		}
		writeJSON(w, http.StatusOK, c)
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/webports/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Items []WebPortInput `json:"items"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
			writeMsg(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		if len(body.Items) == 0 {
			writeMsg(w, http.StatusBadRequest, "envie a lista de web ports em items")
			return
		}
		n, err := s.StartWebPortReview(body.Items, r.URL.Query().Get("fresh") == "1")
		switch {
		case errors.Is(err, ErrBusy):
			writeMsg(w, http.StatusConflict, "a análise dos web ports já está rodando")
		case err != nil:
			writeMsg(w, http.StatusBadRequest, err.Error())
		default:
			if n == 0 {
				s.saveAndPublish() // refreshed data of manual decisions
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"started": n > 0, "items": n})
		}
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/webports/stop", func(w http.ResponseWriter, r *http.Request) {
		if !s.StopWebPortReview() {
			writeMsg(w, http.StatusConflict, "a análise dos web ports não está rodando")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]bool{"stopping": true})
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/webports/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Action string        `json:"action"`
			Item   *WebPortInput `json:"item,omitempty"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			writeMsg(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		id := r.PathValue("id")
		if body.Action == "review" {
			s.mu.Lock()
			var in WebPortInput
			if v := s.aiLocked().WebPorts[id]; v != nil {
				in = v.WebPortInput
			} else if body.Item != nil {
				in = *body.Item
			}
			s.mu.Unlock()
			in.ID = id
			n, err := s.StartWebPortReview([]WebPortInput{in}, true)
			switch {
			case errors.Is(err, ErrBusy):
				writeMsg(w, http.StatusConflict, "a análise dos web ports já está rodando")
			case err != nil:
				writeMsg(w, http.StatusBadRequest, err.Error())
			case n == 0:
				writeMsg(w, http.StatusBadRequest, "tire a decisão manual antes de analisar de novo")
			default:
				writeJSON(w, http.StatusAccepted, map[string]bool{"queued": true})
			}
			return
		}
		if err := s.OverrideWebPort(id, body.Action, body.Item); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrNotFound) {
				code = http.StatusNotFound
			}
			writeMsg(w, code, err.Error())
			return
		}
		s.saveAndPublish()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

func (s *Service) handleWebPorts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Access-Control-Allow-Origin", "*") // the desktop/mobile app reads it too
	_ = json.NewEncoder(w).Encode(map[string]any{"hidden": s.WebPortsHidden()})
}
