package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Serve a real APK-shaped ZIP over TLS, then take the origin offline and restart the catalog.
func TestApprovedPortMirrorSurvivesOriginAndRestart(t *testing.T) {
	var binary bytes.Buffer
	w := zip.NewWriter(&binary)
	f, _ := w.Create("AndroidManifest.xml")
	f.Write([]byte("manifest"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "game.apk", time.Time{}, bytes.NewReader(binary.Bytes()))
	}))
	old := communityHTTP
	communityHTTP = upstream.Client()
	t.Cleanup(func() { communityHTTP = old; upstream.Close() })
	// Keep the request URL public-shaped while routing its socket to the test server.
	transport := communityHTTP.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
	}
	communityHTTP.Transport = transport
	const url = "https://example.com/game.apk"
	if err := CheckPortDownload(context.Background(), "android", url); err != nil {
		t.Fatal(err)
	}
	s := testService(t, newFakeUpstream(t))
	rows := []string{`{"id":"new-port","supportedOs":["android"],"downloadUrls":{"android":"https://example.com/game.apk"}}`}
	s.cfg.ApprovedPorts = func() ([]string, error) { return rows, nil }
	s.cfg.MirrorPlatform["android"] = true
	if _, err := s.Refresh(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	upstream.Close()
	restarted, err := New(s.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(getCatalog(t, restarted)["communityLive"].(map[string]any)) != 1 {
		t.Fatal("missing cached community entry")
	}
	file, err := restarted.MirrorFile("community~new-port", "android")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file.Path)
	if err != nil || !bytes.Equal(got, binary.Bytes()) {
		t.Fatalf("cached bytes: %v", err)
	}
	rows = nil
	if err := restarted.updateCommunity(); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.MirrorFile("community~new-port", "android"); err == nil {
		t.Fatal("removed submission still served")
	}
}
