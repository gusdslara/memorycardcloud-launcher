package catalog

// Cover fallbacks: how every port ends up with a real cover.
//
// The catalog's own art and the exact Wikipedia/Steam lookups (images.go) come first. When they fail, these
// sources are tried, best first:
//
//  1. sibling    another port of the same game that already has box art
//  2. wikipedia  full-text search, only an article with exactly this title and about a game
//  3. steam      store search without a key, only a game with exactly this name (see steamCorroborated)
//  4. the project itself: social preview, gameplay, site and README images, and finally the repository
//     card and the owner's avatar, which always exist
//
// Another game's box art is worse than the project's own picture, so 2 and 3 reject anything doubtful and
// 4 never replaces real box art.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// projectInterval is how often a port shown with a picture of the project is searched again for box art.
const projectInterval = 7 * 24 * time.Hour

// coverRules is the version of the cover rules below. Raising it makes every port without a usable cover
// due right away (no matter its backoff) and re-measures the stored ones.
const coverRules = 1

// Sources that show the project, not the game's box art.
const (
	SourceRepo     = "repo"     // social preview or README image
	SourceGameplay = "gameplay" // the port's own screenshot
	SourceWebsite  = "website"  // og:image of the project's site
	SourceGitHub   = "github"   // repository card or owner avatar
	SourceSibling  = "sibling"  // box art of another port of the same game
)

func isProjectSource(src string) bool {
	switch src {
	case SourceRepo, SourceGameplay, SourceWebsite, SourceGitHub:
		return true
	}
	return false
}

// projectCover = the stored cover is a stand-in taken from the project itself, not a claim of box art
// (unless the admin approved it).
func (st *ImageState) projectCover() bool {
	return st.Kind == "cover" && isProjectSource(st.Source) && !st.approved()
}

func (it *Item) isCommunity() bool { return strings.HasPrefix(it.ID, communityPrefix) }

// ---------------------------------------------------------------------------
// Measuring stored images
// ---------------------------------------------------------------------------

const (
	fitCover   = "cover"
	fitContain = "contain"

	minCoverSide  = 72 // also the least for GitHub avatars, the last resort
	minCoverLong  = 150
	maxCoverRatio = 6.0
	maxPortrait   = 0.9 // same limit as scripts/catalog/build-art.mjs (isPortraitBox)
)

// measureImage reads the size of a stored image and says why it is useless as a cover ("" = usable).
// Formats Go cannot decode (WebP, AVIF, SVG) are accepted as they are.
func measureImage(path, ctype string) (w, h int, junk string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, "arquivo ilegível"
	}
	if strings.Contains(ctype, "svg") {
		return 0, 0, ""
	}
	if strings.Contains(ctype, "icon") {
		return 0, 0, "é um ícone .ico"
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		if w, h = webpSize(b); w == 0 {
			switch strings.ToLower(strings.TrimSpace(strings.SplitN(ctype, ";", 2)[0])) {
			case "image/png", "image/jpeg", "image/gif":
				return 0, 0, "imagem corrompida"
			}
			return 0, 0, ""
		}
	} else {
		w, h = cfg.Width, cfg.Height
	}
	long, short := max(w, h), min(w, h)
	switch {
	case short < minCoverSide || long < minCoverLong:
		return w, h, fmt.Sprintf("pequena demais (%dx%d)", w, h)
	case float64(long)/float64(short) > maxCoverRatio:
		return w, h, fmt.Sprintf("comprida demais (%dx%d)", w, h)
	}
	// A flat image compresses to almost nothing: only then is it worth decoding the pixels.
	if err == nil && w*h <= 40_000_000 && len(b) < w*h/20 {
		if img, _, derr := image.Decode(bytes.NewReader(b)); derr == nil && isBlank(img) {
			return w, h, "imagem em branco"
		}
	}
	return w, h, ""
}

// isBlank tells whether (nearly) every pixel has the same color and transparency.
func isBlank(img image.Image) bool {
	const grid = 96
	b := img.Bounds()
	var lo, hi [4]uint32
	lo = [4]uint32{0xffff, 0xffff, 0xffff, 0xffff}
	for y := 0; y < grid; y++ {
		for x := 0; x < grid; x++ {
			r, g, bl, a := img.At(b.Min.X+x*b.Dx()/grid, b.Min.Y+y*b.Dy()/grid).RGBA()
			for i, v := range [4]uint32{r, g, bl, a} {
				lo[i], hi[i] = min(lo[i], v), max(hi[i], v)
			}
		}
	}
	for i := range lo {
		if hi[i]-lo[i] > 0x0a00 { // ~4%
			return false
		}
	}
	return true
}

// measureCover fills what the client and the next check need to know about a cover just stored.
func (s *Service) measureCover(it *Item, st *ImageState) {
	st.Width, st.Height, _ = measureImage(s.blobs.path(st.SHA256), st.ContentType)
	st.Fit, st.Rules = coverFit(it, st), coverRules
}

