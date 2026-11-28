package assetkind

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPlatform(t *testing.T) {
	cases := map[string]string{
		"ds2-arm64-v8a-release.apk": "android", "Game.ipa": "ios", "Game-macOS.dmg": "macos", "Game-x86_64.AppImage": "linux",
		"setup.exe": "windows", "game-linux-x64.tar.gz": "linux", "game-win64.zip": "windows", "game-v1.2.zip": "?",
		"textures-hd.zip": "", "checksums.txt": "", "game.apk.sha256": "", "Source code.zip": "", "game-android.zip": "android",
	}
	for name, want := range cases {
		if got := Platform(name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}

func makeZip(t *testing.T, files map[string]int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, size := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		w.Write(bytes.Repeat([]byte{'x'}, size))
	}
	zw.Close()
	return buf.Bytes()
}

func TestListZipReadsOnlyTheDirectory(t *testing.T) {
	files := map[string]int{"README.txt": 10, "Game/Game-arm64-v8a.apk": 300 << 10, "Game/Game-x86.apk": 200 << 10}
	for i := 0; i < 400; i++ { // a central directory bigger than archive/zip's 4 KB reads
		files["Game/assets/file_"+strings.Repeat("a", 40)+string(rune('a'+i%26))+"_"+time.Duration(i).String()+".bin"] = 1
	}
	body := makeZip(t, files)
	var hits, served atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		rw := &countingWriter{ResponseWriter: w, n: &served}
		http.ServeContent(rw, r, "game.zip", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()

	got, err := ListZip(context.Background(), srv.Client(), srv.URL, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(files) {
		t.Fatalf("listed %d files, want %d", len(got), len(files))
	}
	if hits.Load() > 4 {
		t.Fatalf("%d requests to list a zip", hits.Load())
	}
	if served.Load() > int64(len(body))/4 {
		t.Fatalf("read %d of %d bytes: that's a download, not a listing", served.Load(), len(body))
	}
	in := Inside(got)
	if len(in) == 0 || in[0].Platform != "android" || in[0].File != "Game/Game-arm64-v8a.apk" {
		t.Fatalf("inside: %+v", in)
	}
}

type countingWriter struct {
	http.ResponseWriter
	n *atomic.Int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.n.Add(int64(len(p)))
	return c.ResponseWriter.Write(p)
}

func TestListZipWithoutRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("PK not really"))
	}))
	defer srv.Close()
	if _, err := ListZip(context.Background(), srv.Client(), srv.URL, "", 0); err != ErrNoRange {
		t.Fatalf("got %v, want ErrNoRange", err)
	}
}

func TestInside(t *testing.T) {
	h := func(names ...string) []zip.FileHeader {
		out := make([]zip.FileHeader, len(names))
		for i, n := range names {
			out[i] = zip.FileHeader{Name: n, UncompressedSize64: 1000}
		}
		return out
	}
	cases := []struct {
		files []zip.FileHeader
		want  string
		file  string
	}{
		{h("bo3/BO3Recomp.exe", "bo3/unins000.exe", "bo3/redist/vc_redist.x64.exe"), "windows", "bo3/BO3Recomp.exe"},
		{h("Game.app/Contents/MacOS/Game", "Game.app/Contents/Info.plist"), "macos", "Game.app"},
		{h("game.ipa"), "ios", "game.ipa"},
		{h("tools/patcher.exe", "release/game-universal.apk"), "android", "release/game-universal.apk"},
		{h("__MACOSX/game.apk", "readme.md"), "", ""},
	}
	for i, c := range cases {
		in := Inside(c.files)
		if c.want == "" {
			if len(in) != 0 {
				t.Errorf("%d: got %+v, want nothing", i, in)
			}
			continue
		}
		if len(in) == 0 || in[0].Platform != c.want || in[0].File != c.file {
			t.Errorf("%d: got %+v, want %s %s", i, in, c.want, c.file)
		}
	}
}
