// Package assetkind tells which system a release file is for (from its name and, for archives, from
// what is inside) and lists what is inside a remote .zip without downloading it.
//
// Used by the port hunter (handlers/port_hunter.go) to classify new repositories and by the catalog
// (internal/catalog) to show every version of a port. Many projects publish "Game-v1.2.zip" with the
// .apk or the .exe inside: the name alone says nothing, the zip's central directory says everything,
// and reading it costs two small HTTP Range requests instead of the whole download.
package assetkind

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	NoiseRE   = regexp.MustCompile(`(?i)\.(sig|asc|sha\d*|sha\d*sum|md5|zsync|pdb|dsym|txt|json|md|yml|yaml|pdf|png|jpg|mp4)$|symbols|debug|-dbg-|source|sourceonly|\bsrc\b`)
	extraRE   = regexp.MustCompile(`(?i)texture|shader|patch|\bmods?\b|assets|\bdata\b|soundtrack|translation|font|savegame|\btools?\b`)
	ArchiveRE = regexp.MustCompile(`(?i)\.(zip|7z|rar|tar\.gz|tgz|tar\.xz|tar\.zst|tar\.bz2)$`)
	macRE     = regexp.MustCompile(`(?i)mac ?os|darwin|\bosx\b|\bmac\b|apple`)
	linuxRE   = regexp.MustCompile(`(?i)linux|steam ?deck|ubuntu|debian|flatpak`)
	winRE     = regexp.MustCompile(`(?i)windows|win(32|64)|\bwin\b|\bx64\b|x86_64-pc|msvc`)
)

// Platforms in display order.
var Platforms = []string{"android", "ios", "windows", "linux", "macos"}

// Platform guesses the system a release file is for, from its name only:
// "android", "ios", "windows", "linux", "macos", "?" (a plain archive: a PC build of unknown system,
// or an archive whose contents decide, see Inside) or "" (not a build: checksums, sources, texture packs…).
func Platform(name string) string {
	n := strings.ToLower(name)
	switch {
	case NoiseRE.MatchString(n):
		return ""
	case strings.HasSuffix(n, ".apk"), strings.HasSuffix(n, ".apks"), strings.HasSuffix(n, ".xapk"):
		return "android"
	case strings.HasSuffix(n, ".ipa"):
		return "ios"
	case strings.HasSuffix(n, ".dmg"), strings.HasSuffix(n, ".pkg"):
		return "macos"
	case strings.HasSuffix(n, ".appimage"), strings.HasSuffix(n, ".deb"), strings.HasSuffix(n, ".rpm"), strings.HasSuffix(n, ".flatpak"):
		return "linux"
	case strings.HasSuffix(n, ".exe"), strings.HasSuffix(n, ".msi"):
		return "windows"
	}
	if !ArchiveRE.MatchString(n) || extraRE.MatchString(n) {
		return ""
	}
	switch {
	case strings.Contains(n, "android"):
		return "android"
	case strings.Contains(n, "ios") && !strings.Contains(n, "bios"):
		return "ios"
	case macRE.MatchString(n):
		return "macos"
	case linuxRE.MatchString(n):
		return "linux"
	case winRE.MatchString(n):
		return "windows"
	}
	return "?"
}

// IsArchive reports whether the file is an archive (zip, 7z, tar.*…).
func IsArchive(name string) bool { return ArchiveRE.MatchString(name) }

// IsZip reports whether the contents of the file can be listed with ListZip.
func IsZip(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".zip") }

// Score ranks files of the same platform: the higher, the better pick (arm64 APK, x64 build…).
func Score(platform, name string) int {
	n := strings.ToLower(name)
	s := 0
	switch platform {
	case "android":
		if strings.HasSuffix(n, ".apk") {
			s += 10
		}
		if strings.Contains(n, "arm64") || strings.Contains(n, "aarch64") || strings.Contains(n, "universal") {
			s += 3
		}
		if strings.Contains(n, "armeabi") || strings.Contains(n, "x86") {
			s -= 3
		}
	case "windows", "linux":
		if strings.Contains(n, "x64") || strings.Contains(n, "x86_64") || strings.Contains(n, "amd64") || strings.Contains(n, "win64") {
			s += 2
		}
		if strings.Contains(n, "arm") {
			s -= 2
		}
		if strings.HasSuffix(n, ".appimage") || ArchiveRE.MatchString(n) {
			s++
		}
	case "macos":
		if strings.Contains(n, "arm64") || strings.Contains(n, "universal") || strings.Contains(n, "silicon") {
			s += 2
		}
	}
	return s
}

// Inner is what an archive turned out to hold.
type Inner struct {
	Platform string `json:"platform"`       // android | ios | windows | linux | macos
	File     string `json:"file"`           // path inside the archive of the file that decided it
	Size     int64  `json:"size,omitempty"` // uncompressed size of that file
}