// coverFit tells the client how to show a cover: "cover" = upright box art that may fill the card,
// "contain" = landscape, square, logo or project image that must be shown whole.
func coverFit(it *Item, st *ImageState) string {
	if isProjectSource(st.Source) || strings.Contains(st.ContentType, "svg") {
		return fitContain
	}
	if it.Art != nil {
		for _, c := range it.Art.CoverRefs() {
			if c.Fit == fitContain && (c.URL == st.SourceURL || libretroMirror(c.URL) == st.SourceURL) {
				return fitContain
			}
		}
	}
	if st.Width > 0 && float64(st.Width) > maxPortrait*float64(st.Height) {
		return fitContain
	}
	return fitCover
}

// ---------------------------------------------------------------------------
// Titles
// ---------------------------------------------------------------------------

var (
	camelRE     = regexp.MustCompile(`([a-z])([A-Z0-9])|([0-9])([A-Z][a-z])`)
	titleWordRE = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	versionRE   = regexp.MustCompile(`(?i)\s+v?\d+(\.\d+)+[a-z]?$`)
	// words the port projects add to the game's name
	portNoiseRE = regexp.MustCompile(`(?i)[\s:,–—-]+(re-?comp(il\w*)?|de-?comp(il\w*)?|disassembly|disasm|native|port(able)?|android|ios|linux|windows|pc|web|hd|source( code)?|project|community|java edition|(xbox( 360)?|wii|switch|ps[1-5]|community|open source) edition|classic|beta|alpha|demo|of the|for|on( n64)?|to)$`)
	// "Xbox 360 version of Deadpool", "Decompiled Ultimate Mortal Kombat 3"
	leadNoiseRE = regexp.MustCompile(`(?i)^(((the )?(nintendo switch|switch|xbox 360|xbox|wii u|wii|ps[1-5]|pc|n64) (version of )?)|decompiled |recompiled |native )`)
	editionRE   = regexp.MustCompile(`(?i)[\s:–—-]+[\p{L}'’]+ edition$`)
	ownerPrefix = regexp.MustCompile(`(?i)^(disney|marvel|tom clancy)['’]?s\s+`)
	romanWords  = map[string]string{"ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8", "ix": "9"}
)

// titleKey compares game names whatever their punctuation, spacing and numerals:
// "Head Hunter" = "Headhunter", "Fallout II" = "Fallout 2".
func titleKey(t string) string {
	t = strings.ToLower(strings.NewReplacer("™", "", "®", "", "©", "", "&", " and ", "'", "", "’", "").Replace(t))
	words := strings.Fields(titleWordRE.ReplaceAllString(foldAccents(t), " "))
	if len(words) > 1 && words[0] == "the" {
		words = words[1:]
	}
	for i := 1; i < len(words); i++ {
		if d, ok := romanWords[words[i]]; ok {
			words[i] = d
		}
	}
	return strings.Join(words, "")
}

func foldAccents(t string) string {
	return strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "í", "i",
		"ï", "i", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ō", "o", "ú", "u", "ü", "u", "ū", "u", "ç", "c", "ñ", "n").Replace(t)
}

func titleWords(t string) int { return len(strings.Fields(titleWordRE.ReplaceAllString(t, " "))) }

// stripPortNoise removes what the project added to the game's name:
// "Terraria 1.4.5.8" → "Terraria", "Fallout 2 Community Edition" → "Fallout 2", "BioShock 2 Recomp" → "BioShock 2".
func stripPortNoise(t string) string {
	for i := 0; i < 6; i++ {
		next := strings.TrimSpace(portNoiseRE.ReplaceAllString(versionRE.ReplaceAllString(t, ""), ""))
		if next == t || len(titleKey(next)) < 3 {
			break
		}
		t = next
	}
	return t
}

// coverTitles are the names worth searching for the item's game, best first (at most 5).
func (it *Item) coverTitles() []string {
	var out []string
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.Trim(spaceRE.ReplaceAllString(t, " "), " -–—:,")
		if k := titleKey(t); len(k) >= 3 && len(out) < 5 && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	if it.WikiTitle != "" {
		add(cleanArtTitle(it.WikiTitle))
	}
	raw := it.ProjectName
	base := cleanArtTitle(raw)
	add(base)
	add(stripPortNoise(base))
	add(ownerPrefix.ReplaceAllString(stripPortNoise(base), ""))
	add(leadNoiseRE.ReplaceAllString(stripPortNoise(base), ""))
	add(editionRE.ReplaceAllString(stripPortNoise(base), "")) // "Elden Ring Tarnished Edition"
	if parts := splitRE.Split(raw, 3); len(parts) > 1 && !strings.Contains(raw, "(") {
		add(stripPortNoise(cleanArtTitle(parts[1])))
	}
	for _, m := range innerParenRE.FindAllStringSubmatch(raw, 2) { // "BombSquad (Ballistica)"
		if !yearRE.MatchString("(" + m[1] + ")") {
			add(stripPortNoise(m[1]))
		}
	}
	// The project's name often carries the game's: "BioShock 2 Recomp", "Rocky Recompiled". One-word code names
	// ("Lily", "Client") would match unrelated games, so they need the noise word to count.
	name := cleanArtTitle(it.Name)
	if !strings.Contains(name, " ") {
		name = strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(camelRE.ReplaceAllString(name, "$1$3 $2$4"))
	}
	if s := stripPortNoise(name); titleWords(s) >= 2 {
		add(s)
	}
	return out
}

