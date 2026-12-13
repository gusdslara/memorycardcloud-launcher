package catalog

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWebPortReviewHidesNonPorts(t *testing.T) {
	ai := newFakeAI(t)
	s, _ := aiTestService(t, ai)
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/fan/hit-and-run-web":
			json.NewEncoder(w).Encode(map[string]any{"description": "Playable browser reconstruction"})
		case "/repos/fan/hit-and-run-web/readme":
			w.Write([]byte("Hit & Run in the browser. A Three.js reconstruction using converted assets."))
		case "/page/real":
			w.Write([]byte("<html><head><title>The Simpsons: Hit &amp; Run - WASM</title></head><body><script>x()</script>Play</body></html>"))
		case "/page/remake":
			w.Write([]byte("<title>A remake</title>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gh.Close)
	s.cfg.GitHubAPI = gh.URL

	items := []WebPortInput{
		{ID: "replica", Name: "Web Port", Game: "The Simpsons: Hit & Run", URL: gh.URL + "/page/none", Repo: "fan/hit-and-run-web"},
		{ID: "real", Name: "Hit & Run (Web)", Game: "The Simpsons: Hit & Run", URL: gh.URL + "/page/real"},
		{ID: "contradiction", Name: "X", Game: "Y", URL: gh.URL + "/page/remake"},
		{ID: "bad-url", Name: "Z", Game: "Z", URL: "javascript:alert(1)"},
	}
	if _, err := s.StartWebPortReview(items, false); err != ErrAIDisabled {
		t.Fatalf("want ErrAIDisabled, got %v", err)
	}
	on, prov, key := true, ProviderOpenAI, "sk-test-openai-123456"
	if _, err := s.ai.update(AIConfigPatch{Enabled: &on, Provider: &prov, OpenAIKey: &key}); err != nil {
		t.Fatal(err)
	}
	waitWP := func() {
		deadline := time.Now().Add(20 * time.Second)
		for s.wpRun.running.Load() {
			if time.Now().After(deadline) {
				t.Fatal("web port review did not finish")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	n, err := s.StartWebPortReview(items, false)
	if err != nil || n != 3 {
		t.Fatalf("start: n=%d err=%v", n, err)
	}
	waitWP()

	hidden := s.WebPortsHidden()
	if _, ok := hidden["replica"]; !ok {
		t.Fatalf("three.js replica must be hidden: %v", hidden)
	}
	if _, ok := hidden["contradiction"]; !ok {
		t.Fatalf(`"realPort":true with kind remake is not a port: %v`, hidden)
	}
	if _, ok := hidden["real"]; ok {
		t.Fatal("the real recomp must stay")
	}
	s.mu.Lock()
	ev := s.aiLocked().WebPorts["real"].Evidence
	s.mu.Unlock()
	if !strings.Contains(ev, "Hit & Run - WASM") || strings.Contains(ev, "x()") {
		t.Fatalf("page evidence: %q", ev)
	}

	// already judged: nothing to do without fresh
	if n, _ := s.StartWebPortReview(items, false); n != 0 {
		t.Fatalf("re-run without fresh reviewed %d", n)
	}

	// the superadmin overrides, and a fresh run keeps the decision
	if err := s.OverrideWebPort("replica", "port", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.OverrideWebPort("real", "notport", nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.StartWebPortReview(items, true); n != 1 {
		t.Fatalf("fresh run should skip manual decisions, reviewed %d", n)
	}
	waitWP()
	hidden = s.WebPortsHidden()
	if _, ok := hidden["replica"]; ok {
		t.Fatal("manual port must be shown")
	}
	if _, ok := hidden["real"]; !ok {
		t.Fatal("manual notport must be hidden")
	}

	// routes
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/catalog/webports", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"real"`) || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("public route: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	s.AdminHandler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/admin/scrape/ai/webports", nil))
	var ov WebPortsOverview
	json.Unmarshal(rec.Body.Bytes(), &ov)
	if rec.Code != 200 || len(ov.Items) != 3 || ov.Counts["hidden"] != 2 || ov.Items[0].Evidence != "" {
		t.Fatalf("admin overview: %d %+v", rec.Code, ov.Counts)
	}
	rec = httptest.NewRecorder()
	s.AdminHandler().ServeHTTP(rec, httptest.NewRequest("POST", "/api/admin/scrape/ai/webports/real", bytes.NewBufferString(`{"action":"clear"}`)))
	if rec.Code != 200 {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
	if _, ok := s.WebPortsHidden()["real"]; ok {
		t.Fatal("cleared decision falls back to the AI verdict (port)")
	}
}
