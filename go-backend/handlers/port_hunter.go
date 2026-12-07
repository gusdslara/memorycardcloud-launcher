package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"go-backend/database"
	"go-backend/internal/assetkind"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Port hunter ("robô caçador de ports"): a server-side bot the superadmin drives from the site.
//
// The catalog itself is built offline (scripts/catalog, Node) and embedded in the binary, so new
// ports only showed up after a rebuild + deploy. The hunter closes that gap on the running server:
// it searches GitHub (by game, subject/genre, console and target platform, or with ready-made
// presets such as "Xbox 360 → Android"), keeps only repositories that look like a port/recomp and
// publish a real binary (.apk, .ipa, .exe, AppImage…), skips what the catalog already has and
// stores the rest as candidates (models.PortCandidate). The superadmin then sends a candidate to
// the community ports (models.PortSubmission: pending, or approved in one click) or dismisses it.
//
//	GET    /api/admin/hunt/status                       progress, presets, counters, last log
//	POST   /api/admin/hunt/run        {game,subject,console,platform,query,presets[],minStars,anyRelease,recentDays}
//	POST   /api/admin/hunt/stop
//	GET    /api/admin/hunt/candidates?status=new&platform=android&console=&q=&page=1&size=50
//	POST   /api/admin/hunt/candidates/:id/send     {game,name,console,portType,approve}
//	POST   /api/admin/hunt/candidates/:id/dismiss  (also /restore)
//	POST   /api/admin/hunt/candidates/dismiss      {ids:[…]}
//
// Polite: own User-Agent, GITHUB_TOKEN when set (30 searches/min instead of 10), waits for the rate
// limit reset instead of hammering, one run at a time. PORT_HUNT=false disables the scheduled runs
// (presets every PORT_HUNT_INTERVAL, default 12h); manual runs always work.

var (
	huntAPIBase = "https://api.github.com"
	huntWebBase = "https://github.com"
	huntHTTP    = &http.Client{Timeout: 25 * time.Second}
	// Pause between searches: GitHub allows 10/min without a token and 30/min with one.
	huntSearchPause      = 6500 * time.Millisecond
	huntSearchPauseToken = 2200 * time.Millisecond
	huntReleasePause     = 350 * time.Millisecond
	huntMaxRateWait      = 90 * time.Second
	huntFirstRun         = 5 * time.Minute
)

const (
	huntUA           = "MemoryCardCloud-PortHunter/1.0 (+https://memorycard.cloud)"
	huntMaxRepos     = 400 // releases checked per run
	huntLogLines     = 200
	huntRecheckAfter = 20 * time.Hour
)

type huntPreset struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Platform string   `json:"platform,omitempty"` // only keep candidates with a build for it
	Console  string   `json:"console,omitempty"`
	Queries  []string `json:"queries"`
}

// Ready-made hunts. The Android recomp scene (Xbox 360/Switch/PC → APK) barely uses topics, so these
// are plain-text searches over name + description, limited to recently pushed repositories.
var huntPresets = []huntPreset{
	{ID: "x360-android", Label: "Xbox 360 → Android (APK)", Platform: "android", Console: "Xbox 360", Queries: []string{
		"xbox 360 android recomp", "xbox 360 android port", "xbox 360 android recompilation", "xbox 360 android arm64",
		"rexglue android", "xenonrecomp android", "x360 android recompiled"}},
	{ID: "switch-android", Label: "Switch / Switch 2 → Android (APK)", Platform: "android", Console: "Nintendo Switch", Queries: []string{
		"switch android recomp", "switch android recompilation", "nintendo switch android port", "nintendo switch natively android",
		"nxnative android", "switch 2 android recomp"}},
	{ID: "pc-android", Label: "PC → Android (APK)", Platform: "android", Console: "PC / Retro", Queries: []string{
		"pc recompiled android arm64", "x86 recompilation android", "native android port bring your own", "android port steam copy",
		"recompiled native arm64 android pc game"}},
	{ID: "xbox-android", Label: "Xbox original → Android (APK)", Platform: "android", Console: "Xbox", Queries: []string{
		"original xbox android port", "XboxXBE-Recomp android", "xbox android arm64 recompiled"}},
	{ID: "playstation-android", Label: "PlayStation (PS1/PS2/PS3/PSP) → Android", Platform: "android", Queries: []string{
		"ps2 recomp android", "ps2 android port recompilation", "ps3 recomp android", "psp recompilation android", "ps1 recomp android"}},
	{ID: "nintendo-android", Label: "N64 / GameCube / Wii / 3DS → Android", Platform: "android", Queries: []string{
		"n64 recomp android", "gamecube recomp android", "wii recompilation android", "3ds recomp android", "gba recomp android"}},
	{ID: "any-android", Label: "Qualquer recomp/port com APK", Platform: "android", Queries: []string{
		"android arm64 recompilation", "android arm64 recomp", "static recompilation android", "recomp android apk",
		"unofficial android port", "native android port"}},
	{ID: "ios", Label: "iPhone / iPad (IPA)", Platform: "ios", Queries: []string{
		"ios recomp", "ios port ipa", "ios recompilation", "iphone native port"}},
	{ID: "x360-recomp", Label: "Recompilações de Xbox 360", Console: "Xbox 360", Queries: []string{
		"topic:xenonrecomp", "topic:rexglue", "topic:xbox-360 topic:recompilation"}},
	{ID: "pc-recomps", Label: "Recomps e ports novos de PC (Windows/Linux/macOS)", Queries: []string{
		"static recompilation", "recomp in:name", "recompiled in:name", "pc port in:description", "native pc port",
		"decompilation pc port", "xenonrecomp", "rexglue", "n64recomp"}},
}

var huntConsoleWords = map[string][]string{
	"Xbox 360": {"xbox 360"}, "Xbox": {"xbox"}, "Nintendo Switch": {"switch"}, "Nintendo 64": {"n64"},
	"GameCube / Wii": {"gamecube", "wii"}, "Wii U": {"wii u"}, "PlayStation 1": {"ps1"}, "PlayStation 2": {"ps2"},
	"PlayStation 3": {"ps3"}, "PlayStation 4": {"ps4"}, "PlayStation 5": {"ps5"}, "PlayStation Portable": {"psp"},
	"Nintendo DS / 3DS": {"3ds", "nds"}, "Game Boy / GBA": {"gba"}, "Super Nintendo": {"snes"}, "NES": {"nes"},
	"Sega Genesis / CD": {"genesis"}, "Dreamcast / Saturn": {"dreamcast", "saturn"}, "Arcade": {"arcade"}, "PC / Retro": {"pc"},
}