var innerParenRE = regexp.MustCompile(`\(([^()]{3,60})\)`)

// lastYear is when games stopped coming out for a console: a later game with the same title is another game
// (the 2019 "Call of Duty: Modern Warfare" is not an Xbox 360 game).
var lastYear = map[string]int{
	"NES": 1996, "Super Nintendo": 2000, "Nintendo 64": 2003, "GameCube / Wii": 2016, "Game Boy / GBA": 2010, "Nintendo DS / 3DS": 2021,
	"Sega Genesis / CD": 2000, "Wii U": 2020, "Dreamcast / Saturn": 2008, "PlayStation 1": 2006, "PlayStation 2": 2014,
	"PlayStation Portable": 2015, "PlayStation 3": 2018, "Xbox": 2009, "Xbox 360": 2018,
}

var anyYearRE = regexp.MustCompile(`\b(19[6-9]\d|20[0-4]\d)\b`)

func firstYear(t string) int {
	y, _ := strconv.Atoi(anyYearRE.FindString(t))
	return y
}

// knownYear is the release year the catalog itself gives for the game (0 = unknown).
func (it *Item) knownYear() int {
	if m := yearRE.FindStringSubmatch(it.ProjectName); m != nil {
		return firstYear(m[1])
	}
	if it.Game != nil {
		return firstYear(it.Game.Released)
	}
	return 0
}

// firstConsoleYear bounds one-word titles from below: the 1995 "Fahrenheit" is not a PlayStation 2 game.
var firstConsoleYear = map[string]int{
	"PlayStation 1": 1994, "PlayStation 2": 2000, "PlayStation 3": 2006, "PlayStation Portable": 2004, "Dreamcast / Saturn": 1994,
	"Nintendo 64": 1996, "GameCube / Wii": 2001, "Nintendo DS / 3DS": 2004, "Xbox": 2001, "Xbox 360": 2005,
}

// articleFits tells whether the article of a game (its title and short description) can be about the game this item
// calls `title`. A one-word name is often just the project's own name ("Switch", "Bonfire", "Symphony"), and Wikipedia
// redirects it to anything: the article must have that very name and the project must use it as the game's.
func (it *Item) articleFits(title, article, desc string) bool {
	title = cleanArtTitle(title) // "Switch (video game)" is a one-word title too
	if titleWords(title) != 1 {
		return true
	}
	article = cleanArtTitle(article)
	if titleKey(article) != titleKey(title) {
		return false
	}
	if titleWords(article) != 1 && firstConsoleYear[it.Console] == 0 {
		return false // "BombSquad" (2011) is not the Intellivision's "Bomb Squad"
	}
	if y, first := firstYear(desc), firstConsoleYear[it.Console]; y > 0 && first > 0 && y < first-3 {
		return false
	}
	return it.namedAlone(title)
}

// namedAlone tells whether the description uses the word as a full name, not as part of a longer one
// ("Castlevania: Symphony of the Night", "Nintendo Switch games").
func (it *Item) namedAlone(word string) bool {
	if it.Description == "" {
		return true
	}
	re := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(word) + `($|[^\p{L}\p{N}])`)
	for _, m := range re.FindAllStringSubmatchIndex(it.Description, -1) {
		before, after := it.Description[:m[3]], it.Description[m[4]:]
		if !partOfNameBefore.MatchString(before) && !partOfNameAfter.MatchString(after) {
			return true
		}
	}
	return false
}

var (
	partOfNameBefore = regexp.MustCompile(`(\p{Lu}[\p{L}\p{N}'’]+(: | ))$`)
	partOfNameAfter  = regexp.MustCompile(`^((:|) (of|the|and|\p{Lu}[\p{L}]+)\b| \d)`)
)

// yearFits tells whether a game released in year (0 = unknown) can be this item's: the year the catalog gives,
// give or take one, and not after its console died.
func (it *Item) yearFits(year int) bool {
	known, last := it.knownYear(), lastYear[it.Console]
	return year == 0 || (known == 0 || year >= known-1 && year <= known+1) && (last == 0 || year <= last)
}

// ---------------------------------------------------------------------------
// Candidates
// ---------------------------------------------------------------------------

