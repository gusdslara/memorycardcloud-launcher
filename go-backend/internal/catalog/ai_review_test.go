package catalog

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Solid-colour test images: the fake model "recognizes" them by colour.
var aiColors = map[string]color.RGBA{
	"wrong": {220, 20, 20, 255},  // box art of ANOTHER game
	"right": {20, 200, 20, 255},  // box art of this game
	"play1": {20, 20, 220, 255},  // gameplay
	"play2": {20, 20, 180, 255},  // gameplay
	"box":   {230, 220, 20, 255}, // this game's box art listed as a "screenshot"
}

func solidPNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 900, 1200)) // big enough to be downscaled
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	for i := 0; i < 200*img.Stride; i += 4 { // a title band, away from the sampled corner: a flat image is not a cover
		if x := i % img.Stride / 4; x > 300 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 255, 255, 255
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// fakeVision answers like a vision model, deciding by the colour of the image it receives.
func fakeVision(text string, img []byte) map[string]any {
	if strings.Contains(text, "Catalog entry\n") { // web port check (webports_ai.go)
		if strings.Contains(text, "Three.js reconstruction") {
			return map[string]any{"realPort": false, "kind": "fan_replica", "originalGame": "The Simpsons: Hit & Run", "confidence": 0.9, "reason": "réplica"}
		}
		if strings.Contains(text, "remake") {
			return map[string]any{"realPort": true, "kind": "remake", "confidence": 0.9, "reason": "contraditório"}
		}
		return map[string]any{"realPort": true, "kind": "recomp", "usesOriginal": true, "originalGame": "The Simpsons: Hit & Run", "confidence": 0.95, "reason": "recomp"}
	}
	if img == nil {
		return map[string]any{"is_game": true, "title": "'Splosion Man", "year": 2009, "platform": "Xbox 360", "confidence": 0.9}
	}
	dec, err := jpeg.Decode(bytes.NewReader(img))
	if err != nil {
		return map[string]any{"reason": "bad image"}
	}
	if dec.Bounds().Dx() > aiMaxSide || dec.Bounds().Dy() > aiMaxSide {
		return map[string]any{"reason": "not downscaled"}
	}
	r, g, b, _ := dec.At(5, 5).RGBA()
	r, g, b = r>>8, g>>8, b>>8
	cover := strings.Contains(text, "COVER ART")
	is := func(kind string, same, match bool) map[string]any {
		k := "is_gameplay"
		if cover {
			k = "is_cover"
		}
		return map[string]any{"kind": kind, "same_game": same, k: match, "confidence": 0.92, "reason": kind}
	}
	switch {
	case r > 200 && g < 60: // wrong
		return is("box_art", false, false)
	case g > 180 && r < 60: // right
		return is("box_art", true, cover)
	case b > 150 && r < 60 && g < 60: // gameplay
		return is("gameplay", true, !cover)
	case r > 200 && g > 200: // box listed as shot
		return is("box_art", true, cover)
	}
	return is("other", false, false)
}

type fakeAI struct {
	srv      *httptest.Server
	calls    atomic.Int64
	imgCalls atomic.Int64
}

func newFakeAI(t *testing.T) *fakeAI {
	f := &fakeAI{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /openai/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer sk-test-openai-123456" {
			http.Error(w, "bad key", 401)
			return
		}
		var body struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var parts []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			ImageURL struct {
				URL string `json:"url"`
			} `json:"image_url"`
		}
		json.Unmarshal(body.Messages[1].Content, &parts)
		var text string
		var img []byte
		for _, p := range parts {
			text += p.Text
			if p.ImageURL.URL != "" {
				img, _ = base64.StdEncoding.DecodeString(p.ImageURL.URL[strings.Index(p.ImageURL.URL, ",")+1:])
				f.imgCalls.Add(1)
			}
		}
		ans, _ := json.Marshal(fakeVision(text, img))
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": string(ans)}}},
			"usage":   map[string]int{"prompt_tokens": 100, "completion_tokens": 20},
		})
	})
	mux.HandleFunc("POST /gemini/models/", func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Header.Get("X-Goog-Api-Key") != "gem-test-key-987654" || !strings.HasSuffix(r.URL.Path, "test-flash:generateContent") {
			http.Error(w, "bad key/model", 403)
			return
		}
		var body struct {
			Contents []struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData struct {
						Data string `json:"data"`
					} `json:"inline_data"`
				} `json:"parts"`
			} `json:"contents"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var text string
		var img []byte
		for _, p := range body.Contents[0].Parts {
			text += p.Text
			if p.InlineData.Data != "" {
				img, _ = base64.StdEncoding.DecodeString(p.InlineData.Data)
				f.imgCalls.Add(1)
			}
		}
		ans, _ := json.Marshal(fakeVision(text, img))
		json.NewEncoder(w).Encode(map[string]any{
			"candidates":    []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": string(ans)}}}}},
			"usageMetadata": map[string]int{"promptTokenCount": 90, "candidatesTokenCount": 15},
		})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func aiTestService(t *testing.T, ai *fakeAI) (*Service, string) {
	t.Helper()
	art := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/art/"), ".png")
		c, ok := aiColors[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(solidPNG(c))
	}))
	t.Cleanup(art.Close)
	dir := t.TempDir()
	cat := map[string]any{
		"schemaVersion": 1,
		"ports": []map[string]any{{
			"kind": "port", "id": "splosion", "name": "SplosionManRecomp", "projectName": "'Splosion Man", "console": "Xbox 360",
			"author": "x", "supportedOs": []string{"windows"}, "downloadUrls": map[string]string{},
			"art": map[string]any{"covers": []map[string]string{{"url": art.URL + "/art/wrong.png"}, {"url": art.URL + "/art/right.png"}}},
		}},
		"emulators": []any{},
		"games": map[string]any{"'Splosion Man": map[string]any{
			"name": "'Splosion Man", "released": "2009-07-22", "platforms": []string{"Xbox 360"}, "developers": []string{"Twisted Pixel Games"},
			"shots": []map[string]string{{"url": art.URL + "/art/play1.png"}, {"url": art.URL + "/art/box.png"}, {"url": art.URL + "/art/play2.png"}},
		}},
		"emulatorPicks": map[string]any{}, "systemOrder": []string{},
	}
	b, _ := json.Marshal(cat)
	catPath := filepath.Join(dir, "catalog.json")
	os.WriteFile(catPath, b, 0o644)
	s, err := New(Config{
		DataDir: filepath.Join(dir, "data"), CatalogPath: catPath, PublicBaseURL: "https://api.example", UserAgent: "test",
		MinInterval: time.Hour, MaxInterval: 8 * time.Hour, RetryBase: time.Minute, ImageInterval: 24 * time.Hour,
		MaxImageBytes: 4 << 20, Concurrency: 2,
		OpenAIAPI: ai.srv.URL + "/openai", GeminiAPI: ai.srv.URL + "/gemini",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, art.URL
}

func waitAI(t *testing.T, s *Service) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for s.aiRun.running.Load() {
		if time.Now().After(deadline) {
			t.Fatal("AI review did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAIReviewReplacesWrongCoverAndFiltersShots(t *testing.T) {
	ai := newFakeAI(t)
	s, artURL := aiTestService(t, ai)
	ctx := context.Background()
	if _, err := s.Refresh(ctx, false); err != nil {
		t.Fatal(err)
	}
	if got := s.state.Images[imageKey("splosion", "cover")].SourceURL; got != artURL+"/art/wrong.png" {
		t.Fatalf("scraper should first store the curated (wrong) cover, got %q", got)
	}

	// Disabled / no key: nothing runs.
	if _, err := s.StartAIReview(ScopeAll, 0, nil, "test", false); err != ErrAIDisabled {
		t.Fatalf("want ErrAIDisabled, got %v", err)
	}
	on, prov, key := true, ProviderOpenAI, "sk-test-openai-123456"
	if _, err := s.ai.update(AIConfigPatch{Enabled: &on, Provider: &prov, OpenAIKey: &key}); err != nil {
		t.Fatal(err)
	}
	if v := s.ai.get().view(); !v.Ready || !v.OpenAIKey.Set || v.OpenAIKey.Hint != "3456" {
		t.Fatalf("config view: %+v", v)
	}
	if b, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "ai.json")); !bytes.Contains(b, []byte(key)) {
		t.Fatal("key must be persisted server-side")
	} else if st, _ := os.Stat(filepath.Join(s.cfg.DataDir, "ai.json")); st.Mode().Perm() != 0o600 {
		t.Fatalf("ai.json mode = %v, want 0600", st.Mode().Perm())
	}

	n, err := s.StartAIReview(ScopeUnreviewed, 0, nil, "test", false)
	if err != nil || n != 1 {
		t.Fatalf("start: n=%d err=%v", n, err)
	}
	waitAI(t, s)

	st := s.state.Images[imageKey("splosion", "cover")]
	if st.SourceURL != artURL+"/art/right.png" || !st.approved() {
		t.Fatalf("cover not replaced by the approved one: %+v", st)
	}
	if !st.isRejected(artURL + "/art/wrong.png") {
		t.Fatalf("wrong cover must be banned: %v", st.Rejected)
	}
	cov := s.state.AI.Covers["splosion"]
	if cov.Status != CoverReplaced || cov.Previous != artURL+"/art/wrong.png" {
		t.Fatalf("cover review: %+v", cov)
	}
	g := s.state.AI.Games["'splosion man"]
	if g.Identity == nil || g.Identity.Year != 2009 {
		t.Fatalf("identity: %+v", g.Identity)
	}
	if len(g.Shots) != 2 || g.Shots[0].URL != artURL+"/art/play1.png" || g.Shots[1].URL != artURL+"/art/play2.png" {
		t.Fatalf("approved shots: %+v", g.Shots)
	}
	if len(g.Rejected) != 1 || g.Rejected[0].URL != artURL+"/art/box.png" {
		t.Fatalf("rejected shots: %+v", g.Rejected)
	}

	// Public response: verified cover, verified shots served by us, rejected URLs listed.
	var live struct {
		Ports []struct {
			ID   string `json:"id"`
			Live struct {
				Images liveImages `json:"images"`
			} `json:"live"`
		} `json:"ports"`
	}
	json.Unmarshal(s.response, &live)
	im := live.Ports[0].Live.Images
	if !im.CoverVerified || !im.Reviewed || len(im.Shots) != 2 || im.Gameplay != im.Shots[0] || !strings.HasPrefix(im.Gameplay, "https://api.example/api/catalog/images/") {
		t.Fatalf("live images: %+v", im)
	}
	joined := strings.Join(im.Rejected, " ")
	if !strings.Contains(joined, "/art/wrong.png") || !strings.Contains(joined, "/art/box.png") {
		t.Fatalf("live rejected: %v", im.Rejected)
	}
	sha := strings.TrimPrefix(im.Shots[0], "https://api.example/api/catalog/images/")
	if f, err := s.ImageFile(sha); err != nil || f.ContentType != "image/png" {
		t.Fatalf("approved shot must be served: %v %+v", err, f)
	}

	// The scraper keeps the approved cover and never goes back to the rejected one.
	s.checkImage(ctx, s.Catalog().Get("splosion"), "cover", time.Now(), true)
	if st := s.state.Images[imageKey("splosion", "cover")]; st.SourceURL != artURL+"/art/right.png" {
		t.Fatalf("forced re-scrape went back to %q", st.SourceURL)
	}
	// GC keeps approved shots.
	s.gcMu.Lock()
	s.blobs.gc(s.referencedBlobs())
	s.gcMu.Unlock()
	if !s.blobs.has(sha) {
		t.Fatal("GC removed an approved screenshot")
	}

	// Nothing changed → nothing to review; "all" re-uses cached verdicts (no image sent to the model).
	s.mu.Lock()
	pending := s.aiNeedsLocked(s.Catalog().Get("splosion"), ScopeUnreviewed)
	s.mu.Unlock()
	if pending {
		t.Fatal("item should not be pending after review")
	}
	before := ai.imgCalls.Load()
	if _, err := s.StartAIReview(ScopeAll, 0, nil, "test", false); err != nil {
		t.Fatal(err)
	}
	waitAI(t, s)
	if after := ai.imgCalls.Load(); after != before {
		t.Fatalf("cached verdicts should avoid new image calls: %d → %d", before, after)
	}
	if s.state.AI.Usage.Requests == 0 || s.state.AI.Usage.InputTokens == 0 {
		t.Fatalf("usage not recorded: %+v", s.state.AI.Usage)
	}

	// Admin overrides: reject an approved shot, approve the rejected one.
	if err := s.OverrideShot(ctx, "splosion", "reject", artURL+"/art/play2.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.OverrideShot(ctx, "splosion", "approve", artURL+"/art/box.png"); err != nil {
		t.Fatal(err)
	}
	g = s.state.AI.Games["'splosion man"]
	if containsShot(g.Shots, artURL+"/art/play2.png") || !containsShot(g.Shots, artURL+"/art/box.png") || !containsShot(g.Rejected, artURL+"/art/play2.png") {
		t.Fatalf("overrides not applied: shots=%v rejected=%v", g.Shots, g.Rejected)
	}
	// Manual decisions survive a fresh review.
	if err := s.ReviewOne(s.Catalog().Get("splosion"), true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.aiRun.mu.Lock()
		busy := s.aiRun.busy["splosion"]
		s.aiRun.mu.Unlock()
		if !busy || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.mu.Lock()
	g = s.state.AI.Games["'splosion man"]
	ok := containsShot(g.Shots, artURL+"/art/box.png") && !containsShot(g.Shots, artURL+"/art/play2.png")
	s.mu.Unlock()
	if !ok {
		t.Fatalf("manual decisions lost after fresh review: shots=%v", g.Shots)
	}

	// Cover set by URL wins and is marked manual.
	if err := s.OverrideCover(ctx, "splosion", "set", artURL+"/art/box.png"); err != nil {
		t.Fatal(err)
	}
	if st := s.state.Images[imageKey("splosion", "cover")]; st.Source != "manual" || !st.AI.Manual {
		t.Fatalf("manual cover: %+v", st)
	}
}

func TestAIReviewWithGemini(t *testing.T) {
	ai := newFakeAI(t)
	s, artURL := aiTestService(t, ai)
	if _, err := s.Refresh(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	on, prov, key, model := true, ProviderGemini, "gem-test-key-987654", "test-flash"
	if _, err := s.ai.update(AIConfigPatch{Enabled: &on, Provider: &prov, GeminiKey: &key, GeminiModel: &model}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartAIReview(ScopeProblems, 0, nil, "test", false); err != nil {
		t.Fatal(err)
	}
	waitAI(t, s)
	if st := s.state.Images[imageKey("splosion", "cover")]; st.SourceURL != artURL+"/art/right.png" || st.AI.Provider != ProviderGemini {
		t.Fatalf("gemini review: %+v", st)
	}
	if runs := s.state.AI.Runs; len(runs) != 1 || runs[0].CoversReplaced != 1 || runs[0].ShotsApproved != 2 || runs[0].ShotsRejected != 1 {
		t.Fatalf("run stats: %+v", runs)
	}
}

func TestAIConfigPatch(t *testing.T) {
	c := AIConfig{}.withDefaults()
	on := true
	if _, err := (AIConfigPatch{Enabled: &on}).apply(c); err == nil {
		t.Fatal("enabling without a key must fail")
	}
	k, erase := "sk-abcdefgh1234", "-"
	c, _ = AIConfigPatch{OpenAIKey: &k}.apply(c)
	empty := ""
	c, _ = AIConfigPatch{OpenAIKey: &empty}.apply(c) // "" keeps the saved key
	if c.OpenAIKey != k {
		t.Fatal("empty key must keep the saved one")
	}
	c, _ = AIConfigPatch{OpenAIKey: &erase}.apply(c)
	if c.OpenAIKey != "" {
		t.Fatal("\"-\" must erase the key")
	}
	bad := "claude"
	if _, err := (AIConfigPatch{Provider: &bad}).apply(c); err == nil {
		t.Fatal("unknown provider must fail")
	}
	b, _ := json.Marshal(AIConfig{OpenAIKey: "sk-secret-value"}.withDefaults().view())
	if bytes.Contains(b, []byte("secret")) {
		t.Fatal("the view must never contain the key")
	}
}

func TestPrepareAIImageDownscalesAndRejectsSVG(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a")
	os.WriteFile(p, solidPNG(aiColors["right"]), 0o644)
	img, err := prepareAIImage(p, "image/png")
	if err != nil || img.Mime != "image/jpeg" || img.W != 900 || img.H != 1200 {
		t.Fatalf("prepare: %+v %v", img, err)
	}
	dec, _ := jpeg.Decode(bytes.NewReader(img.Data))
	if dec.Bounds().Dy() != aiMaxSide {
		t.Fatalf("not downscaled: %v", dec.Bounds())
	}
	os.WriteFile(p, []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644)
	if _, err := prepareAIImage(p, "image/svg+xml"); err != errSVG {
		t.Fatalf("svg: %v", err)
	}
	_ = io.Discard
}
