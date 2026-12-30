package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sync"
	"time"
)

// Ponte do app: quando o servidor não tem cópia do arquivo, ele repassa a release oficial em streaming
// (sai do nosso domínio, mas nada é gravado em disco). Só o app pede (?ponte=1); o site e os demais
// clientes continuam recebendo o redirecionamento para a origem.

// maxBridges limita quantos downloads passam pela VPS ao mesmo tempo; acima disso a rota redireciona.
const maxBridges = 12

var (
	bridgeSlots = make(chan struct{}, maxBridges)
	// ErrBridgeBusy: todas as vagas ocupadas (quem chama redireciona para o link oficial).
	ErrBridgeBusy = errors.New("ponte de download cheia")
	// Mesma proteção de rede dos downloads da comunidade, com prazo para arquivos grandes em internet lenta.
	bridgeHTTP = &http.Client{Transport: communityHTTP.Transport, CheckRedirect: communityHTTP.CheckRedirect, Timeout: 3 * time.Hour}
)

// Bridge is an open upstream download. Body must be closed (it frees the slot).
type Bridge struct {
	Status       int
	Size         int64 // -1 when the origin does not say
	FileName     string
	ContentRange string
	Body         io.ReadCloser
}

type slotBody struct {
	io.ReadCloser
	once sync.Once
}

func (b *slotBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { <-bridgeSlots })
	return err
}

// OpenBridge starts streaming an official file. rangeHeader ("" = whole file) is passed through.
func OpenBridge(ctx context.Context, raw, rangeHeader string) (*Bridge, error) {
	return openBridge(ctx, bridgeHTTP, raw, rangeHeader)
}

func openBridge(ctx context.Context, client *http.Client, raw, rangeHeader string) (*Bridge, error) {
	u, err := url.Parse(raw)
	if err != nil || !publicDownloadURL(u) {
		return nil, errors.New("link oficial inválido")
	}
	select {
	case bridgeSlots <- struct{}{}:
	default:
		return nil, ErrBridgeBusy
	}
	free := func() { <-bridgeSlots }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		free()
		return nil, err
	}
	req.Header.Set("User-Agent", "MemoryCardCloud")
	req.Header.Set("Accept-Encoding", "identity") // o tamanho tem de bater com o arquivo
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := client.Do(req)
	if err != nil {
		free()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		free()
		return nil, fmt.Errorf("a origem respondeu HTTP %d", resp.StatusCode)
	}
	return &Bridge{
		Status: resp.StatusCode, Size: resp.ContentLength, FileName: path.Base(u.Path),
		ContentRange: resp.Header.Get("Content-Range"), Body: &slotBody{ReadCloser: resp.Body},
	}, nil
}