// fallbackCovers lists the sources described at the top of this file, all lazy.
func (s *Service) fallbackCovers(ctx context.Context, it *Item) []imageCandidate {
	titles := it.coverTitles()
	names := strings.Join(titles, " | ")
	page := sync.OnceValues(func() (*repoPage, *lookupErr) { return s.fetchRepoPage(ctx, it.gitHubRepo()) })
	out := []imageCandidate{
		{Source: SourceSibling, Detail: "outro port do mesmo jogo", expand: func() ([]imageCandidate, *lookupErr) { return s.siblingCovers(it) }},
	}
	if s.cfg.WikipediaActionAPI != "" && len(titles) > 0 {
		out = append(out, imageCandidate{Source: "wikipedia", Detail: "busca: " + names, find: func() (string, *lookupErr) {
			return firstFound(titles, func(t string) (string, *lookupErr) { return s.wikipediaSearch(ctx, it, t) })
		}})
	}
	if s.cfg.SteamStoreAPI != "" && s.cfg.SteamItemsAPI != "" && len(titles) > 0 {
		out = append(out, imageCandidate{Source: "steam", Detail: "busca: " + names, find: func() (string, *lookupErr) {
			p, _ := page() // evidence only: a search still works without the page
			return firstFound(titles, func(t string) (string, *lookupErr) { return s.steamSearch(ctx, it, t, p) })
		}})
	}

	project := func(c imageCandidate) {
		c.Project, c.Public = true, c.Source != SourceGitHub // GitHub's own addresses are built here
		out = append(out, c)
	}
	repo := it.gitHubRepo()
	if repo != "" {
		project(imageCandidate{Source: SourceRepo, Detail: "imagem social do repositório " + repo, find: func() (string, *lookupErr) {
			p, e := page()
			if e != nil {
				return "", e
			}
			if p.Social == "" {
				return "", miss(ResultNoMatch, "o repositório não tem imagem social própria")
			}
			return p.Social, nil
		}})
	}
	if u := it.GameplayURL; u != "" && !thirdPartyRE.MatchString(u) {
		project(imageCandidate{Source: SourceGameplay, URL: u})
	}
	if repo != "" {
		project(imageCandidate{Source: SourceRepo, Detail: "imagens do README de " + repo, expand: func() ([]imageCandidate, *lookupErr) {
			p, e := page()
			if e != nil {
				return nil, e
			}
			if len(p.Images) == 0 {
				return nil, miss(ResultNoMatch, "o README não tem imagens")
			}
			var imgs []imageCandidate
			for _, u := range p.Images[:min(len(p.Images), 6)] {
				imgs = append(imgs, imageCandidate{Source: SourceRepo, URL: u, Project: true, Public: true})
			}
			return imgs, nil
		}})
	}
	if site := it.WebsiteURL; site != "" && !strings.Contains(site, "github.com/") {
		project(imageCandidate{Source: SourceWebsite, Detail: "og:image de " + site, find: func() (string, *lookupErr) { return s.websiteOGImage(ctx, site) }})
	}
	if repo != "" && s.cfg.GitHubCards != "" {
		// GitHub draws a card (name, description, stars) for any path, even a deleted repository: only use
		// it while the page answers.
		project(imageCandidate{Source: SourceGitHub, Detail: "cartão do repositório " + repo, find: func() (string, *lookupErr) {
			if _, e := page(); e != nil && e.Status == http.StatusNotFound {
				return "", miss(ResultNoMatch, "o repositório não existe mais")
			}
			return s.cfg.GitHubCards + "/1/" + repo, nil
		}})
	}
	if repo != "" {
		project(imageCandidate{Source: SourceGitHub, URL: fmt.Sprintf("%s/%s.png?size=460", s.cfg.GitHubWeb, strings.SplitN(repo, "/", 2)[0])})
	}
	return out
}

func firstFound(titles []string, f func(string) (string, *lookupErr)) (string, *lookupErr) {
	var why []string
	worst := miss(ResultNoMatch, "")
	for _, t := range titles {
		u, e := f(t)
		if u != "" {
			return u, nil
		}
		if e != nil {
			why = append(why, e.Detail)
			if transient(e.Result, e.Status) {
				worst.Result, worst.Status = e.Result, e.Status
				break // the server is refusing: asking for the other titles would not help
			}
		}
	}
	worst.Detail = strings.Join(why, "; ")
	return "", worst
}

// transient = the source may well answer later.
func transient(result string, status int) bool {
	return result == ResultRateLimited || result == ResultNetwork || result == ResultHTTP && status >= 500
}

var repoRE = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

func (it *Item) gitHubRepo() string {
	repo := it.GithubRepo
	if repo == "" && it.Release != nil && it.Release.Provider == "github" {
		repo = it.Release.Repo
	}
	if !repoRE.MatchString(repo) || strings.Contains(repo, "..") {
		return ""
	}
	return repo
}

// ---------------------------------------------------------------------------
// Sibling ports
// ---------------------------------------------------------------------------

type siblingIndex struct {
	mu  sync.Mutex
	cat *Catalog
	by  map[string][]*Item
}

func (x *siblingIndex) lookup(cat *Catalog, key string) []*Item {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.cat != cat {
		x.cat, x.by = cat, map[string][]*Item{}
		for _, it := range cat.Items {
			if it.Kind == "port" && it.ProjectName != "" {
				k := titleKey(cleanArtTitle(it.ProjectName))
				x.by[k] = append(x.by[k], it)
			}
		}
	}
	return x.by[key]
}

