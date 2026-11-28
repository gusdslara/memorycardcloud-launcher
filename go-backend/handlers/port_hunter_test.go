package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-backend/database"
	"go-backend/internal/assetkind"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
)

func TestHuntPlan(t *testing.T) {
	plan, err := huntPlan(HuntRequest{Game: "Dark Souls 2", Console: "Xbox 360", Platform: "android"})
	if err != nil {
		t.Fatal(err)
	}
	if plan[0].Q != "Dark Souls 2 xbox 360 android recomp" || plan[0].Platform != "android" || plan[0].Game != "Dark Souls 2" {
		t.Fatalf("first query: %+v", plan[0])
	}
	if last := plan[len(plan)-1].Q; last != "Dark Souls 2 xbox 360 android" {
		t.Fatalf("bare title query missing: %q", last)
	}
	plan, err = huntPlan(HuntRequest{Presets: []string{"x360-android", "switch-android"}})
	if err != nil || len(plan) < 10 || plan[0].Recent != 120 || plan[0].Platform != "android" {
		t.Fatalf("presets: %v %+v", err, plan)
	}
	plan, _ = huntPlan(HuntRequest{Query: "topic:rexglue android"})
	if len(plan) != 1 || !plan[0].Raw {
		t.Fatalf("raw: %+v", plan)
	}
	for _, bad := range []HuntRequest{{}, {Presets: []string{"nope"}}, {Game: "x", Platform: "amiga"}, {Game: "x", Console: "Atari"}} {
		if _, err := huntPlan(bad); err == nil {
			t.Fatalf("expected error for %+v", bad)
		}
	}
}

