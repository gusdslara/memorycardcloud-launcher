package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func zipWith(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, _ := zw.Create(n)
		w.Write(bytes.Repeat([]byte("apk"), 1000))
	}
	zw.Close()
	return buf.Bytes()
}

func TestVersionsListsEveryReleaseAndLooksInsideZips(t *testing.T) {
	var srv *httptest.Server
	var apiCalls atomic.Int64
	limited := atomic.Bool{}
	inner := zipWith(t, "Game/Game-arm64.apk", "Game/readme.txt")
	mux := http.NewServeMux()
	mux.HandleFunc("/api/repos/acme/game/releases", func(w http.ResponseWriter, r *http.Request) {
		apiCalls.Add(1)
		if limited.Load() {
			http.Error(w, "rate limited", http.StatusForbidden)
			return
		}
		u := srv.URL + "/files/"
		json.NewEncoder(w).Encode([]map[string]any{
			{"tag_name": "v2.0-beta", "prerelease": true, "published_at": "2026-11-20T10:00:00Z", "html_url": "p2", "assets": []map[string]any{
				{"name": "Game-v2.0.zip", "browser_download_url": u + "inner.zip", "size": len(inner)},
				{"name": "Game-v2.0-Windows.zip", "browser_download_url": u + "w2.zip", "size": 10},
				{"name": "SHA256SUMS.txt", "browser_download_url": u + "sums", "size": 1},
			}},
			{"tag_name": "v1.1", "published_at": "2026-11-10T10:00:00Z", "html_url": "p11", "assets": []map[string]any{
				{"name": "Game-v1.1-Windows.zip", "browser_download_url": u + "w11.zip", "size": 10},
				{"name": "Game-v1.1-Android.apk", "browser_download_url": u + "a11.apk", "size": 10},
			}},
			{"tag_name": "v1.0", "published_at": "2026-10-01T10:00:00Z", "html_url": "p10", "assets": []map[string]any{
				{"name": "game_win64.zip", "browser_download_url": u + "w10.zip", "size": 10}, // older naming
			}},
			{"tag_name": "draft", "draft": true, "assets": []map[string]any{{"name": "x.zip"}}},
		})
	})
	mux.HandleFunc("/files/inner.zip", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "inner.zip", time.Time{}, bytes.NewReader(inner))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	dir := t.TempDir()
	cat, _ := json.Marshal(map[string]any{
		"schemaVersion": 1,
		"ports": []map[string]any{{
			"kind": "port", "id": "game-port", "name": "Game Port", "author": "acme", "githubRepo": "acme/game",
			"supportedOs": []string{"windows", "android"}, "downloadUrls": map[string]string{},
			"release": map[string]any{"provider": "github", "repo": "acme/game", "assets": map[string]string{"windows": "-Windows\\.zip$", "android": "-Android\\.apk$"}},
		}},
		"emulators": []any{}, "emulatorPicks": map[string]any{}, "systemOrder": []string{},
	})
	catPath := filepath.Join(dir, "catalog.json")
	os.WriteFile(catPath, cat, 0o644)
	s, err := New(Config{DataDir: filepath.Join(dir, "data"), CatalogPath: catPath, UserAgent: "test",
		GitHubAPI: srv.URL + "/api", GitHubWeb: srv.URL + "/web", MinInterval: time.Hour, MaxInterval: time.Hour, Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}

	v, err := s.Versions(context.Background(), "game-port")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Versions) != 3 {
		t.Fatalf("versions: %d", len(v.Versions))
	}
	beta, v11, v10 := v.Versions[0], v.Versions[1], v.Versions[2]
	if !beta.Prerelease || beta.Latest || !v11.Latest {
		t.Fatalf("latest/prerelease flags: beta=%+v v11=%+v", beta, v11)
	}
	if a := beta.Platforms["android"]; a.Name != "Game-v2.0.zip" || a.Inner != "Game/Game-arm64.apk" || !a.Guessed {
		t.Fatalf("APK inside the zip not found: %+v", a)
	}
	if w := beta.Platforms["windows"]; w.Name != "Game-v2.0-Windows.zip" || w.Guessed {
		t.Fatalf("windows by pattern: %+v", w)
	}
	if a := v11.Platforms["android"]; a.Name != "Game-v1.1-Android.apk" || a.Guessed {
		t.Fatalf("v1.1 android: %+v", a)
	}
	if w := v10.Platforms["windows"]; w.Name != "game_win64.zip" || !w.Guessed {
		t.Fatalf("old naming should be guessed: %+v", w)
	}
	if _, ok := v10.Platforms["android"]; ok {
		t.Fatal("v1.0 has no android build")
	}

	// cached: no new API call; and when GitHub refuses later, the last good list is served
	s.Versions(context.Background(), "game-port")
	if apiCalls.Load() != 1 {
		t.Fatalf("api calls: %d", apiCalls.Load())
	}
	limited.Store(true)
	s.versions.repos["acme/game"].at = time.Now().Add(-2 * versionsTTL)
	v, err = s.Versions(context.Background(), "game-port")
	if err != nil || !v.Stale || len(v.Versions) != 3 {
		t.Fatalf("stale fallback: err=%v stale=%v n=%d", err, v != nil && v.Stale, len(v.Versions))
	}

	if _, err := s.Versions(context.Background(), "nope"); err != ErrNotFound {
		t.Fatalf("unknown id: %v", err)
	}
}