func (s *Service) siblingCovers(it *Item) ([]imageCandidate, *lookupErr) {
	var same, other []imageCandidate
	for _, t := range it.coverTitles() {
		for _, sib := range s.siblings.lookup(s.Catalog(), titleKey(t)) {
			if a, b := it.knownYear(), sib.knownYear(); sib.ID == it.ID || a > 0 && b > 0 && a != b {
				continue // "Tomb Raider (1996)" is not the 2013 one
			}
			s.mu.Lock()
			st := s.state.Images[imageKey(sib.ID, "cover")]
			ok := st != nil && st.SHA256 != "" && !st.projectCover() && !isProjectSource(st.Source)
			u := ""
			if ok {
				u = st.SourceURL
			}
			s.mu.Unlock()
			if !ok {
				continue
			}
			c := imageCandidate{Source: SourceSibling, URL: u}
			if sib.Console == it.Console {
				same = append(same, c)
			} else {
				other = append(other, c)
			}
		}
	}
	out := append(same, other...)
	if len(out) == 0 {
		return nil, miss(ResultNoMatch, "nenhum outro port deste jogo tem capa")
	}
	return out[:min(len(out), 3)], nil
}

// ---------------------------------------------------------------------------
// Wikipedia search
// ---------------------------------------------------------------------------

// wikipediaSearch finds the article of a game by full-text search. Only an article whose title is exactly
// `title` (whatever its "(1995 video game)" suffix) and that is about a game counts; two of them that the
// console or year cannot tell apart are refused.
//
// The ranking of the plain search changes from one request to the next and may leave the article out, so a miss is
// confirmed with a search on titles only.
func (s *Service) wikipediaSearch(ctx context.Context, it *Item, title string) (string, *lookupErr) {
	u, e := s.wikipediaQuery(ctx, it, title, title+" video game")
	if u == "" && e.Result == ResultNoMatch {
		u, e = s.wikipediaQuery(ctx, it, title, `intitle:"`+strings.ReplaceAll(title, `"`, "")+`"`)
	}
	return u, e
}

func (s *Service) wikipediaQuery(ctx context.Context, it *Item, title, query string) (string, *lookupErr) {
	q := url.Values{
		"action": {"query"}, "format": {"json"}, "formatversion": {"2"},
		"generator": {"search"}, "gsrsearch": {query}, "gsrlimit": {"20"},
		"prop": {"pageimages|pageprops|description"}, "ppprop": {"disambiguation"},
		"piprop": {"original|thumbnail"}, "pithumbsize": {"600"}, "pilicense": {"any"}, "pilimit": {"20"},
	}
	type page struct {
		Title       string            `json:"title"`
		Description string            `json:"description"`
		PageProps   map[string]string `json:"pageprops"`
		Original    struct {
			Source string
			Width  int
		} `json:"original"`
		Thumbnail struct{ Source string } `json:"thumbnail"`
	}
	var body struct {
		Query struct {
			Pages []page `json:"pages"`
		} `json:"query"`
	}
	if e := s.getJSON(ctx, s.cfg.WikipediaActionAPI+"?"+q.Encode(), nil, 1<<20, &body); e != nil {
		return "", e
	}
	want := titleKey(title)
	var hits []page
	for _, p := range body.Query.Pages {
		if _, disamb := p.PageProps["disambiguation"]; disamb || p.Description == "" || !aboutAGame(p.Description) {
			continue
		}
		if m := innerParenRE.FindStringSubmatch(p.Title); m != nil && !strings.Contains(strings.ToLower(m[1]), "game") {
			continue // "Bonfire (Dark Souls)"
		}
		if titleKey(cleanArtTitle(p.Title)) != want {
			continue
		}
		if !it.yearFits(firstYear(p.Description)) {
			continue
		}
		if !it.articleFits(title, p.Title, p.Description) {
			continue
		}
		hits = append(hits, p)
	}
	if len(hits) > 1 { // "Jurassic Park (NES video game)" × "Jurassic Park (SNES video game)"
		var own []page
		for _, p := range hits {
			if m := innerParenRE.FindStringSubmatch(p.Title); m != nil && mentionsConsole(m[1], it.Console) {
				own = append(own, p)
			}
		}
		hits = own
	}
	if len(hits) != 1 {
		return "", miss(ResultNoMatch, "nenhum artigo de jogo chamado \"%s\"", title)
	}
	p := hits[0]
	src := p.Original.Source
	if p.Thumbnail.Source != "" && (src == "" || p.Original.Width > 1600) {
		src = p.Thumbnail.Source
	}
	if src == "" {
		return "", miss(ResultNoMatch, "artigo \"%s\" sem imagem principal", p.Title)
	}
	return stripQuery(src), nil
}