func TestHuntAssetPlatformAndPattern(t *testing.T) {
	cases := map[string]string{
		"ds2-arm64-v8a-release.apk": "android", "Game.ipa": "ios", "Game-macOS.dmg": "macos", "Game-x86_64.AppImage": "linux",
		"setup.exe": "windows", "game-linux-x64.tar.gz": "linux", "game-win64.zip": "windows", "game-v1.2.zip": "?",
		"textures-hd.zip": "", "checksums.txt": "", "game.apk.sha256": "", "Source code.zip": "", "game-android.zip": "android",
	}
	for name, want := range cases {
		if got := huntAssetPlatform(name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
	rel := &huntRelease{Tag: "v1.2", Assets: []huntAsset{
		{Name: "bo3-v1.2.0-arm64.apk"}, {Name: "bo3-v1.2.0-armeabi.apk"}, {Name: "bo3-v1.2.0.zip"}, {Name: "notes.txt"},
	}}
	got := huntPlatformAssets(rel, nil)
	if got["android"].Name != "bo3-v1.2.0-arm64.apk" || got["windows"].Name != "bo3-v1.2.0.zip" {
		t.Fatalf("picked: %+v", got)
	}
	if got["windows"].Pattern != `\.zip$` {
		t.Fatalf("zip pattern: %q", got["windows"].Pattern)
	}
	re := regexp.MustCompile("(?i)" + got["android"].Pattern)
	if !re.MatchString("bo3-v1.3.1-arm64.apk") || re.MatchString("bo3-v1.3.1-armeabi.apk") {
		t.Fatalf("apk pattern %q does not track the arm64 build across versions", got["android"].Pattern)
	}
}

// A release that only ships "Game-v0.3.zip": the name says nothing, the contents say Android.
func TestHuntPlatformAssetsLooksInsideZips(t *testing.T) {
	rel := &huntRelease{Tag: "v0.3", Assets: []huntAsset{{Name: "Game-v0.3.zip", URL: "u1"}, {Name: "Game-v0.3-windows.zip", URL: "u2"}, {Name: "SHA256SUMS.txt"}}}
	peeked := []string{}
	peek := func(a huntAsset) []assetkind.Inner {
		peeked = append(peeked, a.Name)
		if a.Name == "Game-v0.3.zip" {
			return []assetkind.Inner{{Platform: "android", File: "release/Game-arm64.apk"}}
		}
		return nil // unreadable: falls back to the name
	}
	got := huntPlatformAssets(rel, peek)
	if got["android"].Name != "Game-v0.3.zip" || got["android"].Inner != "release/Game-arm64.apk" {
		t.Fatalf("android: %+v", got["android"])
	}
	if got["windows"].Name != "Game-v0.3-windows.zip" || got["windows"].Inner != "" {
		t.Fatalf("windows: %+v", got["windows"])
	}
	if len(peeked) != 2 {
		t.Fatalf("peeked %v", peeked)
	}
	// a plain APK next to the zip wins over the zipped one
	rel.Assets = append(rel.Assets, huntAsset{Name: "Game-v0.3-arm64.apk"})
	if got := huntPlatformAssets(rel, peek); got["android"].Name != "Game-v0.3-arm64.apk" {
		t.Fatalf("plain apk should win: %+v", got["android"])
	}
}

func TestHuntGuesses(t *testing.T) {
	games := []struct{ repo, desc, want string }{
		{"Lazaer-YZY/ds2-sotfs-recomp", "Static recompilation of Dark Souls II: Scholar of the First Sin (Xbox 360) for Android arm64", "Dark Souls II: Scholar of the First Sin"},
		{"hardsilinder/FableDroid", "Fable II running natively on Android: static recompilation to arm64 with a Vulkan renderer. Bring your own game.", "Fable II"},
		{"RanggaCasper/MostWanted-Android", "Unofficial native Android port of Need for Speed: Most Wanted (Xbox Black Edition). The x86 code is statically recompiled", "Need for Speed: Most Wanted"},
		{"Jauidev/halo3recomp", "Port no oficial de Halo 3 (Xbox 360) a Android por recompilación estática", "Halo 3"},
		{"someone/SuperMarioWonderRecomp", "", "Super Mario Wonder"},
		{"bhuiyah/ff7-recomp-android", "FINAL FANTASY VII (PC) statically recompiled to native ARM64 Android", "FINAL FANTASY VII"},
	}
	for _, g := range games {
		if got := huntGuessGame(g.repo, g.desc); got != g.want {
			t.Errorf("%s: got %q want %q", g.repo, got, g.want)
		}
	}
	consoles := map[string]string{
		"Static recompilation of Dark Souls II (Xbox 360) for Android": "Xbox 360",
		"Diablo III (Switch) native ARM64 port to Android":             "Nintendo Switch",
		"port of the original Xbox version of Def Jam":                 "Xbox",
		"FINAL FANTASY VII (PC) statically recompiled":                 "PC / Retro",
		"God Hand PS2 static recompilation":                            "PlayStation 2",
		"a thing":                                                      "Outros",
	}
	for text, want := range consoles {
		if got := huntGuessConsole(text); got != want {
			t.Errorf("%q: got %q want %q", text, got, want)
		}
	}
	if !huntMentionsGame("Dark Souls 2", huntRepo{FullName: "a/ds2", Description: "Dark Souls II: Scholar of the First Sin"}) ||
		!huntMentionsGame("Dark Souls 2", huntRepo{FullName: "a/DarkSouls2-port"}) ||
		huntMentionsGame("Dark Souls 2", huntRepo{FullName: "a/b", Description: "Dark Souls Remastered"}) {
		t.Fatal("huntMentionsGame")
	}
}

// fakeGitHub serves the search and releases API the hunter uses.
func fakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/search/repositories", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			w.Write([]byte(`{"items":[]}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{
			{"full_name": "Lazaer-YZY/ds2-sotfs-recomp", "description": "Static recompilation of Dark Souls II: Scholar of the First Sin (Xbox 360) for Android arm64", "stargazers_count": 36, "pushed_at": "2026-11-23T10:00:00Z"},
			{"full_name": "HarbourMasters/Shipwright", "description": "PC port of Ocarina of Time", "stargazers_count": 9000},
			{"full_name": "omg/DarkSouls2-SaveEditor", "description": "Web based save editor for Dark Souls 2", "stargazers_count": 50},
			{"full_name": "nobody/darksouls2-notes", "description": "Dark Souls 2 recomp research notes", "stargazers_count": 3},
			{"full_name": "pc/ds2-pc-recomp", "description": "Dark Souls 2 recomp for Windows", "stargazers_count": 12},
		}})
	})
	mux.HandleFunc("/repos/Lazaer-YZY/ds2-sotfs-recomp/releases", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"tag_name":"v0.3","published_at":"2026-11-20T00:00:00Z","assets":[
			{"name":"ds2-v0.3-arm64.apk","browser_download_url":"https://github.com/Lazaer-YZY/ds2-sotfs-recomp/releases/download/v0.3/ds2-v0.3-arm64.apk","size":123}]}]`))
	})
	mux.HandleFunc("/repos/nobody/darksouls2-notes/releases", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	mux.HandleFunc("/repos/pc/ds2-pc-recomp/releases", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"tag_name":"v1","assets":[{"name":"ds2-win64.zip","browser_download_url":"https://x/ds2-win64.zip"}]}]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestHuntGameSignal(t *testing.T) {
	keep := []string{
		"Fable II running natively on Android: static recompilation to arm64",
		"Native Android port of Celeste (2018) running your own PC copy",
		"Unofficial Android port of Mortal Kombat: Shaolin Monks (Xbox)",
		"Port nativo de Black Ops II (Xbox 360) a Android ARM64",
	}
	drop := []string{
		"Android port of the Zed code editor",
		"KDE Connect Qt app, android port",
		"The real OrcaSlicer on Android, a native port for 3D printing",
		"Rootless port of ViPER4Android equalizer",
	}
	ok := func(t string) bool { return huntGameRE.MatchString(t) && !huntAppRE.MatchString(t) }
	for _, d := range keep {
		if !ok(d) {
			t.Errorf("should keep: %q", d)
		}
	}
	for _, d := range drop {
		if ok(d) {
			t.Errorf("should drop: %q", d)
		}
	}
}

func TestHuntRunAndSend(t *testing.T) {
	app, _, _, admin := setupPortSubTest(t)
	if err := database.DB.AutoMigrate(&models.PortCandidate{}); err != nil {
		t.Fatal(err)
	}
	srv := fakeGitHub(t)
	oldAPI, oldPause, oldPauseTok, oldRel := huntAPIBase, huntSearchPause, huntSearchPauseToken, huntReleasePause
	huntAPIBase, huntSearchPause, huntSearchPauseToken, huntReleasePause = srv.URL, 0, 0, 0
	t.Cleanup(func() {
		huntAPIBase, huntSearchPause, huntSearchPauseToken, huntReleasePause = oldAPI, oldPause, oldPauseTok, oldRel
		portHunter = &hunter{}
	})
	t.Setenv("GITHUB_TOKEN", "test-token")
	portHunter = &hunter{}
	adminGroup := app.Group("/api/admin", AuthMiddleware(), AdminMiddleware)
	MountPortHunter(adminGroup)
	tok := createRomTestToken(admin.ID)

	do := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	if code, out := do("POST", "/api/admin/hunt/run", `{"game":"Dark Souls 2","platform":"android"}`); code != fiber.StatusAccepted {
		t.Fatalf("run: %d %v", code, out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for portHunter.status().Running {
		if time.Now().After(deadline) {
			t.Fatal("hunt did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := portHunter.status()
	// Shipwright is in the catalog; the save editor is a tool; the notes repo has no release;
	// the PC recomp has no Android build. Only the APK port is left.
	if st.Found != 1 || st.InCatalog != 1 || st.NotPort != 1 || st.NoRelease != 2 || st.Error != "" {
		t.Fatalf("status: %+v", st)
	}
	code, out := do("GET", "/api/admin/hunt/candidates?platform=android", "")
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 1 {
		t.Fatalf("candidates: %d %v", code, out)
	}
	cand := items[0].(map[string]any)
	if cand["repo"] != "Lazaer-YZY/ds2-sotfs-recomp" || cand["game"] != "Dark Souls 2" || cand["console"] != "Xbox 360" || cand["platforms"] != "android" {
		t.Fatalf("candidate: %v", cand)
	}
	id := strconv.Itoa(int(cand["id"].(float64)))

	// approve in one click → public community port with a release pattern for the APK
	code, out = do("POST", "/api/admin/hunt/candidates/"+id+"/send", `{"game":"Dark Souls II: Scholar of the First Sin","approve":true}`)
	if code != 200 {
		t.Fatalf("send: %d %v", code, out)
	}
	var sub models.PortSubmission
	if err := database.DB.First(&sub).Error; err != nil || sub.Status != models.PortSubmissionApproved || sub.GithubRepo != "Lazaer-YZY/ds2-sotfs-recomp" {
		t.Fatalf("submission: %v %+v", err, sub)
	}
	var p PortSubmissionPayload
	json.Unmarshal([]byte(sub.Payload), &p)
	if p.Release == nil || p.Release.Assets["android"] != `\.apk$` || len(p.SupportedOS) != 1 || p.SupportedOS[0] != "android" || p.Console != "Xbox 360" {
		t.Fatalf("payload: %+v", p)
	}
	if code, _ := do("POST", "/api/admin/hunt/candidates/"+id+"/dismiss", ""); code != fiber.StatusConflict {
		t.Fatalf("dismissing a sent candidate: %d", code)
	}

	// second run: the repo is now a community port → nothing new
	do("POST", "/api/admin/hunt/run", `{"game":"Dark Souls 2","platform":"android"}`)
	for portHunter.status().Running {
		time.Sleep(20 * time.Millisecond)
	}
	if st := portHunter.status(); st.Found != 0 || st.InCatalog != 2 {
		t.Fatalf("second run: %+v", st)
	}
}
