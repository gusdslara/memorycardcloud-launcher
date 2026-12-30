package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeOrigin(status int, body string) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		h := http.Header{}
		if rg := r.Header.Get("Range"); rg != "" {
			h.Set("Content-Range", "bytes 0-3/9")
		}
		return &http.Response{StatusCode: status, Header: h, ContentLength: int64(len(body)), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
}

const bridgeURL = "https://github.com/a/b/releases/download/v1/Jogo-v1.zip"

func TestBridgeStreamsOfficialFile(t *testing.T) {
	b, err := openBridge(context.Background(), fakeOrigin(200, "conteudo!"), bridgeURL, "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(b.Body)
	if string(data) != "conteudo!" || b.Size != 9 || b.FileName != "Jogo-v1.zip" || b.Status != 200 {
		t.Fatalf("ponte errada: %q %+v", data, b)
	}
	b.Body.Close()
	b.Body.Close() // fechar duas vezes não pode liberar duas vagas nem travar
	if len(bridgeSlots) != 0 {
		t.Fatalf("vaga não liberada: %d", len(bridgeSlots))
	}
}

func TestBridgePassesRange(t *testing.T) {
	b, err := openBridge(context.Background(), fakeOrigin(206, "cont"), bridgeURL, "bytes=0-3")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Body.Close()
	if b.Status != 206 || b.ContentRange != "bytes 0-3/9" {
		t.Fatalf("range não repassado: %+v", b)
	}
}

func TestBridgeRefusesAndFreesSlots(t *testing.T) {
	for _, raw := range []string{"http://github.com/a.zip", "file:///etc/passwd", "https://u:p@github.com/a.zip"} {
		if _, err := openBridge(context.Background(), fakeOrigin(200, "x"), raw, ""); err == nil {
			t.Errorf("%s deveria ser recusado", raw)
		}
	}
	if _, err := openBridge(context.Background(), fakeOrigin(404, ""), bridgeURL, ""); err == nil {
		t.Error("404 da origem deveria virar erro")
	}
	if len(bridgeSlots) != 0 {
		t.Fatalf("vagas presas após erros: %d", len(bridgeSlots))
	}
	var open []*Bridge
	for range maxBridges {
		b, err := openBridge(context.Background(), fakeOrigin(200, "x"), bridgeURL, "")
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, b)
	}
	if _, err := openBridge(context.Background(), fakeOrigin(200, "x"), bridgeURL, ""); !errors.Is(err, ErrBridgeBusy) {
		t.Errorf("acima do limite deveria devolver ErrBridgeBusy, veio %v", err)
	}
	for _, b := range open {
		b.Body.Close()
	}
}