func mentionsConsole(text, console string) bool {
	alias := map[string]string{"Super Nintendo": "SNES", "Sega Genesis / CD": "Genesis", "Game Boy / GBA": "Game Boy"}[console]
	text = strings.ToLower(text)
	for _, c := range append(strings.Split(console, " / "), alias) {
		if c != "" && regexp.MustCompile(`\b`+regexp.QuoteMeta(strings.ToLower(c))+`\b`).MatchString(text) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Steam search (no key needed)
// ---------------------------------------------------------------------------

var steamEditionRE = regexp.MustCompile(`(?i)[\s:–—-]+(remastered|definitive edition|enhanced edition|complete edition|complete|game of the year edition|goty( edition)?|gold( edition)?|classic|hd|deluxe edition|anniversary edition)$`)

type steamApp struct {
	AppID   int    `json:"appid"`
	Success int    `json:"success"`
	Type    int    `json:"type"` // 0 = game
	Name    string `json:"name"`
	Basic   struct {
		Developers []struct{ Name string } `json:"developers"`
		Publishers []struct{ Name string } `json:"publishers"`
	} `json:"basic_info"`
	Assets struct {
		Format  string `json:"asset_url_format"`
		Capsule string `json:"library_capsule"`
		Header  string `json:"header"`
	} `json:"assets"`
	Release struct {
		Steam    int64 `json:"steam_release_date"`
		Original int64 `json:"original_release_date"`
	} `json:"release"`
}

func (a *steamApp) year() int {
	t := a.Release.Original
	if t <= 0 {
		t = a.Release.Steam
	}
	if t <= 0 {
		return 0
	}
	return time.Unix(t, 0).UTC().Year()
}

// image returns the library capsule (upright), else the store header.
func (a *steamApp) image(assetsBase string) string {
	file := a.Assets.Capsule
	if file == "" {
		file = a.Assets.Header
	}
	if file == "" || !strings.Contains(a.Assets.Format, "${FILENAME}") {
		return ""
	}
	return stripSteamQuery(assetsBase + "/" + strings.Replace(a.Assets.Format, "${FILENAME}", file, 1))
}

func (s *Service) steamSearch(ctx context.Context, it *Item, title string, page *repoPage) (string, *lookupErr) {
	var search struct {
		Items []struct {
			Type string `json:"type"`
			Name string `json:"name"`
			ID   int    `json:"id"`
		} `json:"items"`
	}
	u := s.cfg.SteamStoreAPI + "/storesearch/?" + url.Values{"term": {title}, "l": {"english"}, "cc": {"US"}}.Encode()
	if e := s.getJSON(ctx, u, nil, 1<<20, &search); e != nil {
		return "", e
	}
	want := titleKey(title)
	type ref struct {
		AppID int `json:"appid"`
	}
	var ids []ref
	for _, exact := range []bool{true, false} { // the game itself before its remaster
		for _, x := range search.Items {
			name := x.Name
			if !exact {
				name = steamEditionRE.ReplaceAllString(cleanArtTitle(name), "")
			}
			if x.Type == "app" && titleKey(name) == want && (exact || titleKey(x.Name) != want) && len(ids) < 4 {
				ids = append(ids, ref{x.ID})
			}
		}
	}
	if len(ids) == 0 {
		return "", miss(ResultNoMatch, "nenhum jogo chamado \"%s\" na Steam", title)
	}
	input, _ := json.Marshal(map[string]any{
		"ids": ids, "context": map[string]string{"language": "english", "country_code": "US"},
		"data_request": map[string]bool{"include_assets": true, "include_basic_info": true, "include_release": true},
	})
	var body struct {
		Response struct {
			Items []steamApp `json:"store_items"`
		} `json:"response"`
	}
	if e := s.getJSON(ctx, s.cfg.SteamItemsAPI+"?"+url.Values{"input_json": {string(input)}}.Encode(), nil, 2<<20, &body); e != nil {
		return "", e
	}
	why := "não é um jogo"
	for _, id := range ids {
		for i := range body.Response.Items {
			app := &body.Response.Items[i]
			if app.AppID != id.AppID || app.Success != 1 || app.Type != 0 {
				continue
			}
			if why = steamDoubt(it, title, app, page); why != "" {
				continue
			}
			if img := app.image(s.cfg.SteamAssets); img != "" {
				return img, nil
			}
			why = "sem imagem"
		}
	}
	return "", miss(ResultRejected, "\"%s\" na Steam: %s", title, why)
}

var numberedRE = regexp.MustCompile(`\pL\d{1,2}$`)

var steamWordRE = regexp.MustCompile(`(?i)\bsteam\b`)

// steamDoubt says why a Steam game with the right name may still be another game ("" = it is the one).
// A long or numbered title ("BioShock 2") is unique enough. A short one ("Screamer", "Marathon") or one released after its console died
// needs evidence: the same author, the same year, or the project's README pointing at the game's page or developer.
func steamDoubt(it *Item, title string, app *steamApp, page *repoPage) string {
	year := app.year()
	if known := it.knownYear(); known > 0 && year > 0 {
		if year >= known-1 && year <= known+1 {
			return ""
		}
		return fmt.Sprintf("é de %d, não de %d", year, known)
	}
	last := lastYear[it.Console]
	late := last > 0 && year > last
	if (titleWords(title) >= 3 || titleWords(title) == 2 && numberedRE.MatchString(titleKey(title))) && !late {
		return ""
	}
	owner := strings.SplitN(it.gitHubRepo(), "/", 2)[0]
	for _, c := range append(app.Basic.Developers, app.Basic.Publishers...) {
		dev := titleKey(c.Name)
		if len(dev) < 4 {
			continue
		}
		for _, who := range []string{owner, it.Author} {
			if k := titleKey(who); len(k) >= 4 && (strings.Contains(dev, k) || strings.Contains(k, dev)) {
				return ""
			}
		}
		if page != nil && !late && strings.Contains(titleKey(page.Text), dev) {
			return ""
		}
	}
	if page != nil {
		for _, id := range page.SteamIDs {
			if id == app.AppID {
				return ""
			}
		}
		if !late && titleWords(title) > 1 && len(page.SteamIDs) == 0 && steamWordRE.MatchString(page.Text) {
			return ""
		}
	}
	if late {
		return fmt.Sprintf("é de %d, depois do console", year)
	}
	return "nome curto, sem prova de que é o mesmo jogo"
}

// ---------------------------------------------------------------------------
// The project's own pages
// ---------------------------------------------------------------------------

// repoPage is what a repository's public page shows. The page does not spend the API quota and already has the
// README rendered, whatever its file name, with images served by GitHub itself.
type repoPage struct {
	Social   string   // custom social preview ("" = only GitHub's generated card)
	Images   []string // README images that may illustrate the project
	Text     string
	SteamIDs []int
}

var (
	imgTagRE   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	anyTagRE   = regexp.MustCompile(`(?s)<[^>]*>`)
	steamAppRE = regexp.MustCompile(`store\.steampowered\.com/app/(\d+)`)
	// badges, buttons, avatars and charts are not pictures of the project
	badgeRE = regexp.MustCompile(`(?i)\bbadges?\b|shields\.io|badgen\.net|/workflows/|/actions/|\.svg\b|ko-?fi|buymeacoffee|patreon|paypal|liberapay|opencollective|crowdin|weblate|star-?history|contrib\.rocks|contributors|komarev|visitor|repobeats|codecov|avatars\.githubusercontent|discord(app)?\.(com|gg)|get[-_ ]?it[-_ ]?on|google[-_ ]?play|play\.google|f-?droid|obtainium|app[-_ ]?store|\bqr[-_]?code|readme-stats|flagcdn|flag-icon|sponsor|donat`)
)

// thirdPartyRE matches pictures that belong to a library copied into the repository.
var thirdPartyRE = regexp.MustCompile(`(?i)/(third[-_ ]?party|vendor|externals?|deps|node_modules|submodules|(sdk|runtime|lib|libs|engine)/(.*/)?(docs?|manual))/`)

// othersRE captures the owner of an image served from a repository.
var othersRE = regexp.MustCompile(`^https://(?:github\.com|raw\.githubusercontent\.com)/([^/]+)/`)

func (s *Service) fetchRepoPage(ctx context.Context, repo string) (*repoPage, *lookupErr) {
	if repo == "" {
		return nil, miss(ResultNoMatch, "sem repositório no GitHub")
	}
	body, base, e := s.fetchHTML(ctx, s.imgHTTP, s.cfg.GitHubWeb+"/"+repo, 4<<20)
	if e != nil {
		return nil, e
	}
	p := &repoPage{}
	if og := ogImage(body, base); strings.Contains(og, "repository-images.") {
		p.Social = og
	}
	start := strings.Index(body, "<article")
	if start < 0 {
		return p, nil
	}
	readme := body[start:]
	if end := strings.Index(readme, "</article>"); end > 0 {
		readme = readme[:end]
	}
	p.Text = html.UnescapeString(anyTagRE.ReplaceAllString(readme, " "))
	for _, m := range steamAppRE.FindAllStringSubmatch(readme, 10) {
		if id, err := strconv.Atoi(m[1]); err == nil {
			p.SteamIDs = append(p.SteamIDs, id)
		}
	}
	for _, tag := range imgTagRE.FindAllString(readme, -1) {
		a := attrs(tag)
		src := html.UnescapeString(a["src"])
		if src == "" || badgeRE.MatchString(src+" "+a["data-canonical-src"]+" "+a["alt"]) || smallAttr(a["width"]) || smallAttr(a["height"]) {
			continue
		}
		if ref, err := url.Parse(src); err == nil {
			u := base.ResolveReference(ref).String()
			if m := othersRE.FindStringSubmatch(u); thirdPartyRE.MatchString(u) || m != nil && !strings.EqualFold(m[1], strings.SplitN(repo, "/", 2)[0]) && m[1] != "user-attachments" {
				continue // a library's or another project's picture
			}
			p.Images = append(p.Images, u)
		}
	}
	return p, nil
}

func smallAttr(v string) bool {
	n, err := strconv.Atoi(strings.TrimSuffix(v, "px"))
	return err == nil && n < 64
}

func ogImage(page string, base *url.URL) string {
	for _, prop := range []string{"og:image", "twitter:image"} {
		for _, tag := range metaTagRE.FindAllString(page, -1) {
			a := attrs(tag)
			if !strings.EqualFold(a["property"], prop) && !strings.EqualFold(a["name"], prop) {
				continue
			}
			if ref, err := url.Parse(strings.TrimSpace(html.UnescapeString(a["content"]))); err == nil && a["content"] != "" {
				return base.ResolveReference(ref).String()
			}
		}
	}
	return ""
}

func (s *Service) websiteOGImage(ctx context.Context, site string) (string, *lookupErr) {
	body, base, e := s.fetchHTML(ctx, s.publicImageClient(), site, 1<<20)
	if e != nil {
		return "", e
	}
	if u := ogImage(body, base); u != "" && !badgeRE.MatchString(u) {
		return u, nil
	}
	return "", miss(ResultNoMatch, "a página não declara og:image")
}

// fetchHTML GETs a page; base is its address after redirects.
func (s *Service) fetchHTML(ctx context.Context, client *http.Client, u string, limit int64) (string, *url.URL, *lookupErr) {
	req, err := s.newRequest(ctx, http.MethodGet, u)
	if err != nil || client == publicImageHTTP && !publicDownloadURL(req.URL) {
		return "", nil, miss(ResultError, "URL inválida")
	}
	req.Header.Set("Accept", "text/html")
	resp, err := client.Do(req)
	if err != nil {
		r, st, d := classify(err)
		return "", nil, &lookupErr{Result: r, Status: st, Detail: d}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		res := ResultHTTP
		if isRateLimited(resp) {
			res = ResultRateLimited
		}
		return "", nil, &lookupErr{Result: res, Status: resp.StatusCode, Detail: "a página respondeu " + resp.Status}
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "html") {
		return "", nil, miss(ResultNoMatch, "não é uma página HTML (%s)", ct)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return "", nil, miss(ResultNetwork, "a página não terminou de carregar")
	}
	return string(b), resp.Request.URL, nil
}

// stableURL drops the short-lived token GitHub adds to images pasted in a README, so a rejected image is still
// recognized later.
func stableURL(u string) string {
	if strings.HasPrefix(u, "https://private-user-images.githubusercontent.com/") {
		return stripSteamQuery(u)
	}
	return u
}

// ---------------------------------------------------------------------------
// Polite HTTP
// ---------------------------------------------------------------------------

// publicImageHTTP is for addresses anyone can write (README images, project sites, community ports): HTTPS to
// public servers only, never the server's own network.
var publicImageHTTP = &http.Client{Timeout: 60 * time.Second, Transport: communityHTTP.Transport, CheckRedirect: communityHTTP.CheckRedirect}

func (s *Service) publicImageClient() *http.Client {
	if s.cfg.AllowPrivateHosts {
		return s.imgHTTP
	}
	return publicImageHTTP
}

// hostGap is the minimum time between two requests to a host; the Steam store allows ~200 every 5 minutes.
var hostGap = map[string]time.Duration{
	"store.steampowered.com":     1600 * time.Millisecond,
	"api.steampowered.com":       300 * time.Millisecond,
	"github.com":                 800 * time.Millisecond,
	"opengraph.githubassets.com": 2500 * time.Millisecond,
	"en.wikipedia.org":           200 * time.Millisecond,
	"upload.wikimedia.org":       300 * time.Millisecond,
}

// politeTransport spaces the requests to each host and, after a 429, leaves the host alone for a while.
type politeTransport struct {
	next    http.RoundTripper
	mu      sync.Mutex
	free    map[string]time.Time
	blocked map[string]time.Time
}

func newPoliteTransport(next http.RoundTripper) *politeTransport {
	return &politeTransport{next: next, free: map[string]time.Time{}, blocked: map[string]time.Time{}}
}

func (p *politeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Host
	now := time.Now()
	p.mu.Lock()
	if until := p.blocked[host]; now.Before(until) {
		p.mu.Unlock()
		return nil, &lookupErr{Result: ResultRateLimited, Status: http.StatusTooManyRequests, Detail: host + " pediu uma pausa"}
	}
	at := now
	if f := p.free[host]; f.After(at) {
		at = f
	}
	p.free[host] = at.Add(hostGap[host])
	p.mu.Unlock()
	if wait := at.Sub(now); wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-t.C:
		}
	}
	resp, err := p.next.RoundTrip(req)
	if err == nil && isRateLimited(resp) {
		p.mu.Lock()
		p.blocked[host] = time.Now().Add(retryAfter(resp.Header, 5*time.Minute))
		p.mu.Unlock()
	}
	return resp, err
}

// retryAfter reads how long the server asked to wait (Retry-After or GitHub's X-RateLimit-Reset), up to 1 hour.
func retryAfter(h http.Header, def time.Duration) time.Duration {
	d := def
	if n, err := strconv.Atoi(h.Get("Retry-After")); err == nil && n > 0 {
		d = time.Duration(n) * time.Second
	} else if n, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil && h.Get("X-RateLimit-Remaining") == "0" {
		d = time.Until(time.Unix(n, 0))
	}
	return min(max(d, time.Second), time.Hour)
}