// HuntRequest is what the superadmin asks for.
type HuntRequest struct {
	Game       string   `json:"game"`       // "Dark Souls 2"
	Subject    string   `json:"subject"`    // genre or theme: "racing", "dragon ball", "source engine"
	Console    string   `json:"console"`    // console of origin (PortSubmission names)
	Platform   string   `json:"platform"`   // target: android | ios | windows | linux | macos ("" = any)
	Query      string   `json:"query"`      // raw GitHub search, used as is
	Presets    []string `json:"presets"`    // ids of huntPresets
	MinStars   int      `json:"minStars"`   // default 0
	AnyRelease bool     `json:"anyRelease"` // keep repositories without a downloadable binary too
	RecentDays int      `json:"recentDays"` // only repositories pushed in the last N days (presets default to 120)
	RequestID  uint     `json:"requestId"`  // a player's game request (game_requests.go) this hunt answers
}

type huntQuery struct {
	Q        string
	Platform string
	Console  string
	Game     string
	Raw      bool
	Recent   int
}

func huntFields(s string) string { return strings.Join(strings.Fields(s), " ") }

// huntPlan turns a request into the list of GitHub searches to run.
func huntPlan(req HuntRequest) ([]huntQuery, error) {
	req.Game, req.Subject, req.Query = huntFields(req.Game), huntFields(req.Subject), huntFields(req.Query)
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	if req.Platform != "" && !reviewPlatforms[req.Platform] {
		return nil, errors.New("Plataforma inválida: " + req.Platform)
	}
	if req.Console != "" && !portSubConsoles[req.Console] {
		return nil, errors.New("Console inválido: " + req.Console)
	}
	if len(req.Game) > 120 || len(req.Subject) > 120 || len(req.Query) > 200 {
		return nil, errors.New("Texto de busca longo demais")
	}
	var out []huntQuery
	seen := map[string]bool{}
	add := func(q huntQuery) {
		q.Q = huntFields(q.Q)
		k := strings.ToLower(q.Q) + "|" + q.Platform
		if q.Q == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, q)
	}
	for _, id := range req.Presets {
		found := false
		for _, p := range huntPresets {
			if p.ID != id {
				continue
			}
			found = true
			recent := req.RecentDays
			if recent <= 0 {
				recent = 120
			}
			for _, q := range p.Queries {
				add(huntQuery{Q: q, Platform: p.Platform, Console: p.Console, Recent: recent})
			}
		}
		if !found {
			return nil, errors.New("Busca pronta desconhecida: " + id)
		}
	}
	if req.Query != "" {
		add(huntQuery{Q: req.Query, Platform: req.Platform, Console: req.Console, Game: req.Game, Raw: true, Recent: req.RecentDays})
	}
	if req.Game != "" || req.Subject != "" || req.Console != "" {
		platformWord := ""
		if req.Platform != "" && req.Platform != "windows" {
			platformWord = req.Platform
		}
		consoles := huntConsoleWords[req.Console]
		if len(consoles) == 0 {
			consoles = []string{""}
		}
		kinds := []string{"recomp", "port", "recompilation", "recompiled", "native"}
		if req.Game != "" {
			// with a game the bare title is worth a search too ("GDroid: Garry's Mod for Android")
			kinds = []string{"recomp", "port", "recompilation", "decomp", "recompiled", ""}
		}
		for _, kind := range kinds {
			for _, cw := range consoles {
				add(huntQuery{Q: strings.Join([]string{req.Game, req.Subject, cw, platformWord, kind}, " "),
					Platform: req.Platform, Console: req.Console, Game: req.Game, Recent: req.RecentDays})
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Diga o que procurar: um jogo, um assunto, um console ou uma busca pronta")
	}
	return out, nil
}

// ---- GitHub ------------------------------------------------------------------------------

type huntRepo struct {
	FullName    string   `json:"full_name"`
	Description string   `json:"description"`
	Stars       int      `json:"stargazers_count"`
	Topics      []string `json:"topics"`
	Fork        bool     `json:"fork"`
	Archived    bool     `json:"archived"`
	PushedAt    string   `json:"pushed_at"`
}

type huntAsset struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Size    int64  `json:"size,omitempty"`
	Pattern string `json:"pattern,omitempty"`
	// Inner: for an archive, the file inside it that made it a build of this platform
	// ("Game/Game-arm64.apk" inside "Game-v1.2.zip"). The app extracts it on install.
	Inner string `json:"inner,omitempty"`
}

type huntRelease struct {
	Tag    string
	At     *time.Time
	Assets []huntAsset
}

var errHuntRateLimited = errors.New("limite de pedidos do GitHub")

