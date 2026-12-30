package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// testPNG draws a real picture, different for each seed ("" = a single flat color).
func testPNG(w, h int, seed string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sum := fnv.New32a()
	sum.Write([]byte(seed))
	n := sum.Sum32()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{90, 90, 90, 255}
			if seed != "" {
				v := uint32(x*7+y*13) ^ n
				c = color.RGBA{uint8(v), uint8(v >> 3), uint8(n >> 8), 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// coverWorld fakes every service the cover lookups use, on one server.
type coverWorld struct {
	srv *httptest.Server
	mu  sync.Mutex
	// repo path → README html; wiki title → description; steam name → appid and details
	readme  map[string]string
	social  map[string]bool
	wiki    map[string]string
	steam   []steamApp
	down    map[string]int // path prefix → status
	hits    map[string]int
	missing map[string]bool // deleted repositories
}

func (w *coverWorld) hit(prefix string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for p, c := range w.hits {
		if strings.HasPrefix(p, prefix) {
			n += c
		}
	}
	return n
}

func newCoverWorld(t *testing.T) *coverWorld {
	w := &coverWorld{readme: map[string]string{}, social: map[string]bool{}, wiki: map[string]string{}, down: map[string]int{}, hits: map[string]int{}, missing: map[string]bool{}}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		p := r.URL.Path
		w.hits[p]++
		for prefix, status := range w.down {
			if strings.HasPrefix(p, prefix) {
				http.Error(rw, "no", status)
				return
			}
		}
		switch {
		case p == "/wiki":
			var pages []any
			for title, desc := range w.wiki {
				if desc == "flaky" { // the plain search leaves it out
					if !strings.HasPrefix(r.URL.Query().Get("gsrsearch"), "intitle:") {
						continue
					}
					desc = "2005 action-adventure game"
				}
				if q := r.URL.Query(); q.Get("generator") == "search" || q.Get("titles") == title {
					pages = append(pages, map[string]any{"title": title, "description": desc,
						"original": map[string]any{"source": w.srv.URL + "/img/300x400/wiki-" + url.PathEscape(title), "width": 300}})
				}
			}
			if len(pages) == 0 {
				pages = []any{map[string]any{"missing": true}}
			}
			json.NewEncoder(rw).Encode(map[string]any{"query": map[string]any{"pages": pages}})
		case strings.HasPrefix(p, "/rest/"):
			http.NotFound(rw, r)
		case p == "/store/storesearch/":
			var items []any
			for _, a := range w.steam {
				items = append(items, map[string]any{"type": "app", "name": a.Name, "id": a.AppID})
			}
			json.NewEncoder(rw).Encode(map[string]any{"items": items})
		case p == "/steamitems":
			json.NewEncoder(rw).Encode(map[string]any{"response": map[string]any{"store_items": w.steam}})
		case strings.HasPrefix(p, "/cards/"):
			rw.Header().Set("Content-Type", "image/png")
			rw.Write(testPNG(1200, 600, p))
		case strings.HasPrefix(p, "/gh/") && strings.HasSuffix(p, ".png"):
			rw.Header().Set("Content-Type", "image/png")
			rw.Write(testPNG(460, 460, p))
		case strings.HasPrefix(p, "/gh/"):
			repo := strings.TrimPrefix(p, "/gh/")
			if w.missing[repo] {
				http.NotFound(rw, r)
				return
			}
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			og := "https://opengraph.githubassets.com/abc/" + repo
			if w.social[repo] {
				og = w.srv.URL + "/img/1280x640/repository-images.x"
			}
			fmt.Fprintf(rw, `<meta property="og:image" content="%s"><img src="/img/300x300/github-chrome"><article class="markdown-body">%s</article><img src="/img/300x300/footer">`, og, w.readme[repo])
		case strings.HasPrefix(p, "/img/"):
			var iw, ih int
			fmt.Sscanf(p, "/img/%dx%d/", &iw, &ih)
			seed := p
			if strings.Contains(p, "blank") {
				seed = ""
			}
			rw.Header().Set("Content-Type", "image/png")
			rw.Write(testPNG(iw, ih, seed))
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(w.srv.Close)
	return w
}

func (w *coverWorld) service(t *testing.T, ports ...map[string]any) *Service {
	t.Helper()
	s := testService(t, newFakeUpstream(t))
	for _, p := range ports {
		p["kind"] = "port"
		if p["name"] == nil {
			p["name"] = p["id"]
		}
	}
	b, _ := json.Marshal(map[string]any{"schemaVersion": 1, "ports": ports})
	cat, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	s.cat = cat
	c := &s.cfg
	c.ImageInterval = 30 * 24 * time.Hour
	c.WikipediaActionAPI, c.WikipediaAPI = w.srv.URL+"/wiki", w.srv.URL+"/rest"
	c.SteamStoreAPI, c.SteamItemsAPI, c.SteamAssets, c.SteamCDN = w.srv.URL+"/store", w.srv.URL+"/steamitems", w.srv.URL, w.srv.URL+"/cdn"
	c.GitHubWeb, c.GitHubCards, c.AllowPrivateHosts = w.srv.URL+"/gh", w.srv.URL+"/cards", true
	return s
}

func steamGame(id int, name, dev string, year int) steamApp {
	a := steamApp{AppID: id, Success: 1, Name: name}
	a.Basic.Developers = []struct{ Name string }{{dev}}
	a.Assets.Format = "img/300x450/${FILENAME}?t=1"
	a.Assets.Capsule = fmt.Sprintf("steam-%d", id)
	a.Release.Steam = time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	return a
}

func coverOf(t *testing.T, s *Service, id string) (*ImageState, map[string]any) {
	t.Helper()
	s.rebuildResponse()
	cat := getCatalog(t, s)
	for _, raw := range cat["ports"].([]any) {
		if it := raw.(map[string]any); it["id"] == id {
			return s.state.Images[imageKey(id, "cover")], it["live"].(map[string]any)["images"].(map[string]any)
		}
	}
	live, _ := cat["communityLive"].(map[string]any)[id].(map[string]any)
	if live == nil {
		t.Fatalf("%s not served", id)
	}
	return s.state.Images[imageKey(communityPrefix+id, "cover")], live["images"].(map[string]any)
}

func TestEveryPortEndsUpWithACover(t *testing.T) {
	w := newCoverWorld(t)
	w.wiki["007: Quantum of Solace"] = "2008 first-person shooter video game"
	w.wiki["Quantum of Solace"] = "2008 film"
	w.wiki["Indigo Prophecy"] = "flaky"
	w.wiki["Call of Duty: Modern Warfare"] = "2019 first-person shooter video game"
	w.wiki["Tabletop Club (Some Game)"] = "video game character class" // something inside another game
	w.steam = []steamApp{
		steamGame(10, "BioShock™ 2", "2K", 2010),
		steamGame(11, "Screamer", "Other Studio", 2026),
		steamGame(12, "Tabletop Club", "drwhut", 2024),
		steamGame(13, "Museum of All Things Soundtrack", "x", 2024),
	}
	w.social["dev/social"] = true
	w.readme["dev/readme"] = `<img src="https://img.shields.io/x.png"><img src="/img/24x24/icon"><img src="/img/900x500/blank"><img width="16" src="/img/300x300/mini"><img src="/img/800x450/shot&amp;x=1">`
	w.missing["ghost/gone"] = true
	port := func(id, project, console, repo string) map[string]any {
		return map[string]any{"id": id, "projectName": project, "console": console, "githubRepo": repo}
	}
	bio := port("bio", "Bio Shock2360Product Release", "Xbox 360", "x/BioShock2360ProductRelease")
	bio["name"] = "BioShock 2 Recomp"
	s := w.service(t,
		port("bond", "007 Quantum of Solace", "Xbox 360", "x/007"),
		bio,
		port("screamer", "Screamer", "PC / Retro", "x/openscreamer"),
		port("indigo", "Fahrenheit / Indigo Prophecy", "PlayStation 2", "x/santamonica"),
		port("cod4", "Call of Duty: Modern Warfare", "Xbox 360", "x/cod4"),
		port("club", "Tabletop Club", "PC / Retro", "drwhut/tabletop-club"),
		port("social", "Neekothing", "Outros", "dev/social"),
		port("readme", "Phirax", "Outros", "dev/readme"),
		port("gone", "Vanished", "Outros", "ghost/gone"),
	)
	if _, err := s.Refresh(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][3]string{
		"bond":     {"wikipedia", "wiki-007", "cover"},
		"bio":      {"steam", "steam-10", "cover"},
		"screamer": {SourceGitHub, "/cards/1/x/openscreamer", "contain"}, // the 2026 game is not the 1995 one
		"indigo":   {"wikipedia", "wiki-Indigo", "cover"},
		"cod4":     {SourceGitHub, "/cards/1/x/cod4", "contain"}, // nor is the 2019 one on Xbox 360
		"club":     {"steam", "steam-12", "cover"},               // same author
		"social":   {SourceRepo, "/repository-images.", "contain"},
		"readme":   {SourceRepo, "/img/800x450/shot", "contain"}, // badge, icon and blank image skipped
		"gone":     {SourceGitHub, "/gh/ghost.png", "contain"},   // no card for a deleted repository
	} {
		st, live := coverOf(t, s, id)
		if st == nil || st.Source != want[0] || !strings.Contains(st.SourceURL, want[1]) {
			t.Errorf("%s: want %v, got %+v", id, want, st)
			continue
		}
		if live["cover"] == nil || live["coverFit"] != want[2] {
			t.Errorf("%s: response %v, want fit %s", id, live, want[2])
		}
	}
	if n := s.Status().PortsWithoutCover; n != 0 {
		t.Errorf("%d ports without cover", n)
	}
}

func TestItemsWaitingInBackoffAreRetriedOnceByNewRules(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t, map[string]any{"id": "old", "projectName": "AAAAXY", "githubRepo": "divVerent/aaaaxy"})
	future := time.Now().Add(72 * time.Hour)
	key := imageKey("old", "cover")
	s.state.Images[key] = &ImageState{ItemID: "old", Kind: "cover", Failures: 15, NextCheckAt: future, LastError: "nenhuma imagem"}
	w.down["/"] = http.StatusBadGateway
	it := s.cat.Get("old")
	if r := s.checkImage(context.Background(), it, "cover", time.Now(), false); !r.Checked || r.Found {
		t.Fatalf("must be retried before its NextCheckAt: %+v", r)
	}
	if r := s.checkImage(context.Background(), it, "cover", time.Now(), false); r.Checked {
		t.Fatal("the backoff applies again after the first retry")
	}
	w.mu.Lock()
	delete(w.down, "/")
	w.mu.Unlock()
	if r := s.checkImage(context.Background(), it, "cover", future.Add(24*time.Hour), false); !r.Found {
		t.Fatal("cover expected")
	}
}

func TestStoredCoversAreMeasuredAndUselessOnesReplaced(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t,
		map[string]any{"id": "tiny", "projectName": "SkiFree", "githubRepo": "x/skifree"},
		map[string]any{"id": "wide", "projectName": "Star Fox", "githubRepo": "x/sf"},
		map[string]any{"id": "kept", "projectName": "Kept", "githubRepo": "x/kept"})
	put := func(id string, iw, ih int, ai *AIVerdict) string {
		sha, _, err := s.blobs.put(bytes.NewReader(testPNG(iw, ih, id)), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		s.state.Images[imageKey(id, "cover")] = &ImageState{ItemID: id, Kind: "cover", Source: "wikipedia", SourceURL: w.srv.URL + "/old/" + id,
			SHA256: sha, ContentType: "image/png", NextCheckAt: time.Now().Add(500 * time.Hour), AI: ai}
		return sha
	}
	put("tiny", 32, 32, nil)
	wide := put("wide", 512, 358, nil)
	kept := put("kept", 32, 32, manualVerdict(true, "ok"))
	s.Refresh(context.Background(), false)
	if st, live := coverOf(t, s, "tiny"); st.Source != SourceGitHub || live["coverFit"] != "contain" {
		t.Errorf("32x32 cover must be replaced: %+v", st)
	}
	if st, live := coverOf(t, s, "wide"); st.SHA256 != wide || live["coverFit"] != "contain" || w.hit("/old/wide") != 0 {
		t.Errorf("a landscape cover stays, is shown whole and costs no request: %+v %v", st, live)
	}
	if st, _ := coverOf(t, s, "kept"); st.SHA256 != kept || !st.approved() {
		t.Errorf("an approved cover is never replaced: %+v", st)
	}
}

func TestProjectImageNeverReplacesBoxArtAndGivesWayToIt(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t, map[string]any{"id": "p", "projectName": "Rocky", "console": "Xbox", "githubRepo": "x/rocky"})
	it, ctx := s.cat.Get("p"), context.Background()

	// Wikipedia is down: the project's card is used, and the real sources are asked again the next day.
	w.down["/wiki"] = http.StatusServiceUnavailable
	now := time.Now()
	s.checkImage(ctx, it, "cover", now, false)
	st, _ := coverOf(t, s, "p")
	if st.Source != SourceGitHub || st.NextCheckAt.After(now.Add(30*time.Hour)) || st.NextCheckAt.Before(now.Add(20*time.Hour)) {
		t.Fatalf("card with a retry tomorrow expected: %+v", st)
	}
	w.mu.Lock()
	delete(w.down, "/wiki")
	w.wiki["Rocky (2002 video game)"] = "2002 boxing video game"
	w.mu.Unlock()
	now = now.Add(48 * time.Hour)
	s.checkImage(ctx, it, "cover", now, false)
	if st, _ = coverOf(t, s, "p"); st.Source != "wikipedia" {
		t.Fatalf("box art must take over: %+v", st)
	}
	art := st.SHA256

	// Later the box art's own server fails: keep the stored file.
	w.mu.Lock()
	w.down["/wiki"], w.down["/img/"] = 503, 404
	w.mu.Unlock()
	s.checkImage(ctx, it, "cover", now.Add(60*24*time.Hour), false)
	if st, _ = coverOf(t, s, "p"); st.SHA256 != art || st.Source != "wikipedia" {
		t.Fatalf("box art replaced by a stand-in: %+v", st)
	}
}

func TestInterruptedCheckIsNotAFailure(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t, map[string]any{"id": "p", "projectName": "Rocky", "githubRepo": "x/rocky"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.checkImage(ctx, s.cat.Get("p"), "cover", time.Now(), false)
	if st := s.state.Images[imageKey("p", "cover")]; st.Failures != 0 || st.Rules != 0 || !st.NextCheckAt.IsZero() {
		t.Fatalf("a stopped run must leave the item due: %+v", st)
	}
}

func TestCommunityPortsGetCovers(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t, map[string]any{"id": "official", "projectName": "Vagrant Story", "console": "PlayStation 1", "githubRepo": "x/vs",
		"art": map[string]any{"cover": w.srv.URL + "/img/300x400/vagrant"}})
	rows := []string{
		`{"id":"same","projectName":"Vagrant Story","githubRepo":"y/rood"}`,
		`{"id":"own","projectName":"Shizzo X","githubRepo":"y/shizzo"}`,
		`{"id":"bad","projectName":"Bad","githubRepo":"y/../../admin"}`,
	}
	s.cfg.ApprovedPorts = func() ([]string, error) { return rows, nil }
	s.Refresh(context.Background(), false)
	if st, live := coverOf(t, s, "same"); st == nil || st.Source != SourceSibling || live["coverFit"] != "cover" {
		t.Errorf("same game as an official port: %+v", st)
	}
	if st, live := coverOf(t, s, "own"); st == nil || st.Source != SourceGitHub || live["cover"] == nil {
		t.Errorf("own card: %+v", st)
	}
	if w.hit("/gh/y/..") != 0 || w.hit("/admin") != 0 {
		t.Error("a repository name must not walk the path")
	}
	rows = nil
	s.updateCommunity()
	if s.state.Images[imageKey("community~same", "cover")] != nil {
		t.Error("removed port keeps its image")
	}
}

func TestProjectImagesOnlyFromPublicServers(t *testing.T) {
	w := newCoverWorld(t)
	s := w.service(t, map[string]any{"id": "p", "projectName": "Zzz", "gameplayUrl": w.srv.URL + "/img/800x450/internal"})
	s.cfg.AllowPrivateHosts = false
	s.checkImage(context.Background(), s.cat.Get("p"), "cover", time.Now(), false)
	if w.hit("/img/") != 0 {
		t.Fatal("a private address was contacted")
	}
}

func TestAIRejectedCoverFallsBackToTheProject(t *testing.T) {
	w := newCoverWorld(t)
	w.wiki["Rocky (2002 video game)"] = "2002 boxing video game"
	s := w.service(t, map[string]any{"id": "p", "projectName": "Rocky", "githubRepo": "x/rocky"})
	it := s.cat.Get("p")
	wrong := w.srv.URL + "/img/300x400/wrong"
	s.state.Images[imageKey("p", "cover")] = &ImageState{ItemID: "p", Kind: "cover", Rejected: []string{wrong}, ProjectOnly: true, Rules: coverRules}
	s.aiLocked().Covers["p"] = &AICoverReview{ItemID: "p", Status: CoverRejected}
	s.aiLocked().Games[aiGameKey(it)] = &AIGame{ReviewedAt: time.Now(), Status: "none"}
	s.checkImage(context.Background(), it, "cover", time.Now(), false)
	st, live := coverOf(t, s, "p")
	if st.Source != SourceGitHub || !st.ProjectOnly || !reflect.DeepEqual(st.Rejected, []string{wrong}) || live["coverVerified"] != nil {
		t.Fatalf("project image with the rejections kept expected: %+v", st)
	}
	if s.aiNeedsLocked(it, ScopeUnreviewed) {
		t.Fatal("a project image must not be sent to the AI on every run")
	}
	for _, c := range s.aiCoverCandidates(context.Background(), it, nil) {
		if isProjectSource(c.Source) {
			t.Fatalf("the AI must not judge %+v as box art", c)
		}
	}
}

func TestCoverTitles(t *testing.T) {
	for _, c := range []struct {
		project, name string
		want          []string
	}{
		{"Bio Shock2360Product Release", "BioShock 2 Recomp", []string{"Bio Shock2360Product Release", "BioShock 2"}},
		{"Terraria 1.4.5.8", "", []string{"Terraria 1.4.5.8", "Terraria"}},
		{"Fallout 2 Community Edition", "", []string{"Fallout 2 Community Edition", "Fallout 2"}},
		{"BombSquad (Ballistica)", "ballistica", []string{"BombSquad", "Ballistica"}},
		{"Juiced recompiliation of the", "", []string{"Juiced recompiliation of the", "Juiced"}},
		{"Disney's Aladdin", "AgrabahPort", []string{"Disney's Aladdin", "Aladdin"}},
		{"Xbox 360 version of Deadpool", "", []string{"Xbox 360 version of Deadpool", "Deadpool"}},
		{"Elden Ring Tarnished Edition", "", []string{"Elden Ring Tarnished Edition", "Elden Ring"}},
		{"WACCA Reverse", "Lily (Android)", []string{"WACCA Reverse"}},
	} {
		if got := (&Item{Kind: "port", ProjectName: c.project, Name: c.name}).coverTitles(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.project, got, c.want)
		}
	}
	for a, b := range map[string]string{"Head Hunter": "Headhunter", "Fallout II": "Fallout 2", "The Fancy Pants": "Fancy Pants", "Pokémon": "POKEMON"} {
		if titleKey(a) != titleKey(b) {
			t.Errorf("%q and %q are the same title", a, b)
		}
	}
	if titleKey("BioShock") == titleKey("BioShock 2") {
		t.Error("a sequel is another game")
	}
}

func TestSteamGridDBRefusesAnotherGame(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "autocomplete") {
			fmt.Fprint(w, `{"data":[{"id":1,"name":"Rocky Mountain"},{"id":2,"name":"Rocky"}]}`)
			return
		}
		fmt.Fprintf(w, `{"data":[{"url":"https://cdn/%s"}]}`, r.URL.Path)
	}))
	defer srv.Close()
	s := testService(t, newFakeUpstream(t))
	s.cfg.SteamGridDBAPI, s.cfg.SteamGridDBKey = srv.URL, "k"
	if u, _ := s.steamGridDBLookup(context.Background(), "Rocky", "cover"); !strings.HasSuffix(u, "/grids/game/2") {
		t.Errorf("exact name expected, got %q", u)
	}
	if u, _ := s.steamGridDBLookup(context.Background(), "Lily", "cover"); u != "" {
		t.Errorf("first fuzzy hit must be refused, got %q", u)
	}
}

