package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"go-backend/internal/assetkind"
)

func publicDownloadURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && (u.Port() == "" || u.Port() == "443")
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16"),
}

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || (addr.Is6() && addr.As16()[0]&0xe0 != 0x20) {
		return false
	}
	for _, network := range reservedNetworks {
		if network.Contains(addr) {
			return false
		}
	}
	return true
}

// Dial the validated address itself, including on redirects. A subsequent DNS change
// cannot redirect a community download to a service inside the server's network.
var communityHTTP = &http.Client{
	Timeout: 30 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !publicDownloadURL(req.URL) {
			return errors.New("redirecionamento de download inválido")
		}
		return nil
	},
	Transport: &http.Transport{IdleConnTimeout: 60 * time.Second, ResponseHeaderTimeout: 30 * time.Second, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port != "443" {
			return nil, errors.New("endereço de download inválido")
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		dialer := net.Dialer{Timeout: 15 * time.Second}
		for _, ip := range ips {
			if publicAddress(ip) {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				err = dialErr
			}
		}
		if err != nil {
			return nil, err
		}
		return nil, errors.New("o download exige um servidor HTTPS público")
	}},
}

// CheckPortDownload probes manual entries before they are announced to players.
func CheckPortDownload(ctx context.Context, platform, raw string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || !publicDownloadURL(req.URL) {
		return errors.New("informe um link HTTPS público direto")
	}
	req.Header.Set("Range", "bytes=0-511")
	resp, err := communityHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("não foi possível acessar o arquivo de %s", platform)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("%s retornou HTTP %d", platform, resp.StatusCode)
	}
	header, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil || len(header) == 0 || strings.HasPrefix(http.DetectContentType(header), "text/") || strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return fmt.Errorf("o link de %s precisa apontar para um instalador", platform)
	}
	if platform == "android" {
		if !strings.HasSuffix(strings.ToLower(req.URL.Path), ".apk") || !bytes.HasPrefix(header, []byte{'P', 'K', 3, 4}) {
			return errors.New("o link de Android precisa apontar para um APK")
		}
		if resp.StatusCode == http.StatusOK {
			// Origins without Range support require the whole ZIP to read its directory.
			tmp, err := os.CreateTemp("", "memorycard-apk-*")
			if err != nil {
				return err
			}
			defer os.Remove(tmp.Name())
			limit := ConfigFromEnv().MaxMirrorBytes
			n, err := io.Copy(tmp, io.LimitReader(io.MultiReader(bytes.NewReader(header), resp.Body), limit+1))
			closeErr := tmp.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			if n > limit {
				return errors.New("APK maior que o limite de download configurado")
			}
			return VerifyAPK(tmp.Name())
		}
		files, err := assetkind.ListZip(ctx, communityHTTP, raw, "MemoryCardCloud", 0)
		if err != nil {
			return errors.New("não foi possível ler o pacote Android")
		}
		for _, f := range files {
			if f.Name == "AndroidManifest.xml" && f.UncompressedSize64 > 0 {
				return nil
			}
		}
		return errors.New("arquivo Android sem manifesto de APK")
	}
	return nil
}