// huntGet performs one request. On a rate limit (403/429 with a reset) it waits once, up to huntMaxRateWait.
func (h *hunter) huntGet(ctx context.Context, u string, api bool, client *http.Client) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", huntUA)
		if api {
			req.Header.Set("Accept", "application/vnd.github+json")
			if h.token != "" {
				req.Header.Set("Authorization", "Bearer "+h.token)
			}
		}
		h.count(func(s *huntStatus) { s.Requests++ })
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		limited := resp.StatusCode == http.StatusTooManyRequests ||
			(resp.StatusCode == http.StatusForbidden && (resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != ""))
		if !limited {
			return resp, nil
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		wait := 30 * time.Second
		if ra, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && ra > 0 {
			wait = time.Duration(ra) * time.Second
		} else if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && reset > 0 {
			wait = time.Until(time.Unix(reset, 0)) + 2*time.Second
		}
		if attempt > 0 || wait > huntMaxRateWait {
			return nil, errHuntRateLimited
		}
		if wait < time.Second {
			wait = time.Second
		}
		h.logf("limite do GitHub: esperando %ds", int(wait.Seconds()))
		if err := sleepCtx(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (h *hunter) searchRepos(ctx context.Context, q huntQuery, page int) ([]huntRepo, error) {
	query := q.Q
	if !q.Raw || !strings.Contains(query, "fork:") {
		query += " fork:true"
	}
	if q.Recent > 0 && !strings.Contains(query, "pushed:") {
		query += " pushed:>" + time.Now().AddDate(0, 0, -q.Recent).Format("2006-01-02")
	}
	u := fmt.Sprintf("%s/search/repositories?q=%s&sort=stars&order=desc&per_page=50&page=%d", huntAPIBase, url.QueryEscape(query), page)
	resp, err := h.huntGet(ctx, u, true, huntHTTP)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnprocessableEntity {
		return nil, errors.New("o GitHub recusou a busca (422): " + q.Q)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("busca: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Items []huntRepo `json:"items"`
	}
	// Some repositories carry descriptions of hundreds of KB: a page of 50 can pass 10 MB.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 96<<20)).Decode(&body); err != nil {
		return nil, err
	}
	for i := range body.Items {
		body.Items[i].Description = truncateRunes(body.Items[i].Description, 600)
	}
	return body.Items, nil
}

var (
	huntTagRE   = regexp.MustCompile(`/releases/tag/([^"?#]+)`)
	huntAssetRE = regexp.MustCompile(`href="(/[^"/]+/[^"/]+/releases/download/[^"]+)"`)
)

// latestRelease returns the newest release with files. With a token it uses the API (pre-releases
// included: most Android recomps only publish those); without one, the release pages (no API quota).
func (h *hunter) latestRelease(ctx context.Context, repo string) (*huntRelease, error) {
	if h.token != "" {
		resp, err := h.huntGet(ctx, huntAPIBase+"/repos/"+repo+"/releases?per_page=5", true, huntHTTP)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("releases: HTTP %d", resp.StatusCode)
		}
		var rels []struct {
			Tag       string    `json:"tag_name"`
			Draft     bool      `json:"draft"`
			Published time.Time `json:"published_at"`
			Assets    []struct {
				Name string `json:"name"`
				URL  string `json:"browser_download_url"`
				Size int64  `json:"size"`
			} `json:"assets"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rels); err != nil {
			return nil, err
		}
		for _, r := range rels {
			if r.Draft || len(r.Assets) == 0 {
				continue
			}
			out := &huntRelease{Tag: r.Tag}
			if !r.Published.IsZero() {
				at := r.Published
				out.At = &at
			}
			for _, a := range r.Assets {
				out.Assets = append(out.Assets, huntAsset{Name: a.Name, URL: a.URL, Size: a.Size})
			}
			return out, nil
		}
		return nil, nil
	}
	// No token: /releases lists the newest first (pre-releases included).
	page, status, err := h.getText(ctx, huntWebBase+"/"+repo+"/releases")
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("releases: HTTP %d", status)
	}
	m := huntTagRE.FindStringSubmatch(page)
	if m == nil {
		return nil, nil
	}
	tag, err := url.PathUnescape(m[1])
	if err != nil {
		tag = m[1]
	}
	assets, status, err := h.getText(ctx, huntWebBase+"/"+repo+"/releases/expanded_assets/"+url.PathEscape(tag))
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, nil
	}
	out := &huntRelease{Tag: tag}
	seen := map[string]bool{}
	for _, am := range huntAssetRE.FindAllStringSubmatch(assets, -1) {
		href := strings.ReplaceAll(am[1], "&amp;", "&")
		name := href[strings.LastIndex(href, "/")+1:]
		if un, err := url.PathUnescape(name); err == nil {
			name = un
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out.Assets = append(out.Assets, huntAsset{Name: name, URL: huntWebBase + href})
	}
	if len(out.Assets) == 0 {
		return nil, nil
	}
	return out, nil
}

func (h *hunter) getText(ctx context.Context, u string) (string, int, error) {
	resp, err := h.huntGet(ctx, u, false, huntHTTP)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), resp.StatusCode, err
}

// ---- classification ---------------------------------------------------------------------

var huntVersionRE = regexp.MustCompile(`\d+(?:[._]\d+)*`)

// File classification lives in internal/assetkind (shared with the catalog's version list).
func huntAssetPlatform(name string) string     { return assetkind.Platform(name) }
func huntAssetScore(platform, name string) int { return assetkind.Score(platform, name) }

func huntExt(name string) string {
	n := strings.ToLower(name)
	for _, e := range []string{".tar.gz", ".tar.xz", ".tar.zst", ".tar.bz2"} {
		if strings.HasSuffix(n, e) {
			return e
		}
	}
	if i := strings.LastIndex(n, "."); i >= 0 {
		return n[i:]
	}
	return ""
}

// huntAssetPattern builds the per-platform filename pattern the catalog uses to find the same file in
// future releases: just the extension when it is the only file of that kind, else the name with the
// version numbers loosened.
func huntAssetPattern(name string, all []huntAsset) string {
	ext := huntExt(name)
	same := 0
	for _, a := range all {
		if huntExt(a.Name) == ext && !assetkind.NoiseRE.MatchString(a.Name) {
			same++
		}
	}
	if ext != "" && same == 1 {
		return regexp.QuoteMeta(ext) + "$"
	}
	base := name[:len(name)-len(ext)]
	var b strings.Builder
	last := 0
	for _, loc := range huntVersionRE.FindAllStringIndex(base, -1) {
		b.WriteString(regexp.QuoteMeta(base[last:loc[0]]))
		b.WriteString(`[\d._]+`)
		last = loc[1]
	}
	b.WriteString(regexp.QuoteMeta(base[last:]))
	p := "^" + b.String() + regexp.QuoteMeta(ext) + "$"
	if len(p) > 200 {
		return regexp.QuoteMeta(ext) + "$"
	}
	return p
}

// huntPlatformAssets picks the best file per platform. A plain archive counts as the Windows build
// when the release has no explicit Windows file (PC recomps usually ship a bare .zip).
//
// peek (optional) lists what a .zip holds: "Game-v1.2.zip" with an .apk inside is the Android build,
// not a Windows one, and "Game-android.zip" is confirmed (or not) by its contents. A file read from
// the contents ranks just below the same file published on its own.
func huntPlatformAssets(rel *huntRelease, peek func(huntAsset) []assetkind.Inner) map[string]huntAsset {
	out := map[string]huntAsset{}
	if rel == nil {
		return out
	}
	best := map[string]int{}
	pick := func(p string, a huntAsset, sc int) {
		if _, ok := out[p]; !ok || sc > best[p] {
			out[p], best[p] = a, sc
		}
	}
	var plain *huntAsset
	for i := range rel.Assets {
		a := rel.Assets[i]
		p := huntAssetPlatform(a.Name)
		if p == "" {
			continue
		}
		if peek != nil && assetkind.IsZip(a.Name) && p != "linux" && p != "macos" {
			if inner := peek(a); len(inner) > 0 {
				for _, in := range inner {
					b := a
					b.Inner = in.File
					pick(in.Platform, b, huntAssetScore(in.Platform, path.Base(in.File))-1)
				}
				continue
			}
		}
		if p == "?" {
			if plain == nil {
				plain = &rel.Assets[i]
			}
			continue
		}
		pick(p, a, huntAssetScore(p, a.Name))
	}
	if _, ok := out["windows"]; !ok && plain != nil {
		out["windows"] = *plain
	}
	for p, a := range out {
		a.Pattern = huntAssetPattern(a.Name, rel.Assets)
		out[p] = a
	}
	return out
}

// huntPeeker lists the contents of up to `max` zips of one release (two small Range requests each).
func (h *hunter) huntPeeker(ctx context.Context, repo string, max int) func(huntAsset) []assetkind.Inner {
	n := 0
	return func(a huntAsset) []assetkind.Inner {
		if n >= max || a.URL == "" {
			return nil
		}
		n++
		h.count(func(s *huntStatus) { s.Requests += 2; s.Peeked++ })
		files, err := assetkind.ListZip(ctx, huntHTTP, a.URL, huntUA, a.Size)
		if err != nil {
			h.logf("%s: não deu para olhar dentro de %s: %v", repo, a.Name, err)
			return nil
		}
		inner := assetkind.Inside(files)
		if len(inner) > 0 {
			h.logf("%s: %s tem %s dentro (%s)", repo, a.Name, inner[0].File, inner[0].Platform)
		}
		return inner
	}
}

var (
	huntPortWordsRE = regexp.MustCompile(`(?i)\b(recomp\w*|decomp\w*|port(ed|s)?|nativ[eo]\w*|reimplementation|remake|source[- ]port|recompila\w*|rex ?glue|xenonrecomp|n64recomp)\b`)
	huntToolRE      = regexp.MustCompile(`(?i)\b(mod manager|mod loader|mod menu|emulator for|is an emulator|toolkit|sdk|library|framework|plugin|add-?on|server emulator|dedicated server|wiki|issue tracker|save editor|trainer|cheats?|docker|gamemode|texture pack|randomizer|archipelago|vscode|linter|boilerplate|template|awesome list|curated list|navigation site|导航)\b`)
)

// "port" alone is a weak word on GitHub ("Android port of the Zed editor"): a preset/subject hunt also
// wants a sign that the repository is about a game, and no sign that it is a regular app.
var (
	huntGameRE = regexp.MustCompile(`(?i)\b(games?|gaming|jogos?|juegos?|recomp\w*|decomp\w*|xbox|x360|playstation|ps[1-5]|psx|psp|vita|switch|nintendo|gamecube|wii ?u?|n64|3ds|nds|gba|snes|nes|dreamcast|saturn|arcade|rex ?glue|xenonrecomp|n64recomp|nxnative|roms?|iso|disc|steam|your own|game files|speedrun|fps|rpg)\b`)
	huntAppRE  = regexp.MustCompile(`(?i)\b(code editor|text editor|ide|slicer|brightness|kde connect|comfyui|android auto|wallpapers?|keyboard|web browser|terminal emulator|mock location|xposed|magisk|vpn|music player|video player|camera app|photo editor|film|note-?taking|home assistant|launcher for|minecraft (launcher|client)|mod ?pack|equalizer|file manager|password manager|3d printing|linux desktop)\b`)
)

func huntText(r huntRepo) string {
	return r.FullName + " " + r.Description + " " + strings.Join(r.Topics, " ")
}

var huntRoman = map[string]string{"ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8"}

func huntTokens(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := f[:0]
	for _, t := range f {
		if t == "s" || t == "the" || t == "of" || t == "a" {
			continue
		}
		if n, ok := huntRoman[t]; ok {
			t = n
		}
		out = append(out, t)
	}
	return out
}

// huntMentionsGame: every word of the game's title appears in the repository's name/description/topics
// ("Dark Souls 2" matches "Dark Souls II: Scholar of the First Sin" and "darksouls2-recomp").
func huntMentionsGame(game string, r huntRepo) bool {
	want := huntTokens(game)
	if len(want) == 0 {
		return true
	}
	have := huntTokens(huntText(r))
	set := map[string]bool{}
	for _, t := range have {
		set[t] = true
	}
	all := true
	for _, t := range want {
		if !set[t] {
			all = false
			break
		}
	}
	return all || strings.Contains(strings.Join(have, ""), strings.Join(want, ""))
}

var huntConsoleREs = []struct {
	re      *regexp.Regexp
	console string
}{
	{regexp.MustCompile(`(?i)xbox ?360|\bx360\b|rex ?glue|xenonrecomp|xenia`), "Xbox 360"},
	{regexp.MustCompile(`(?i)\bswitch\b|\bnvn\b|nxnative|\bnx\b`), "Nintendo Switch"},
	{regexp.MustCompile(`(?i)\bxbox\b|\bxbe\b`), "Xbox"},
	{regexp.MustCompile(`(?i)nintendo 64|\bn64`), "Nintendo 64"},
	{regexp.MustCompile(`(?i)wii ?u\b`), "Wii U"},
	{regexp.MustCompile(`(?i)gamecube|\bwii\b|\bgcn?\b`), "GameCube / Wii"},
	{regexp.MustCompile(`(?i)\bps5\b|playstation 5`), "PlayStation 5"},
	{regexp.MustCompile(`(?i)\bps4\b|playstation 4`), "PlayStation 4"},
	{regexp.MustCompile(`(?i)\bps3\b|playstation 3`), "PlayStation 3"},
	{regexp.MustCompile(`(?i)\bps2\b|playstation 2`), "PlayStation 2"},
	{regexp.MustCompile(`(?i)\bpsp\b|playstation portable`), "PlayStation Portable"},
	{regexp.MustCompile(`(?i)\bps1\b|\bpsx\b|playstation`), "PlayStation 1"},
	{regexp.MustCompile(`(?i)\b3ds\b|\bnds\b|nintendo ds`), "Nintendo DS / 3DS"},
	{regexp.MustCompile(`(?i)\bgba\b|game ?boy`), "Game Boy / GBA"},
	{regexp.MustCompile(`(?i)\bsnes\b|super nintendo|super famicom`), "Super Nintendo"},
	{regexp.MustCompile(`(?i)\bnes\b|famicom`), "NES"},
	{regexp.MustCompile(`(?i)dreamcast|saturn`), "Dreamcast / Saturn"},
	{regexp.MustCompile(`(?i)genesis|mega ?drive|sega cd`), "Sega Genesis / CD"},
	{regexp.MustCompile(`(?i)arcade|neo ?geo`), "Arcade"},
	{regexp.MustCompile(`(?i)\bpc\b|windows|\bx86\b|steam|\bdos\b|\bgog\b`), "PC / Retro"},
}

func huntGuessConsole(text string) string {
	for _, c := range huntConsoleREs {
		if c.re.MatchString(text) {
			return c.console
		}
	}
	return "Outros"
}

func huntGuessType(text string) string {
	t := strings.ToLower(text)
	switch {
	case strings.Contains(t, "decomp"):
		return "decomp"
	case strings.Contains(t, "source port"), strings.Contains(t, "reimplementation"), strings.Contains(t, "engine re"):
		return "source_port"
	case strings.Contains(t, "remake"):
		return "remake"
	}
	return "recomp"
}

var (
	huntOfRE     = regexp.MustCompile(`(?i)\b(?:recompilation|recompila[cç][aã]o|recompilaci[oó]n|recomp|port|decompilation|decomp|reimplementation|remake|version|build|release|copy)(?: no oficial| n[aã]o oficial| nativ[oa])* (?:of|de|do|da|del) (?:the original |the |your own |your |o |a |el |la )?(.+)`)
	huntCutRE    = regexp.MustCompile(`(?i) \(| (?:for|to|on) (?:android|ios|iphone|pc\b|windows|linux|mac\w*|arm\w*|nativ\w*|x64|x86\w*|the |steam|nintendo|switch|new 3ds|aarch\w*|c\+\+|modern)| using | via | with | by | from | running | rodando | para | a android|, |\. | - | — | – |;| que | that | which | natively| statically| recompiled| \d{3,4}p\b`)
	huntStartRE  = regexp.MustCompile(`^(.+?)(?: \(| running natively| rodando nativamente| natively| recompiled| statically| static | native | for Android| on Android| Android port| para Android| PC port| is | - | — )`)
	huntBadGame  = regexp.MustCompile(`(?i)\b(port|recomp\w*|unofficial|experimental|native|static|android|project|this|open source|all-in-one|fork|games?)\b`)
	huntCamelRE  = regexp.MustCompile(`([a-z])([A-Z])`)
	huntRepoDrop = map[string]bool{"recomp": true, "recompiled": true, "recompilation": true, "decomp": true, "android": true, "port": true,
		"native": true, "pc": true, "arm64": true, "mobile": true, "release": true, "releases": true, "nx": true, "xbe": true, "re": true,
		"static": true, "unofficial": true, "ios": true, "apk": true, "nativo": true, "product": true}
)

// huntGuessGame extracts the game's title from the description, falling back to the repository name.
// A guess is all it is: the superadmin confirms or fixes it before sending the candidate on.
func huntGuessGame(repo, description string) string {
	clean := func(s string) string {
		if loc := huntCutRE.FindStringIndex(s + " "); loc != nil && loc[0] < len(s) {
			s = s[:loc[0]]
		}
		s = strings.Trim(huntFields(s), " .:,!\"'*`")
		if n := len([]rune(s)); n < 2 || n > 70 {
			return ""
		}
		return s
	}
	if m := huntOfRE.FindStringSubmatch(description); m != nil {
		if g := clean(m[1]); g != "" && !huntBadGame.MatchString(g) {
			return g
		}
	}
	if m := huntStartRE.FindStringSubmatch(description); m != nil {
		g := clean(m[1])
		if g != "" && unicode.IsUpper([]rune(g)[0]) && !huntBadGame.MatchString(g) {
			return g
		}
	}
	name := repo[strings.Index(repo, "/")+1:]
	name = huntCamelRE.ReplaceAllString(name, "$1 $2")
	var words []string
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' }) {
		if huntRepoDrop[strings.ToLower(w)] {
			continue
		}
		if w == strings.ToLower(w) && len(w) > 3 {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		words = append(words, w)
	}
	if len(words) == 0 {
		return name
	}
	return strings.Join(words, " ")
}

// ---- the bot -------------------------------------------------------------------------------

type huntStatus struct {
	Running    bool       `json:"running"`
	Trigger    string     `json:"trigger,omitempty"`   // admin | schedule | pedido
	Game       string     `json:"game,omitempty"`      // game hunted (manual or request)
	RequestID  uint       `json:"requestId,omitempty"` // game request being answered
	Phase      string     `json:"phase,omitempty"`     // search | releases | done
	Current    string     `json:"current,omitempty"`
	Done       int        `json:"done"`
	Total      int        `json:"total"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Queries    []string   `json:"queries,omitempty"`

	Requests  int `json:"requests"`
	ReposSeen int `json:"reposSeen"` // distinct repositories the searches returned
	InCatalog int `json:"inCatalog"` // already a port of ours
	Known     int `json:"known"`     // already a candidate (updated or left alone)
	NotPort   int `json:"notPort"`   // filtered out: tool, mod, off-topic…
	NoRelease int `json:"noRelease"` // no downloadable binary (or not for the wanted platform)
	Peeked    int `json:"peeked"`    // zips whose contents were listed (APK/EXE inside an archive)

	CatalogHits []string `json:"catalogHits,omitempty"` // catalog port ids a game hunt ran into
	Found       int      `json:"found"`                 // new candidates
	Errors      int      `json:"errors"`

	Error string   `json:"error,omitempty"`
	Log   []string `json:"log,omitempty"`
}

type hunter struct {
	mu     sync.Mutex
	st     huntStatus
	cancel context.CancelFunc
	token  string
	db     *gorm.DB
}

var portHunter = &hunter{}

func (h *hunter) count(fn func(*huntStatus)) {
	h.mu.Lock()
	fn(&h.st)
	h.mu.Unlock()
}

func (h *hunter) logf(format string, a ...any) {
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, a...)
	h.mu.Lock()
	h.st.Log = append(h.st.Log, truncateRunes(line, 300))
	if n := len(h.st.Log); n > huntLogLines {
		h.st.Log = append([]string(nil), h.st.Log[n-huntLogLines:]...)
	}
	h.mu.Unlock()
}

func (h *hunter) status() huntStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.st
	s.Log = append([]string(nil), h.st.Log...)
	s.Queries = append([]string(nil), h.st.Queries...)
	return s
}

var errHuntBusy = errors.New("o robô caçador já está rodando")

// start launches a hunt in the background. One at a time.
func (h *hunter) start(req HuntRequest, trigger string) error {
	plan, err := huntPlan(req)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.st.Running {
		h.mu.Unlock()
		return errHuntBusy
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	now := time.Now()
	qs := make([]string, len(plan))
	for i, q := range plan {
		qs[i] = q.Q
	}
	h.st = huntStatus{Running: true, Trigger: trigger, Phase: "search", Total: len(plan), StartedAt: &now, Queries: qs,
		Game: huntFields(req.Game), RequestID: req.RequestID}
	h.cancel = cancel
	h.token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	h.db = database.DB
	h.mu.Unlock()
	go func() {
		defer cancel()
		err := h.run(ctx, req, plan)
		// The candidates found before an error (e.g. GitHub rate limit halfway through) are already
		// saved: publish them too, otherwise a scheduled hunt that hits the limit never feeds "Novidades".
		// Only a hunt the superadmin stopped is left alone.
		if trigger == "schedule" && !errors.Is(err, context.Canceled) {
			if n := huntAutoPublish(ctx, now); n > 0 {
				log.Printf("[hunt] %d ports publicados sozinhos", n)
			}
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		end := time.Now()
		h.mu.Lock()
		h.st.Running, h.st.FinishedAt, h.st.Phase, h.st.Current = false, &end, "done", ""
		if err != nil {
			if errors.Is(err, context.Canceled) {
				h.st.Error = "interrompido"
			} else {
				h.st.Error = err.Error()
			}
		}
		found, final := h.st.Found, h.st
		h.mu.Unlock()
		gameReqHuntDone(req.RequestID, final, err)

		log.Printf("[hunt] %s: %d candidatos novos (erro: %v)", trigger, found, err)
	}()
	return nil
}

func (h *hunter) stop() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.st.Running || h.cancel == nil {
		return false
	}
	h.cancel()
	return true
}

type huntHit struct {
	repo  huntRepo
	query huntQuery
}

func (h *hunter) run(ctx context.Context, req HuntRequest, plan []huntQuery) error {
	pause := huntSearchPause
	if h.token != "" {
		pause = huntSearchPauseToken
	} else {
		h.logf("sem GITHUB_TOKEN: 10 buscas por minuto e releases lidas pela página do GitHub")
	}
	hits := map[string]*huntHit{}
	var order []string
	var searchErr error
searches:
	for i, q := range plan {
		h.count(func(s *huntStatus) { s.Phase, s.Done, s.Current = "search", i, q.Q })
		got := 0
		for page := 1; page <= 2; page++ {
			if i > 0 || page > 1 {
				if err := sleepCtx(ctx, pause); err != nil {
					return err
				}
			}
			items, err := h.searchRepos(ctx, q, page)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				h.count(func(s *huntStatus) { s.Errors++ })
				h.logf("busca \"%s\": %v", q.Q, err)
				if errors.Is(err, errHuntRateLimited) {
					searchErr = errors.New("o GitHub limitou as buscas; os repositórios já encontrados foram preservados")
					break searches
				}
				break
			}
			for _, it := range items {
				key := strings.ToLower(it.FullName)
				if _, ok := hits[key]; !ok && it.FullName != "" {
					hits[key] = &huntHit{repo: it, query: q}
					order = append(order, key)
				}
			}
			got += len(items)
			if len(items) < 50 {
				break
			}
		}
		h.logf("busca \"%s\": %d repositórios", q.Q, got)
	}
	h.count(func(s *huntStatus) { s.ReposSeen = len(order); s.Done = len(plan) })

	// What we already have: catalog ports, community submissions and earlier candidates.
	known := map[string]bool{}
	catRepos := map[string][]string{}
	if cat, err := reviewCatalog(); err == nil && cat != nil {
		catRepos = cat.PortsByRepo()
		for repo := range catRepos {
			known[repo] = true
		}
	}
	var subRepos []string
	h.db.Model(&models.PortSubmission{}).Where("github_repo <> ''").Pluck("github_repo", &subRepos)
	for _, r := range subRepos {
		known[strings.ToLower(r)] = true
	}
	var cands []models.PortCandidate
	h.db.Find(&cands)
	existing := map[string]*models.PortCandidate{}
	for i := range cands {
		existing[cands[i].RepoKey] = &cands[i]
	}

	var todo []*huntHit
	for _, key := range order {
		hit := hits[key]
		r, q := hit.repo, hit.query
		text := huntText(r)
		switch {
		case known[key]:
			ids := catRepos[key]
			h.count(func(s *huntStatus) {
				s.InCatalog++
				// a game hunt that lands on our own catalog answers the question (game_requests.go)
				if q.Game != "" && huntMentionsGame(q.Game, r) && len(s.CatalogHits) < 20 {
					s.CatalogHits = append(s.CatalogHits, ids...)
				}
			})
			continue
		case r.Archived && r.Stars < 30, r.Fork && r.Stars < 5, r.Stars < req.MinStars:
			h.count(func(s *huntStatus) { s.NotPort++ })
			continue
		case !q.Raw && huntToolRE.MatchString(text):
			h.count(func(s *huntStatus) { s.NotPort++ })
			continue
		case !q.Raw && q.Game == "" && (!huntGameRE.MatchString(text) || huntAppRE.MatchString(text)):
			h.count(func(s *huntStatus) { s.NotPort++ })
			continue
		case q.Game != "" && !huntMentionsGame(q.Game, r):
			h.count(func(s *huntStatus) { s.NotPort++ })
			continue
		}
		if c := existing[key]; c != nil && (c.Status != models.PortCandidateNew || time.Since(c.CheckedAt) < huntRecheckAfter) {
			h.count(func(s *huntStatus) { s.Known++ })
			continue
		}
		todo = append(todo, hit)
	}
	// Most starred first: when the per-run cap cuts the list, the best ones were checked.
	sort.SliceStable(todo, func(i, j int) bool { return todo[i].repo.Stars > todo[j].repo.Stars })
	if len(todo) > huntMaxRepos {
		h.logf("%d repositórios para conferir: ficam os %d com mais estrelas (rode de novo para o resto)", len(todo), huntMaxRepos)
		todo = todo[:huntMaxRepos]
	}
	h.count(func(s *huntStatus) { s.Phase, s.Done, s.Total = "releases", 0, len(todo) })

	for i, hit := range todo {
		if i > 0 {
			if err := sleepCtx(ctx, huntReleasePause); err != nil {
				return err
			}
		}
		r, q := hit.repo, hit.query
		h.count(func(s *huntStatus) { s.Done, s.Current = i, r.FullName })
		rel, err := h.latestRelease(ctx, r.FullName)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			h.count(func(s *huntStatus) { s.Errors++ })
			h.logf("%s: %v", r.FullName, err)
			if errors.Is(err, errHuntRateLimited) {
				return errors.New("o GitHub limitou os pedidos; os candidatos já achados ficaram salvos")
			}
			continue
		}
		assets := huntPlatformAssets(rel, h.huntPeeker(ctx, r.FullName, 3))
		_, mobile := assets["android"]
		if _, ios := assets["ios"]; ios {
			mobile = true
		}
		text := huntText(r)
		switch {
		case len(assets) == 0 && !req.AnyRelease:
			h.count(func(s *huntStatus) { s.NoRelease++ })
			continue
		case q.Platform != "" && !req.AnyRelease && assets[q.Platform].Name == "":
			h.count(func(s *huntStatus) { s.NoRelease++ })
			continue
		case !q.Raw && !huntPortWordsRE.MatchString(text) && !(mobile && q.Game != ""):
			h.count(func(s *huntStatus) { s.NotPort++ })
			continue
		}
		c := existing[strings.ToLower(r.FullName)]
		isNew := c == nil
		if isNew {
			c = &models.PortCandidate{RepoKey: strings.ToLower(r.FullName), Status: models.PortCandidateNew, Query: truncateRunes(q.Q, 200)}
			c.Game = q.Game
			if c.Game == "" {
				c.Game = huntGuessGame(r.FullName, r.Description)
			}
			c.Console = q.Console
			if c.Console == "" {
				c.Console = huntGuessConsole(text)
			}
			c.PortType = huntGuessType(text)
		}
		c.Repo, c.Description, c.Stars = r.FullName, truncateRunes(r.Description, 500), r.Stars
		c.Game = truncateRunes(c.Game, 160)
		if t, err := time.Parse(time.RFC3339, r.PushedAt); err == nil {
			c.PushedAt = &t
		}
		platforms := make([]string, 0, len(assets))
		for _, p := range []string{"android", "ios", "windows", "linux", "macos"} {
			if _, ok := assets[p]; ok {
				platforms = append(platforms, p)
			}
		}
		c.Platforms = strings.Join(platforms, ",")
		b, _ := json.Marshal(assets)
		c.Assets = string(b)
		c.ReleaseTag, c.ReleaseAt = "", nil
		if rel != nil {
			c.ReleaseTag, c.ReleaseAt = truncateRunes(rel.Tag, 120), rel.At
		}
		c.CheckedAt = time.Now()
		if err := h.db.Save(c).Error; err != nil {
			h.count(func(s *huntStatus) { s.Errors++ })
			h.logf("%s: erro ao salvar: %v", r.FullName, err)
			continue
		}
		if isNew {
			h.count(func(s *huntStatus) { s.Found++ })
			h.logf("novo: %s ★%d [%s] %s", r.FullName, r.Stars, c.Platforms, c.Game)
		} else {
			h.count(func(s *huntStatus) { s.Known++ })
		}
	}
	h.count(func(s *huntStatus) { s.Done = len(todo) })
	return searchErr
}

// huntWakeCh wakes the scheduler when the superadmin changes the settings.
var huntWakeCh = make(chan struct{}, 1)

func huntWake() {
	select {
	case huntWakeCh <- struct{}{}:
	default:
	}
}

// StartPortHunter schedules the preset hunts: first ~5 minutes after start, then every
// "intervalo" the superadmin set in /admin (HunterSettings; PORT_HUNT/PORT_HUNT_INTERVAL are
// only the defaults). Turned off there, only the manual runs happen.
func StartPortHunter(ctx context.Context) {
	var ids []string
	for _, p := range huntPresets {
		ids = append(ids, p.ID)
	}
	go func() {
		next := time.Now().Add(huntFirstRun)
		for {
			s := loadHunterSettings()
			wait := time.Until(next)
			if !s.Enabled {
				wait = 10 * time.Minute // checks again; a change in /admin wakes it right away
			}
			select {
			case <-ctx.Done():
				return
			case <-huntWakeCh:
				// settings changed: recompute the next run from the last one
				if last := portHunter.status().FinishedAt; last != nil {
					next = last.Add(time.Duration(loadHunterSettings().IntervalHours) * time.Hour)
				}
				continue
			case <-time.After(max(wait, 0)):
			}
			s = loadHunterSettings()
			if !s.Enabled {
				continue
			}
			next = time.Now().Add(time.Duration(s.IntervalHours) * time.Hour)
			if err := portHunter.start(HuntRequest{Presets: ids, RecentDays: 45}, "schedule"); err != nil {
				log.Printf("[hunt] busca automática não começou: %v", err)
			}
		}
	}()
}

// ---- HTTP -----------------------------------------------------------------------------------

type huntCandidateView struct {
	models.PortCandidate
	Assets map[string]huntAsset `json:"assets"`
	URL    string               `json:"url"`
}

func huntView(c models.PortCandidate) huntCandidateView {
	v := huntCandidateView{PortCandidate: c, Assets: map[string]huntAsset{}, URL: "https://github.com/" + c.Repo}
	json.Unmarshal([]byte(c.Assets), &v.Assets)
	return v
}

// MountPortHunter registers the superadmin routes on /api/admin.
func MountPortHunter(admin fiber.Router) {
	admin.Get("/hunt/status", AdminHuntStatus)
	admin.Post("/hunt/run", AdminHuntRun)
	admin.Post("/hunt/stop", AdminHuntStop)
	admin.Get("/hunt/candidates", AdminHuntCandidates)
	admin.Post("/hunt/candidates/dismiss", AdminHuntDismissMany)
	admin.Post("/hunt/candidates/:id/send", AdminHuntSend)
	admin.Post("/hunt/candidates/:id/dismiss", AdminHuntDismiss)
	admin.Post("/hunt/candidates/:id/restore", AdminHuntRestore)
}

// AdminHuntStatus: GET /api/admin/hunt/status
func AdminHuntStatus(c *fiber.Ctx) error {
	counts := map[string]int64{}
	var rows []struct {
		Status string
		N      int64
	}
	database.DB.Model(&models.PortCandidate{}).Select("status, COUNT(*) AS n").Group("status").Scan(&rows)
	for _, r := range rows {
		counts[r.Status] = r.N
	}
	consoles := make([]string, 0, len(portSubConsoles))
	for k := range portSubConsoles {
		consoles = append(consoles, k)
	}
	sort.Strings(consoles)
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{
		"status":   portHunter.status(),
		"presets":  huntPresets,
		"consoles": consoles,
		"counts":   counts,
		"token":    strings.TrimSpace(os.Getenv("GITHUB_TOKEN")) != "",
		"schedule": loadHunterSettings().Enabled,
	})
}

// AdminHuntRun: POST /api/admin/hunt/run
func AdminHuntRun(c *fiber.Ctx) error {
	var req HuntRequest
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
		}
	}
	switch err := portHunter.start(req, "admin"); {
	case errors.Is(err, errHuntBusy):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error()})
	case err != nil:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"started": true, "status": portHunter.status()})
}

// AdminHuntStop: POST /api/admin/hunt/stop
func AdminHuntStop(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"stopped": portHunter.stop()})
}

// AdminHuntCandidates: GET /api/admin/hunt/candidates
func AdminHuntCandidates(c *fiber.Ctx) error {
	q := database.DB.Model(&models.PortCandidate{})
	if st := c.Query("status", models.PortCandidateNew); st != "all" {
		q = q.Where("status = ?", st)
	}
	if p := strings.ToLower(c.Query("platform")); p != "" && reviewPlatforms[p] {
		q = q.Where("platforms LIKE ?", "%"+p+"%")
	}
	if con := c.Query("console"); con != "" {
		q = q.Where("console = ?", con)
	}
	if s := strings.ToLower(strings.TrimSpace(c.Query("q"))); s != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(s) + "%"
		q = q.Where("repo_key LIKE ? OR LOWER(game) LIKE ? OR LOWER(description) LIKE ?", like, like, like)
	}
	var total int64
	q.Count(&total)
	size := c.QueryInt("size", 50)
	if size < 1 || size > 200 {
		size = 50
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	order := "stars DESC, id DESC"
	if c.Query("sort") == "recent" {
		order = "created_at DESC, id DESC"
	}
	var rows []models.PortCandidate
	if err := q.Order(order).Limit(size).Offset((page - 1) * size).Find(&rows).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao listar candidatos"})
	}
	items := make([]huntCandidateView, len(rows))
	for i, r := range rows {
		items[i] = huntView(r)
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "size": size})
}

func huntLoad(c *fiber.Ctx) (*models.PortCandidate, error) {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return nil, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	var cand models.PortCandidate
	if err := database.DB.First(&cand, id).Error; err != nil {
		return nil, c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Candidato não encontrado"})
	}
	return &cand, nil
}

// huntPayload turns a candidate into the PortItem the community ports use.
func huntPayload(cand *models.PortCandidate, name string) PortSubmissionPayload {
	owner := cand.Repo[:strings.Index(cand.Repo, "/")]
	var assets map[string]huntAsset
	json.Unmarshal([]byte(cand.Assets), &assets)
	p := PortSubmissionPayload{
		ID:          slugifyPortID(cand.Game + "-" + owner),
		Name:        name,
		ProjectName: cand.Game,
		Console:     cand.Console,
		PortType:    cand.PortType,
		Description: cand.Description,
		Author:      owner,
		GithubRepo:  cand.Repo,
		WebsiteURL:  "https://github.com/" + cand.Repo,
		Unofficial:  true,
		RomRequirements: portSubROM{FileType: "file",
			Instructions: "Este port não inclui o jogo: use a sua própria cópia, seguindo as instruções do projeto no GitHub."},
		DownloadURLs:    map[string]string{},
		ExecutableNames: map[string]string{},
	}
	if p.Name == "" {
		p.Name = cand.Game + " (" + owner + ")"
	}
	rel := &portSubRelease{Provider: "github", Repo: cand.Repo, Assets: map[string]string{}}
	for _, os := range []string{"windows", "linux", "macos", "android", "ios"} {
		if a, ok := assets[os]; ok && a.Name != "" {
			p.SupportedOS = append(p.SupportedOS, os)
			rel.Assets[os] = a.Pattern
			p.DownloadURLs[os] = a.URL
		}
	}
	if len(rel.Assets) > 0 {
		p.Release = rel
	} else {
		// no binary yet: the card opens the project's releases page
		p.DownloadPage = "https://github.com/" + cand.Repo + "/releases"
		p.SupportedOS = []string{"windows"}
	}
	return p
}

// huntSendOpts are the superadmin's edits when a candidate is sent (all optional).
type huntSendOpts struct {
	Game     string `json:"game"`
	Name     string `json:"name"`
	Console  string `json:"console"`
	PortType string `json:"portType"`
	Approve  bool   `json:"approve"`
}

// huntSendError is why a candidate could not be sent; badField holds a payload validation error.
type huntSendError struct {
	status   int
	msg      string
	field    string
	badField error
}

// huntSendCandidate turns a candidate into a community port submission: pending or, with Approve,
// already public (and announced in "Novidades"). Used by the admin button and the automatic publishing.
func huntSendCandidate(cand *models.PortCandidate, o huntSendOpts, admin *models.User) (*models.PortSubmission, *huntSendError) {
	if g := huntFields(o.Game); g != "" {
		cand.Game = g
	}
	if o.Console != "" {
		cand.Console = o.Console
	}
	if o.PortType != "" {
		cand.PortType = o.PortType
	}
	p := huntPayload(cand, huntFields(o.Name))
	if err := p.normalize(); err != nil {
		return nil, &huntSendError{badField: err}
	}
	if repoName, _ := catalogConflict(&p); repoName != "" {
		return nil, &huntSendError{status: fiber.StatusConflict, msg: "Este repositório já está no catálogo oficial (" + repoName + ")."}
	}
	var sub models.PortSubmission
	found := portSubDupQuery(database.DB, &p).Order("id DESC").First(&sub).Error == nil
	if found && sub.Status == models.PortSubmissionApproved && !o.Approve {
		return nil, &huntSendError{status: fiber.StatusConflict, msg: "Este repositório já é um port da comunidade aprovado."}
	}
	if !found {
		sub = models.PortSubmission{UserID: admin.ID, UserEmail: admin.Email, UserName: "Robô caçador de ports", Status: models.PortSubmissionPending}
	}
	if o.Approve {
		if _, idTaken := catalogConflict(&p); idTaken {
			return nil, &huntSendError{status: fiber.StatusConflict, field: "id",
				msg: "O id \"" + p.ID + "\" já existe no catálogo oficial. Mude o nome do jogo ou envie como pendente e edite o id."}
		}
		var clash int64
		database.DB.Model(&models.PortSubmission{}).Where("status = ? AND port_id = ? AND id <> ?", models.PortSubmissionApproved, p.ID, sub.ID).Count(&clash)
		if clash > 0 {
			return nil, &huntSendError{status: fiber.StatusConflict, field: "id", msg: "Já existe um port da comunidade aprovado com o id \"" + p.ID + "\"."}
		}
		sub.Status = models.PortSubmissionApproved
		sub.RejectReason = ""
		now := time.Now()
		id := admin.ID
		sub.ReviewedAt, sub.ReviewedBy, sub.ReviewedByEmail = &now, &id, admin.Email
	} else if sub.Status == models.PortSubmissionRejected {
		sub.Status = models.PortSubmissionPending
	}
	p.CoverURL, p.GameplayURL = fetchGameArt(context.Background(), p.ProjectName, p.Name)
	p.CoverURL, p.GameplayURL = repoArt(context.Background(), p.GithubRepo, p.CoverURL, p.GameplayURL)
	if err := portSubApply(&sub, &p); err != nil {
		return nil, &huntSendError{status: fiber.StatusInternalServerError, msg: "Erro ao montar o port"}
	}
	if err := database.DB.Save(&sub).Error; err != nil {
		return nil, &huntSendError{status: fiber.StatusInternalServerError, msg: "Erro ao salvar o port"}
	}
	cand.Status, cand.SubmissionID = models.PortCandidateSent, &sub.ID
	database.DB.Save(cand)
	if o.Approve {
		invalidateCommunityPorts()
		recordNews(newsFromPayload(&p, models.NewsSourceHunter, &sub.ID, cand))
	}
	return &sub, nil
}

// AdminHuntSend: POST /api/admin/hunt/candidates/:id/send
// Body (all optional): {game, name, console, portType, approve}. Creates a community port
// submission from the candidate: pending (edit it in "Ports enviados") or, with approve, already public.
func AdminHuntSend(c *fiber.Ctx) error {
	cand, err := huntLoad(c)
	if cand == nil {
		return err
	}
	var body huntSendOpts
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
		}
	}
	admin, err := reviewUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Sessão inválida"})
	}
	sub, serr := huntSendCandidate(cand, body, admin)
	if serr != nil {
		if serr.badField != nil {
			return portSubBadField(c, serr.badField)
		}
		m := fiber.Map{"message": serr.msg}
		if serr.field != "" {
			m["field"] = serr.field
		}
		return c.Status(serr.status).JSON(m)
	}
	return c.JSON(fiber.Map{"candidate": huntView(*cand), "submission": portSubViewOf(sub, true)})
}

func huntSetStatus(c *fiber.Ctx, status string) error {
	cand, err := huntLoad(c)
	if cand == nil {
		return err
	}
	if cand.Status == models.PortCandidateSent {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": "Este candidato já virou um port enviado: cuide dele em \"Ports enviados\"."})
	}
	cand.Status = status
	if err := database.DB.Save(cand).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar"})
	}
	return c.JSON(huntView(*cand))
}

// AdminHuntDismiss: POST /api/admin/hunt/candidates/:id/dismiss (the bot will not bring it back).
func AdminHuntDismiss(c *fiber.Ctx) error { return huntSetStatus(c, models.PortCandidateDismissed) }

// AdminHuntRestore: POST /api/admin/hunt/candidates/:id/restore
func AdminHuntRestore(c *fiber.Ctx) error { return huntSetStatus(c, models.PortCandidateNew) }

// AdminHuntDismissMany: POST /api/admin/hunt/candidates/dismiss {"ids":[1,2,3]}
func AdminHuntDismissMany(c *fiber.Ctx) error {
	var body struct {
		IDs []uint `json:"ids"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.IDs) == 0 || len(body.IDs) > 500 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Informe de 1 a 500 ids"})
	}
	res := database.DB.Model(&models.PortCandidate{}).Where("id IN ? AND status = ?", body.IDs, models.PortCandidateNew).
		Update("status", models.PortCandidateDismissed)
	if res.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar"})
	}
	return c.JSON(fiber.Map{"dismissed": res.RowsAffected})
}