// Inside decides the platform of an archive from the names of the files it holds: an .apk makes it
// an Android build, an .ipa iOS, an .app bundle or .dmg macOS, an AppImage/ELF-looking launcher Linux
// and an .exe Windows. Platforms are returned best first (an archive may carry several builds).
func Inside(files []zip.FileHeader) []Inner {
	best := map[string]Inner{}
	rank := map[string]int{}
	consider := func(p, file string, size int64, score int) {
		if cur, ok := best[p]; !ok || score > rank[p] || (score == rank[p] && size > cur.Size) {
			best[p], rank[p] = Inner{Platform: p, File: file, Size: size}, score
		}
	}
	for _, f := range files {
		name := f.Name
		low := strings.ToLower(name)
		if strings.HasPrefix(low, "__macosx/") {
			continue
		}
		base := path.Base(strings.TrimSuffix(low, "/"))
		size := int64(f.UncompressedSize64)
		switch {
		case strings.HasSuffix(low, ".apk"):
			consider("android", name, size, Score("android", base))
		case strings.HasSuffix(low, ".ipa"):
			consider("ios", name, size, 0)
		case strings.HasSuffix(low, ".dmg"), strings.Contains(low, ".app/contents/macos/"):
			app := name
			if i := strings.Index(low, ".app/"); i >= 0 {
				app = name[:i+4]
			}
			consider("macos", app, size, 0)
		case strings.HasSuffix(low, ".appimage"):
			consider("linux", name, size, 2)
		case strings.HasSuffix(low, ".exe") && !uninstallerRE.MatchString(base):
			score := 0
			if strings.Count(strings.Trim(low, "/"), "/") <= 1 { // a launcher near the top, not a redist deep inside
				score++
			}
			consider("windows", name, size, score)
		case strings.HasSuffix(low, ".msi"):
			consider("windows", name, size, -1)
		}
	}
	out := make([]Inner, 0, len(best))
	for _, p := range Platforms {
		if in, ok := best[p]; ok {
			out = append(out, in)
		}
	}
	// Android/iOS first: an archive with an APK is an Android build even if it also carries tools.
	sort.SliceStable(out, func(i, j int) bool { return mobile(out[i].Platform) && !mobile(out[j].Platform) })
	return out
}

var uninstallerRE = regexp.MustCompile(`(?i)^(unins\d*|uninstall\w*|vc_?redist\w*|dxsetup|directx\w*|crashpad_handler|crashreporter)\.exe$`)

func mobile(p string) bool { return p == "android" || p == "ios" }

// ---- remote zip listing -----------------------------------------------------------------------

// ErrNoRange: the server ignores Range requests, so listing would mean downloading the whole file.
var ErrNoRange = errors.New("o servidor não aceita leitura parcial (Range)")

// MaxListBytes caps the archives we inspect (the central directory read is small either way).
const MaxListBytes = 8 << 30

type httpReaderAt struct {
	ctx     context.Context
	client  *http.Client
	url     string
	ua      string
	size    int64
	fetches int
	// cached window [base, base+len(buf)): the central directory sits at the end of the file, so one
	// read from the first miss to the end usually serves every later read from memory.
	base int64
	buf  []byte
}

func (r *httpReaderAt) get(rangeHdr string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", rangeHdr)
	if r.ua != "" {
		req.Header.Set("User-Agent", r.ua)
	}
	return r.client.Do(req)
}

// maxWindow caps one Range read (a central directory of ~200k files).
const maxWindow = 32 << 20

func (r *httpReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || off >= r.size {
		return 0, io.EOF
	}
	end := off + int64(len(p))
	if r.buf == nil || off < r.base || end > r.base+int64(len(r.buf)) {
		r.fetches++
		if r.fetches > 6 { // a listing takes 2-3 reads; more means something odd: stop before it costs a download
			return 0, errors.New("leituras demais no zip")
		}
		to := r.size
		if to-off > maxWindow {
			to = end
			if to > r.size {
				to = r.size
			}
		}
		if to-off > maxWindow {
			return 0, errors.New("diretório do zip grande demais")
		}
		resp, err := r.get(fmt.Sprintf("bytes=%d-%d", off, to-1))
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusPartialContent {
			return 0, ErrNoRange
		}
		buf := make([]byte, to-off)
		n, err := io.ReadFull(resp.Body, buf)
		if err != nil && err != io.ErrUnexpectedEOF {
			return 0, err
		}
		r.base, r.buf = off, buf[:n]
	}
	n := copy(p, r.buf[off-r.base:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// remoteSize learns the length of the file with a 1-byte Range request (GitHub release downloads
// redirect to a CDN that honours Range; HEAD is not always allowed there).
func (r *httpReaderAt) remoteSize() (int64, error) {
	resp, err := r.get("bytes=0-0")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode != http.StatusPartialContent {
		if resp.StatusCode >= 400 {
			return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return 0, ErrNoRange
	}
	cr := resp.Header.Get("Content-Range") // bytes 0-0/12345
	i := strings.LastIndex(cr, "/")
	if i < 0 {
		return 0, ErrNoRange
	}
	n, err := strconv.ParseInt(cr[i+1:], 10, 64)
	if err != nil || n <= 0 {
		return 0, ErrNoRange
	}
	return n, nil
}

// ListZip lists the files inside a remote .zip by reading only its central directory (HTTP Range).
// size may be 0 when unknown. client should follow redirects (GitHub → CDN).
func ListZip(ctx context.Context, client *http.Client, url, userAgent string, size int64) ([]zip.FileHeader, error) {
	ra := &httpReaderAt{ctx: ctx, client: client, url: url, ua: userAgent}
	if size <= 0 {
		var err error
		if size, err = ra.remoteSize(); err != nil {
			return nil, err
		}
	}
	ra.size = size
	if size > MaxListBytes {
		return nil, fmt.Errorf("arquivo grande demais para inspecionar (%d MB)", size>>20)
	}
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return nil, err
	}
	out := make([]zip.FileHeader, 0, len(zr.File))
	for _, f := range zr.File {
		out = append(out, f.FileHeader)
		if len(out) >= 20000 {
			break
		}
	}
	return out, nil
}