func TestPoliteTransportPausesAfter429(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	s := testService(t, newFakeUpstream(t))
	var out any
	for i := 0; i < 3; i++ {
		if e := s.getJSON(context.Background(), srv.URL, nil, 100, &out); e == nil || e.Result != ResultRateLimited {
			t.Fatalf("rate limit expected: %v", e)
		}
	}
	if n != 1 {
		t.Fatalf("%d requests to a host that asked for a pause", n)
	}
}

func TestPrereleaseOnlyRepositories(t *testing.T) {
	limited, apiCalls := false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case strings.HasPrefix(p, "/api/"):
			apiCalls++
			if limited {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.WriteHeader(http.StatusForbidden)
			} else if p == "/api/repos/a/b/releases" {
				fmt.Fprint(w, `[{"tag_name":"v3","draft":true,"assets":[{"name":"x"}]},{"tag_name":"v2","assets":[]},{"tag_name":"v1-beta","prerelease":true,"assets":[{"name":"g.apk","browser_download_url":"https://x/g.apk"}]}]`)
			} else {
				http.NotFound(w, r)
			}
		case p == "/web/a/b/releases/latest":
			http.Redirect(w, r, "/web/a/b/releases", http.StatusFound)
		case p == "/web/a/b/releases.atom":
			fmt.Fprint(w, `<link href="https://github.com/a/b/releases/tag/plain-tag"/><link href="https://github.com/a/b/releases/tag/releases/1.2"/>`)
		case r.URL.EscapedPath() == "/web/a/b/releases/expanded_assets/releases/1.2":
			io.WriteString(w, `<a href="/a/b/releases/download/releases%2F1.2/g.apk">`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := testService(t, newFakeUpstream(t))
	s.cfg.GitHubAPI, s.cfg.GitHubWeb = srv.URL+"/api", srv.URL+"/web"
	ref := SourceRef{Provider: "github", Repo: "a/b"}
	rel, err := s.fetchRelease(context.Background(), ref, nil)
	if err != nil || rel.Tag != "v1-beta" || len(rel.Assets) != 1 {
		t.Fatalf("API: %+v %v", rel, err)
	}
	limited = true
	apiCalls = 0
	for i := 0; i < 2; i++ {
		if rel, err = s.fetchRelease(context.Background(), ref, nil); err != nil || rel.Tag != "releases/1.2" || rel.Assets[0].Name != "g.apk" {
			t.Fatalf("pages: %+v %v", rel, err)
		}
	}
	if apiCalls != 1 {
		t.Fatalf("the API was called %d times after its quota ended", apiCalls)
	}
}

// Every case here was a wrong cover found by looking at a real run.
func TestOneWordTitlesNeedMoreThanTheSameName(t *testing.T) {
	for _, c := range []struct {
		title, console, desc, article, about string
		want                                 bool
	}{
		{"BombSquad", "PC / Retro", "Port nativa de BombSquad para Android.", "Bomb Squad (video game)", "1982 video game", false},
		{"Fahrenheit", "PlayStation 2", "Port de Fahrenheit.", "Fahrenheit (1995 video game)", "1995 video game", false},
		{"Fahrenheit", "PlayStation 2", "Port de Fahrenheit.", "Fahrenheit (2005 video game)", "2005 video game", true},
		{"Switch", "Nintendo Switch", "Static recompiler for Nintendo Switch games.", "Switch (video game)", "1993 video game", false},
		{"Switch (video game)", "Nintendo Switch", "", "Panic! (1993 video game)", "1993 video game", false},
		{"Bonfire", "Xbox 360", "Bonfire: native Android ports of DS1", "Dark Souls", "2011 video game", false},
		{"Symphony", "Outros", "Recompilation project for Castlevania: Symphony of the Night", "Symphony (video game)", "2012 video game", false},
		{"Head Hunter", "Dreamcast / Saturn", "", "Headhunter (video game)", "2001 video game", true},
		{"Outlast", "PC / Retro", "Outlast native port for Android", "Outlast", "2013 video game", true},
		{"GTA 2", "PC / Retro", "", "Grand Theft Auto 2", "1999 video game", true},
	} {
		it := &Item{Kind: "port", ProjectName: c.title, Console: c.console, Description: c.desc}
		if got := it.articleFits(c.title, c.article, c.about); got != c.want {
			t.Errorf("%q → %q: got %v", c.title, c.article, got)
		}
	}
}

func TestReadmeImagesOfOthersAreSkipped(t *testing.T) {
	w := newCoverWorld(t)
	w.readme["a/b"] = `<img src="https://github.com/sponsor-co/ad/raw/main/ad.png"><img src="https://github.com/a/b/raw/main/sdk/thirdparty/tracy/manual/images/x.png">
		<img src="https://github.com/A/assets/raw/main/shot.png"><img src="https://github.com/user-attachments/assets/1-2"><a href="https://store.steampowered.com/app/42/X">Steam</a>`
	s := w.service(t)
	p, e := s.fetchRepoPage(context.Background(), "a/b")
	if e != nil || !reflect.DeepEqual(p.Images, []string{"https://github.com/A/assets/raw/main/shot.png", "https://github.com/user-attachments/assets/1-2"}) {
		t.Fatalf("images: %+v %v", p, e)
	}
	if !reflect.DeepEqual(p.SteamIDs, []int{42}) {
		t.Fatalf("steam links: %v", p.SteamIDs)
	}
}
