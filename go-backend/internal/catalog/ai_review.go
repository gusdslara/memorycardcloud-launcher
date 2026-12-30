package catalog

// AI review of the catalog artwork (superadmin tab "Revisão por IA"):
//
//  1. identify: the model names the ORIGINAL game behind a port ("007-QOS-X360-PORT" → "007: Quantum of
//     Solace", 2008, Xbox 360, Wikipedia title, Steam app id). Cached per game, used in every prompt and
//     as extra search terms.
//  2. cover: the stored cover is shown to the vision model. Approved → kept (the scraper only revalidates
//     it). Rejected → every candidate source (catalog, SteamGridDB, Steam, Wikipedia, plus the identified
//     title) is downloaded and judged until one is approved; the bad URL is never used again.
//  3. gameplay: the game's screenshots (build-time list, the port's gameplayUrl, Steam screenshots) are
//     judged one by one; only approved ones are served (live.images.shots), rejected URLs are listed in
//     live.images.rejected so the app and the site hide them from their bundled data too.
//
// Verdicts are cached by image hash + game, so re-running costs only what changed.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// AIVerdict is the model's (or the admin's) answer about one image.
type AIVerdict struct {
	OK         bool      `json:"ok"`
	Kind       string    `json:"kind,omitempty"` // what the image is: box_art, gameplay, logo, screenshot...
	SameGame   bool      `json:"sameGame"`
	Confidence float64   `json:"confidence"`
	Detected   string    `json:"detected,omitempty"` // title the model recognized
	Reason     string    `json:"reason,omitempty"`
	Provider   string    `json:"provider,omitempty"`
	Model      string    `json:"model,omitempty"`
	Manual     bool      `json:"manual,omitempty"` // decided by the superadmin
	At         time.Time `json:"at"`
}

// sure = the model answered with at least the configured confidence (both ways).
func (v *AIVerdict) sure(minConf float64) bool {
	return v != nil && (v.Manual || v.Confidence >= minConf)
}

// AIIdentity is the original game behind a catalog entry, as the model identified it.
type AIIdentity struct {
	IsGame         bool    `json:"isGame"`
	Title          string  `json:"title,omitempty"`
	Year           int     `json:"year,omitempty"`
	Platform       string  `json:"platform,omitempty"`
	WikipediaTitle string  `json:"wikipediaTitle,omitempty"`
	SteamAppID     int     `json:"steamAppId,omitempty"`
	Confidence     float64 `json:"confidence"`
	Note           string  `json:"note,omitempty"`
}

type AIShot struct {
	URL         string     `json:"url"`
	Source      string     `json:"source,omitempty"`
	SHA256      string     `json:"sha256,omitempty"`
	ContentType string     `json:"contentType,omitempty"`
	Verdict     *AIVerdict `json:"verdict,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// AIGame = review of one game (all ports of the same projectName share it).
type AIGame struct {
	Key        string      `json:"key"`
	Title      string      `json:"title"`
	Identity   *AIIdentity `json:"identity,omitempty"`
	Shots      []AIShot    `json:"shots,omitempty"`    // approved, best first
	Rejected   []AIShot    `json:"rejected,omitempty"` // judged not gameplay of this game
	Status     string      `json:"status,omitempty"`   // approved | none | error
	ReviewedAt time.Time   `json:"reviewedAt,omitempty"`
	Error      string      `json:"error,omitempty"`
}

type AICandidate struct {
	Source  string     `json:"source"`
	URL     string     `json:"url,omitempty"`
	Detail  string     `json:"detail,omitempty"`
	Verdict *AIVerdict `json:"verdict,omitempty"`
	Error   string     `json:"error,omitempty"`
}

// Cover review statuses.
const (
	CoverApproved = "approved" // the stored cover is right
	CoverReplaced = "replaced" // it was wrong; another source was approved
	CoverFound    = "found"    // there was none; one was found and approved
	CoverRejected = "rejected" // it was wrong and nothing better was found (removed)
	CoverDoubtful = "doubtful" // the model is not sure: kept, for the admin to decide
	CoverMissing  = "missing"  // no cover and no candidate approved
	CoverManual   = "manual"   // decided by the superadmin
	CoverError    = "error"
)

type AICoverReview struct {
	ItemID     string        `json:"itemId"`
	Status     string        `json:"status"`
	SourceURL  string        `json:"sourceUrl,omitempty"`
	SHA256     string        `json:"sha256,omitempty"`
	Verdict    *AIVerdict    `json:"verdict,omitempty"`
	Previous   string        `json:"previous,omitempty"` // the rejected URL it replaced
	Tried      []AICandidate `json:"tried,omitempty"`
	ReviewedAt time.Time     `json:"reviewedAt"`
	Error      string        `json:"error,omitempty"`
}

type AIRunStats struct {
	StartedAt      time.Time `json:"startedAt"`
	FinishedAt     time.Time `json:"finishedAt,omitempty"`
	Scope          string    `json:"scope"`
	Trigger        string    `json:"trigger"`
	Provider       string    `json:"provider"`
	Model          string    `json:"model"`
	Items          int       `json:"items"`
	Done           int       `json:"done"`
	CoversApproved int       `json:"coversApproved"`
	CoversReplaced int       `json:"coversReplaced"`
	CoversFound    int       `json:"coversFound"`
	CoversRejected int       `json:"coversRejected"`
	CoversDoubtful int       `json:"coversDoubtful"`
	CoversMissing  int       `json:"coversMissing"`
	ShotsApproved  int       `json:"shotsApproved"`
	ShotsRejected  int       `json:"shotsRejected"`
	GamesNoShots   int       `json:"gamesNoShots"`
	Errors         int       `json:"errors"`
	Requests       int64     `json:"requests"`
	Tokens         int64     `json:"tokens"`
	Error          string    `json:"error,omitempty"`
}

type AIUsage struct {
	Requests     int64     `json:"requests"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	Errors       int64     `json:"errors"`
	LastError    string    `json:"lastError,omitempty"`
	LastErrorAt  time.Time `json:"lastErrorAt,omitempty"`
}

type AIState struct {
	Games  map[string]*AIGame        `json:"games"`  // game key
	Covers map[string]*AICoverReview `json:"covers"` // item id
	Cache  map[string]*AIVerdict     `json:"cache"`  // purpose|sha|game key
	Runs   []AIRunStats              `json:"runs,omitempty"`
	// WebPorts = is each web port a real port? (webports_ai.go), by web port id
	WebPorts map[string]*WebPortVerdict `json:"webPorts,omitempty"`
	Usage    AIUsage                    `json:"usage"`
}

func (a *AIState) normalized() *AIState {
	if a == nil {
		a = &AIState{}
	}
	if a.Games == nil {
		a.Games = map[string]*AIGame{}
	}
	if a.Covers == nil {
		a.Covers = map[string]*AICoverReview{}
	}
	if a.Cache == nil {
		a.Cache = map[string]*AIVerdict{}
	}
	if a.WebPorts == nil {
		a.WebPorts = map[string]*WebPortVerdict{}
	}
	return a
}

// aiRunner = the review job (one at a time).
type aiRunner struct {
	running atomic.Bool
	mu      sync.Mutex // guards the fields below
	cancel  context.CancelFunc
	stats   AIRunStats
	current []string
	busy    map[string]bool // item ids being reviewed (single-item reviews included)
}

func aiGameKey(it *Item) string {
	t := it.ProjectName
	if t == "" {
		t = it.Name
	}
	return strings.ToLower(strings.TrimSpace(t))
}

func (s *Service) recordAIUsage(u aiUsage, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	us := &s.aiLocked().Usage
	us.Requests++
	us.InputTokens += int64(u.In)
	us.OutputTokens += int64(u.Out)
	if err != nil {
		us.Errors++
		us.LastError, us.LastErrorAt = shorten(err.Error(), 300), time.Now()
	}
	s.aiRun.mu.Lock()
	if s.aiRun.running.Load() {
		s.aiRun.stats.Requests++
		s.aiRun.stats.Tokens += int64(u.In + u.Out)
	}
	s.aiRun.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Prompts
// ---------------------------------------------------------------------------

const aiSystem = "You verify artwork for a catalog of video game ports, decompilations and recompilations. " +
	"Answer ONLY with the JSON object requested. Be strict and honest: when you cannot tell, use a low confidence. " +
	"Write every \"reason\" and \"note\" in Brazilian Portuguese, in one short sentence."

func gameLine(it *Item, id *AIIdentity) string {
	var b strings.Builder
	title := cleanArtTitle(it.ArtTitle())
	if id != nil && id.Title != "" {
		title = id.Title
	}
	fmt.Fprintf(&b, "Game: %q", title)
	var facts []string
	if id != nil && id.Year > 0 {
		facts = append(facts, fmt.Sprint(id.Year))
	} else if it.Game != nil && len(it.Game.Released) >= 4 {
		facts = append(facts, it.Game.Released[:4])
	}
	if id != nil && id.Platform != "" {
		facts = append(facts, "original platform: "+id.Platform)
	} else if it.Game != nil && len(it.Game.Platforms) > 0 {
		facts = append(facts, "platforms: "+strings.Join(it.Game.Platforms[:min(len(it.Game.Platforms), 4)], ", "))
	}
	if it.Game != nil && len(it.Game.Developers) > 0 {
		facts = append(facts, "developer: "+it.Game.Developers[0])
	}
	if len(facts) > 0 {
		b.WriteString(" (" + strings.Join(facts, "; ") + ")")
	}
	fmt.Fprintf(&b, ".\nCatalog entry: %q", it.Name)
	if it.Console != "" {
		fmt.Fprintf(&b, ", listed under %q", it.Console)
	}
	b.WriteString(".")
	return b.String()
}

func sizeLine(img *aiImage) string {
	if img.W > 0 && img.H > 0 {
		return fmt.Sprintf("\nImage size: %dx%d px.", img.W, img.H)
	}
	return ""
}

func coverPrompt(it *Item, id *AIIdentity, img *aiImage) string {
	return gameLine(it, id) + sizeLine(img) + `
Question: is this image the COVER ART of THIS game: box art, a retail or digital store cover, a Steam library capsule, or the game's official key art with its title?
Answer no when it is a screenshot or title screen, a logo or icon alone, a photo, a GitHub/avatar/project banner, fan art, art of ANOTHER game (other games of the same series, sequels, remakes with another title count as another game), a movie/book/franchise poster, or anything unrelated.
JSON: {"kind":"box_art|key_art|store_capsule|screenshot|title_screen|logo|icon|photo|banner|fan_art|other","same_game":true,"is_cover":true,"confidence":0.0,"detected_title":"","reason":""}`
}

func gameplayPrompt(it *Item, id *AIIdentity, img *aiImage) string {
	return gameLine(it, id) + sizeLine(img) + `
Question: is this image a SCREENSHOT OF THIS GAME RUNNING (gameplay, a level, characters, HUD; the game's own title screen or menus are acceptable)?
Answer no when it is box art or a cover, a logo, promotional art, a render or wallpaper, a photo of hardware or people, a screenshot of ANOTHER game (other games of the same series included), a launcher, website, desktop or app screenshot, a collage of covers, or anything unrelated.
JSON: {"kind":"gameplay|title_screen|menu|box_art|logo|promo_art|photo|app_ui|other","same_game":true,"is_gameplay":true,"confidence":0.0,"detected_title":"","reason":""}`
}

func identifyPrompt(it *Item) string {
	var b strings.Builder
	b.WriteString("Identify the ORIGINAL game this catalog entry is a port, decompilation, recompilation or remake of.\n")
	fmt.Fprintf(&b, "Entry name: %q\n", it.Name)
	if it.ProjectName != "" {
		fmt.Fprintf(&b, "Game name in the catalog: %q\n", it.ProjectName)
	}
	if it.Console != "" {
		fmt.Fprintf(&b, "Listed under: %q\n", it.Console)
	}
	if it.GithubRepo != "" {
		fmt.Fprintf(&b, "Repository: github.com/%s\n", it.GithubRepo)
	}
	if it.Description != "" {
		fmt.Fprintf(&b, "Description: %q\n", shorten(it.Description, 400))
	}
	if g := it.Game; g != nil {
		fmt.Fprintf(&b, "Known facts (may be wrong): name %q, released %q, platforms %v, developers %v\n", g.Name, g.Released, g.Platforms, g.Developers)
	}
	b.WriteString(`is_game is false for engines, tools, emulators, homebrew or collections that are not one specific game.
JSON: {"is_game":true,"title":"official English title","year":0,"platform":"original platform","wikipedia_title":"exact English Wikipedia article title, or empty if unsure","steam_app_id":0,"confidence":0.0,"note":""}`)
	return b.String()
}

// ---------------------------------------------------------------------------
// Model calls (cached)
// ---------------------------------------------------------------------------

func (s *Service) aiIdentify(ctx context.Context, cfg AIConfig, it *Item, fresh bool) (*AIIdentity, error) {
	key := aiGameKey(it)
	s.mu.Lock()
	g := s.aiLocked().Games[key]
	if g != nil && g.Identity != nil && !fresh {
		id := *g.Identity
		s.mu.Unlock()
		return &id, nil
	}
	s.mu.Unlock()
	var ans struct {
		IsGame     bool    `json:"is_game"`
		Title      string  `json:"title"`
		Year       int     `json:"year"`
		Platform   string  `json:"platform"`
		Wiki       string  `json:"wikipedia_title"`
		Steam      int     `json:"steam_app_id"`
		Confidence float64 `json:"confidence"`
		Note       string  `json:"note"`
	}
	if _, err := s.aiAsk(ctx, cfg, aiSystem, identifyPrompt(it), nil, &ans); err != nil {
		return nil, err
	}
	id := &AIIdentity{IsGame: ans.IsGame, Title: strings.TrimSpace(ans.Title), Year: ans.Year, Platform: ans.Platform,
		WikipediaTitle: strings.TrimSpace(ans.Wiki), SteamAppID: ans.Steam, Confidence: clamp01(ans.Confidence), Note: ans.Note}
	s.mu.Lock()
	g = s.aiLocked().Games[key]
	if g == nil {
		g = &AIGame{Key: key, Title: it.ProjectName}
		s.aiLocked().Games[key] = g
	}
	g.Identity = id
	s.mu.Unlock()
	return id, nil
}

func clamp01(f float64) float64 {
	if f > 1 && f <= 100 {
		f /= 100 // some models answer in percent
	}
	return max(0, min(1, f))
}

// aiJudge asks whether the stored blob sha is a cover / gameplay of the item's game.
func (s *Service) aiJudge(ctx context.Context, cfg AIConfig, it *Item, id *AIIdentity, purpose, sha, ctype string, fresh bool) (*AIVerdict, error) {
	cacheKey := purpose + "|" + sha + "|" + aiGameKey(it)
	if !fresh {
		s.mu.Lock()
		v := s.aiLocked().Cache[cacheKey]
		s.mu.Unlock()
		if v != nil && v.Model == cfg.model() {
			out := *v
			out.OK = aiAccept(&out, cfg)
			return &out, nil
		}
	}
	img, err := prepareAIImage(s.blobs.path(sha), ctype)
	if errors.Is(err, errSVG) {
		return &AIVerdict{Kind: "logo", Confidence: 1, Reason: "Imagem vetorial (SVG): é logo ou ícone.", At: time.Now(), Provider: "regra"}, nil
	}
	if err != nil {
		return nil, err
	}
	var ans struct {
		Kind       string  `json:"kind"`
		SameGame   bool    `json:"same_game"`
		IsCover    *bool   `json:"is_cover"`
		IsGameplay *bool   `json:"is_gameplay"`
		Confidence float64 `json:"confidence"`
		Detected   string  `json:"detected_title"`
		Reason     string  `json:"reason"`
	}
	prompt := coverPrompt(it, id, img)
	if purpose == "gameplay" {
		prompt = gameplayPrompt(it, id, img)
	}
	if _, err := s.aiAsk(ctx, cfg, aiSystem, prompt, img, &ans); err != nil {
		return nil, err
	}
	match := ans.IsCover
	if purpose == "gameplay" {
		match = ans.IsGameplay
	}
	v := &AIVerdict{Kind: ans.Kind, SameGame: ans.SameGame, Confidence: clamp01(ans.Confidence), Detected: ans.Detected,
		Reason: shorten(strings.TrimSpace(ans.Reason), 300), Provider: cfg.Provider, Model: cfg.model(), At: time.Now()}
	v.OK = match != nil && *match && ans.SameGame // before the threshold (cached), see aiAccept
	s.mu.Lock()
	s.aiLocked().Cache[cacheKey] = &AIVerdict{OK: v.OK, Kind: v.Kind, SameGame: v.SameGame, Confidence: v.Confidence,
		Detected: v.Detected, Reason: v.Reason, Provider: v.Provider, Model: v.Model, At: v.At}
	s.mu.Unlock()
	v.OK = aiAccept(v, cfg)
	return v, nil
}

// aiAccept applies the confidence threshold to a cached "match" answer.
func aiAccept(v *AIVerdict, cfg AIConfig) bool {
	return v.OK && v.SameGame && v.Confidence >= cfg.MinConfidence
}

// ---------------------------------------------------------------------------
// Candidates
// ---------------------------------------------------------------------------

type aiCand struct {
	Source string
	URL    string
	Detail string
	find   func() ([]string, *lookupErr)
}

// aiCoverCandidates = the scraper's own plan + searches with the identified title.
func (s *Service) aiCoverCandidates(ctx context.Context, it *Item, id *AIIdentity) []aiCand {
	var out []aiCand
	for _, c := range s.discoverImage(ctx, it, "cover") {
		if c.Project || c.expand != nil {
			continue // stand-ins are not claims of box art, and a sibling's cover is judged on the sibling
		}
		c := c
		ac := aiCand{Source: c.Source, URL: c.URL, Detail: c.Detail}
		if c.URL == "" && c.find != nil {
			ac.find = func() ([]string, *lookupErr) {
				u, e := c.find()
				if u == "" {
					return nil, e
				}
				return []string{u}, nil
			}
		}
		out = append(out, ac)
	}
	if id == nil || !id.IsGame || id.Title == "" {
		return out
	}
	title := id.Title
	if s.cfg.SteamGridDBKey != "" {
		out = append(out, aiCand{Source: "steamgriddb", Detail: "busca (IA): " + title, find: func() ([]string, *lookupErr) {
			return s.steamGridDBGrids(ctx, title, 4)
		}})
	}
	if id.SteamAppID > 0 && (it.Art == nil || it.Art.SteamAppID != id.SteamAppID) {
		out = append(out, aiCand{Source: "steam", URL: fmt.Sprintf("%s/steam/apps/%d/library_600x900.jpg", s.cfg.SteamCDN, id.SteamAppID), Detail: "app id identificado pela IA"})
	}
	wikis := []string{}
	if id.WikipediaTitle != "" {
		wikis = append(wikis, id.WikipediaTitle)
	}
	wikis = append(wikis, title+" (video game)", title)
	for _, w := range wikis {
		w := w
		out = append(out, aiCand{Source: "wikipedia", Detail: "artigo (IA): " + w, find: func() ([]string, *lookupErr) {
			u, e := s.wikipediaPageImageLookup(ctx, it, w, false) // the vision model checks it is the right game
			if u == "" {
				return nil, e
			}
			return []string{u}, nil
		}})
	}
	return out
}

// steamGridDBGrids returns up to n 600x900 grids of the best search hits.
func (s *Service) steamGridDBGrids(ctx context.Context, title string, n int) ([]string, *lookupErr) {
	if title == "" {
		return nil, miss(ResultNoMatch, "sem título")
	}
	hdr := map[string][]string{"Authorization": {"Bearer " + s.cfg.SteamGridDBKey}}
	var search struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if e := s.getJSON(ctx, s.cfg.SteamGridDBAPI+"/search/autocomplete/"+url.PathEscape(title), hdr, 2<<20, &search); e != nil {
		return nil, e
	}
	var out []string
	for i, g := range search.Data {
		if i >= 2 || len(out) >= n {
			break
		}
		var art struct {
			Data []struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if e := s.getJSON(ctx, fmt.Sprintf("%s/grids/game/%d?dimensions=600x900", s.cfg.SteamGridDBAPI, g.ID), hdr, 2<<20, &art); e != nil {
			continue
		}
		for _, a := range art.Data {
			if a.URL != "" && len(out) < n {
				out = append(out, a.URL)
			}
		}
	}
	if len(out) == 0 {
		return nil, miss(ResultNoMatch, "nada no SteamGridDB para \"%s\"", title)
	}
	return out, nil
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func looseTitle(t string) string { return nonAlnum.ReplaceAllString(strings.ToLower(t), "") }

// steamShots lists screenshots of a Steam app, only when its store name matches the game.
func (s *Service) steamShots(ctx context.Context, appID int, title string, n int) []string {
	if appID <= 0 || s.cfg.SteamStoreAPI == "" {
		return nil
	}
	var body map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name        string `json:"name"`
			Screenshots []struct {
				Full string `json:"path_full"`
			} `json:"screenshots"`
		} `json:"data"`
	}
	if e := s.getJSON(ctx, fmt.Sprintf("%s/appdetails?appids=%d&filters=basic,screenshots", s.cfg.SteamStoreAPI, appID), nil, 4<<20, &body); e != nil {
		return nil
	}
	app := body[fmt.Sprint(appID)]
	if !app.Success {
		return nil
	}
	a, b := looseTitle(app.Data.Name), looseTitle(title)
	if title != "" && a != "" && b != "" && !strings.Contains(a, b) && !strings.Contains(b, a) {
		return nil // the app id points to another game
	}
	var out []string
	for _, sh := range app.Data.Screenshots {
		if sh.Full != "" && len(out) < n {
			out = append(out, stripSteamQuery(sh.Full))
		}
	}
	return out
}

func stripSteamQuery(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}

// fetchImage downloads u into the blob store and checks it is an image.
func (s *Service) fetchImage(ctx context.Context, u string) (sha, ctype string, err error) {
	sha, _, ctype, _, _, err = s.downloadBlob(ctx, u, s.cfg.MaxImageBytes, nil)
	if err != nil {
		_, _, d := classify(err)
		return "", "", errors.New(d)
	}
	if !strings.HasPrefix(strings.ToLower(ctype), "image/") {
		return "", "", fmt.Errorf("não é imagem (%s)", ctype)
	}
	return sha, ctype, nil
}

// ---------------------------------------------------------------------------
// Cover
// ---------------------------------------------------------------------------

func (s *Service) aiReviewCover(ctx context.Context, cfg AIConfig, it *Item, id *AIIdentity, fresh bool) (*AICoverReview, error) {
	key := imageKey(it.ID, "cover")
	s.mu.Lock()
	st := s.state.Images[key]
	if st == nil {
		st = &ImageState{ItemID: it.ID, Kind: "cover"}
		s.state.Images[key] = st
	}
	cur := *st
	cur.Rejected = append([]string(nil), st.Rejected...)
	s.mu.Unlock()

	rev := &AICoverReview{ItemID: it.ID, ReviewedAt: time.Now()}
	// A picture of the project is not judged: the review looks for box art as if there were no cover.
	has := cur.SHA256 != "" && s.blobs.has(cur.SHA256) && !cur.projectCover()
	if has && cur.AI != nil && cur.AI.Manual {
		rev.Status, rev.SourceURL, rev.SHA256, rev.Verdict = CoverManual, cur.SourceURL, cur.SHA256, cur.AI
		return rev, nil
	}
	rejectedURL := ""
	if has {
		v, err := s.aiJudge(ctx, cfg, it, id, "cover", cur.SHA256, cur.ContentType, fresh)
		if err != nil {
			return nil, err
		}
		rev.SourceURL, rev.SHA256, rev.Verdict = cur.SourceURL, cur.SHA256, v
		if v.OK {
			rev.Status = CoverApproved
			s.mu.Lock()
			if st := s.state.Images[key]; st != nil && st.SHA256 == cur.SHA256 {
				st.AI = v
			}
			s.mu.Unlock()
			return rev, nil
		}
		rejectedURL = cur.SourceURL
	}

	// Look for a cover that passes: every source the scraper knows + the identified title.
	tried := map[string]bool{rejectedURL: true}
	banned := map[string]bool{}
	for _, r := range cur.Rejected {
		banned[r] = true
	}
	judged := 0
	var found *ImageState
	var newlyBanned []string
	for _, c := range s.aiCoverCandidates(ctx, it, id) {
		if ctx.Err() != nil || judged >= cfg.MaxCandidates {
			break
		}
		urls := []string{c.URL}
		if c.URL == "" && c.find != nil {
			got, e := c.find()
			if len(got) == 0 {
				d := c.Detail
				if e != nil && e.Detail != "" {
					d += " — " + e.Detail
				}
				rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, Detail: d, Error: "nada encontrado"})
				continue
			}
			urls = got
		}
		for _, u := range urls {
			if u == "" || tried[u] || judged >= cfg.MaxCandidates {
				continue
			}
			tried[u] = true
			if banned[u] {
				rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, URL: u, Error: "já rejeitada antes"})
				continue
			}
			sha, ctype, err := s.fetchImage(ctx, u)
			if err != nil {
				rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, URL: u, Error: err.Error()})
				continue
			}
			if sha == cur.SHA256 && rejectedURL != "" {
				rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, URL: u, Error: "mesma imagem rejeitada"})
				continue
			}
			judged++
			v, err := s.aiJudge(ctx, cfg, it, id, "cover", sha, ctype, fresh)
			if err != nil {
				if errors.Is(err, ErrAIQuota) || ctx.Err() != nil {
					return nil, err
				}
				rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, URL: u, Error: err.Error()})
				continue
			}
			rev.Tried = append(rev.Tried, AICandidate{Source: c.Source, URL: u, Verdict: v})
			if v.OK {
				now := time.Now()
				found = &ImageState{ItemID: it.ID, Kind: "cover", Source: c.Source, SourceURL: u, SHA256: sha, ContentType: ctype,
					FetchedAt: now, CheckedAt: now, NextCheckAt: now.Add(s.cfg.ImageInterval), AI: v}
				break
			}
			if v.sure(cfg.MinConfidence) {
				newlyBanned = append(newlyBanned, u)
			}
		}
		if found != nil {
			break
		}
	}
	if len(rev.Tried) > 16 {
		rev.Tried = rev.Tried[len(rev.Tried)-16:]
	}

	if found != nil {
		s.measureCover(it, found)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st = s.state.Images[key]
	if st.SHA256 != cur.SHA256 && st.SHA256 != "" && found == nil {
		// the scraper changed the image meanwhile: leave it for the next review
		rev.Status = CoverDoubtful
		return rev, nil
	}
	ban := func(u string) {
		if u != "" && !st.isRejected(u) {
			st.Rejected = append(st.Rejected, u)
		}
	}
	for _, u := range newlyBanned {
		ban(u)
	}
	sureWrong := rev.Verdict != nil && rev.Verdict.sure(cfg.MinConfidence)
	switch {
	case found != nil:
		if rejectedURL != "" && sureWrong {
			ban(rejectedURL)
		}
		rejected := st.Rejected
		*st = *found
		st.Rejected = rejected
		rev.Previous, rev.SourceURL, rev.SHA256, rev.Verdict = rejectedURL, found.SourceURL, found.SHA256, found.AI
		rev.Status = CoverFound
		if rejectedURL != "" {
			rev.Status = CoverReplaced
		}
	case rejectedURL != "" && sureWrong:
		// Wrong and nothing better: the project's own image is better than another game's art.
		ban(rejectedURL)
		st.SHA256, st.SourceURL, st.Source, st.ContentType, st.ETag, st.AI = "", "", "", "", "", nil
		st.LastError = "capa rejeitada pela revisão de IA"
		st.ProjectOnly = true
		st.NextCheckAt = time.Time{} // the next run brings the project's own image
		rev.Previous, rev.Status = rejectedURL, CoverRejected
	case rejectedURL != "":
		rev.Status = CoverDoubtful // the model is not sure: keep it for the admin
	default:
		rev.Status = CoverMissing
	}
	return rev, nil
}

// ---------------------------------------------------------------------------
// Gameplay
// ---------------------------------------------------------------------------

func (s *Service) aiShotCandidates(ctx context.Context, it *Item, id *AIIdentity, n int) []aiCand {
	var out []aiCand
	seen := map[string]bool{}
	add := func(src, u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, aiCand{Source: src, URL: u})
		}
	}
	key := aiGameKey(it)
	for _, other := range s.Catalog().Items { // every port of the same game
		if aiGameKey(other) != key {
			continue
		}
		if other.GameplayURL != "" && (len(other.Shots) == 0 || other.GameplayURL != other.Shots[0]) {
			add("projeto", other.GameplayURL)
		}
		for _, u := range other.Shots {
			add(shotSource(u), u)
		}
	}
	// Steam screenshots: reliable gameplay when the app id is the right game
	title := cleanArtTitle(it.ArtTitle())
	if id != nil && id.Title != "" {
		title = id.Title
	}
	ids := []int{}
	if it.Art != nil && it.Art.SteamAppID > 0 {
		ids = append(ids, it.Art.SteamAppID)
	}
	if it.Game != nil && it.Game.SteamAppID > 0 {
		ids = append(ids, it.Game.SteamAppID)
	}
	if id != nil && id.SteamAppID > 0 {
		ids = append(ids, id.SteamAppID)
	}
	done := map[int]bool{}
	for _, app := range ids {
		if done[app] {
			continue
		}
		done[app] = true
		for _, u := range s.steamShots(ctx, app, title, n) {
			add("steam", u)
		}
	}
	return out
}

func shotSource(u string) string {
	switch {
	case strings.Contains(u, "wikimedia.org"):
		return "wikipedia"
	case strings.Contains(u, "steamstatic") || strings.Contains(u, "steampowered"):
		return "steam"
	case strings.Contains(u, "libretro"):
		return "libretro"
	case strings.Contains(u, "recompstore") || strings.Contains(u, "recomplauncher"):
		return "recomplauncher"
	}
	return "catálogo"
}

func (s *Service) aiReviewShots(ctx context.Context, cfg AIConfig, it *Item, id *AIIdentity, fresh bool) (*AIGame, error) {
	key := aiGameKey(it)
	s.mu.Lock()
	prev := s.aiLocked().Games[key]
	manual := map[string]AIShot{}
	if prev != nil {
		for _, sh := range append(append([]AIShot{}, prev.Shots...), prev.Rejected...) {
			if sh.Verdict != nil && sh.Verdict.Manual {
				manual[sh.URL] = sh
			}
		}
	}
	s.mu.Unlock()

	g := &AIGame{Key: key, Title: it.ProjectName, Identity: id, ReviewedAt: time.Now()}
	judged := 0
	limit := cfg.MaxCandidates + 2
	for _, c := range s.aiShotCandidates(ctx, it, id, 6) {
		if ctx.Err() != nil || len(g.Shots) >= cfg.MaxShots || judged >= limit {
			break
		}
		if m, ok := manual[c.URL]; ok && (m.Verdict.OK == false || s.blobs.has(m.SHA256)) {
			if m.Verdict.OK {
				g.Shots = append(g.Shots, m)
			} else {
				g.Rejected = append(g.Rejected, m)
			}
			continue
		}
		sha, ctype, err := s.fetchImage(ctx, c.URL)
		if err != nil {
			continue // broken links are not "wrong": the next review tries again
		}
		judged++
		v, err := s.aiJudge(ctx, cfg, it, id, "gameplay", sha, ctype, fresh)
		if err != nil {
			if errors.Is(err, ErrAIQuota) || ctx.Err() != nil {
				return nil, err
			}
			g.Error = err.Error()
			continue
		}
		sh := AIShot{URL: c.URL, Source: c.Source, SHA256: sha, ContentType: ctype, Verdict: v}
		switch {
		case v.OK:
			g.Shots = append(g.Shots, sh)
		case v.sure(cfg.MinConfidence):
			sh.SHA256 = "" // the file is not kept
			g.Rejected = append(g.Rejected, sh)
		}
	}
	for u, m := range manual { // manual decisions not reached by the loop stay
		if !containsShot(g.Shots, u) && !containsShot(g.Rejected, u) {
			if m.Verdict.OK && s.blobs.has(m.SHA256) {
				g.Shots = append(g.Shots, m)
			} else if !m.Verdict.OK {
				g.Rejected = append(g.Rejected, m)
			}
		}
	}
	g.Status = "none"
	if len(g.Shots) > 0 {
		g.Status = "approved"
	}
	if g.Error != "" && len(g.Shots) == 0 && len(g.Rejected) == 0 {
		g.Status = "error"
	}
	s.mu.Lock()
	s.aiLocked().Games[key] = g
	s.mu.Unlock()
	return g, nil
}

func containsShot(list []AIShot, u string) bool {
	for _, sh := range list {
		if sh.URL == u {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Job
// ---------------------------------------------------------------------------

// Review scopes.
const (
	ScopeUnreviewed = "unreviewed" // never reviewed, or the image changed since
	ScopeProblems   = "problems"   // without an approved cover or gameplay, doubtful, errors
	ScopeAll        = "all"        // everything (cached verdicts make it cheap)
)

var ErrAIDisabled = errors.New("a revisão por IA está desligada ou sem chave do provedor escolhido")

// aiNeeds tells whether the item is in scope. Caller holds s.mu.
func (s *Service) aiNeedsLocked(it *Item, scope string) bool {
	if it.Kind != "port" {
		return false
	}
	img := s.state.Images[imageKey(it.ID, "cover")]
	cov := s.aiLocked().Covers[it.ID]
	game := s.aiLocked().Games[aiGameKey(it)]
	switch scope {
	case ScopeAll:
		return true
	case ScopeProblems:
		if cov == nil || game == nil || game.Status != "approved" {
			return true
		}
		switch cov.Status {
		case CoverApproved, CoverReplaced, CoverFound, CoverManual:
			return img == nil || img.projectCover() || img.SHA256 != cov.SHA256
		}
		return true
	default: // unreviewed
		if cov == nil || game == nil || game.ReviewedAt.IsZero() {
			return true
		}
		cur := ""
		if img != nil && !img.projectCover() {
			cur = img.SHA256
		}
		return cur != cov.SHA256 && !(cur == "" && cov.Status == CoverRejected)
	}
}

// StartAIReview starts a review run in the background. ids (optional) limits it to those items.
func (s *Service) StartAIReview(scope string, limit int, ids []string, trigger string, fresh bool) (int, error) {
	cfg := s.ai.get()
	if !cfg.Ready() {
		return 0, ErrAIDisabled
	}
	if !s.aiRun.running.CompareAndSwap(false, true) {
		return 0, ErrBusy
	}
	var items []*Item
	s.mu.Lock()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var alts []*Item
	for _, it := range s.Catalog().Items {
		if it.Kind != "port" {
			continue
		}
		if len(want) > 0 {
			if want[it.ID] {
				items = append(items, it)
			}
			continue
		}
		if !s.aiNeedsLocked(it, scope) {
			continue
		}
		if it.AlternativeOf != "" {
			alts = append(alts, it)
		} else {
			items = append(items, it)
		}
	}
	s.mu.Unlock()
	items = append(items, alts...) // main ports first
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	if len(want) > 0 {
		scope = "itens"
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.aiRun.mu.Lock()
	s.aiRun.cancel = cancel
	s.aiRun.stats = AIRunStats{StartedAt: time.Now(), Scope: scope, Trigger: trigger, Provider: cfg.Provider, Model: cfg.model(), Items: len(items)}
	s.aiRun.current = nil
	s.aiRun.mu.Unlock()
	go s.runAIReview(ctx, cfg, items, fresh)
	return len(items), nil
}

func (s *Service) StopAIReview() bool {
	s.aiRun.mu.Lock()
	defer s.aiRun.mu.Unlock()
	if !s.aiRun.running.Load() || s.aiRun.cancel == nil {
		return false
	}
	s.aiRun.cancel()
	return true
}

func (s *Service) runAIReview(ctx context.Context, cfg AIConfig, items []*Item, fresh bool) {
	defer s.aiRun.running.Store(false)
	defer func() {
		s.aiRun.mu.Lock()
		s.aiRun.cancel = nil
		s.aiRun.current = nil
		s.aiRun.mu.Unlock()
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg        sync.WaitGroup
		next      atomic.Int64
		gamesMu   sync.Mutex
		gamesDone = map[string]bool{}
		fatal     atomic.Pointer[string]
	)
	workers := max(1, min(s.cfg.Concurrency, 3))
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= len(items) {
					return
				}
				it := items[i]
				gamesMu.Lock()
				doShots := !gamesDone[aiGameKey(it)]
				gamesDone[aiGameKey(it)] = true
				gamesMu.Unlock()
				s.aiRun.mu.Lock()
				s.aiRun.current = append(s.aiRun.current, it.Name)
				s.aiRun.mu.Unlock()

				res := s.reviewItem(ctx, cfg, it, doShots, fresh)

				s.aiRun.mu.Lock()
				st := &s.aiRun.stats
				st.Done++
				for k, name := range s.aiRun.current {
					if name == it.Name {
						s.aiRun.current = append(s.aiRun.current[:k], s.aiRun.current[k+1:]...)
						break
					}
				}
				if res.err != nil {
					st.Errors++
				}
				if res.cover != nil {
					switch res.cover.Status {
					case CoverApproved, CoverManual:
						st.CoversApproved++
					case CoverReplaced:
						st.CoversReplaced++
					case CoverFound:
						st.CoversFound++
					case CoverRejected:
						st.CoversRejected++
					case CoverDoubtful:
						st.CoversDoubtful++
					case CoverMissing:
						st.CoversMissing++
					}
				}
				if res.game != nil {
					st.ShotsApproved += len(res.game.Shots)
					st.ShotsRejected += len(res.game.Rejected)
					if len(res.game.Shots) == 0 {
						st.GamesNoShots++
					}
				}
				done := st.Done
				s.aiRun.mu.Unlock()
				if res.err != nil && errors.Is(res.err, ErrAIQuota) {
					msg := "pausado: " + res.err.Error()
					fatal.Store(&msg)
					cancel()
				}
				if done%10 == 0 {
					s.saveAndPublish()
				}
			}
		}()
	}
	wg.Wait()

	s.aiRun.mu.Lock()
	st := s.aiRun.stats
	st.FinishedAt = time.Now()
	if m := fatal.Load(); m != nil {
		st.Error = *m
	} else if ctx.Err() != nil && st.Done < st.Items {
		st.Error = "interrompido"
	}
	s.aiRun.stats = st
	s.aiRun.mu.Unlock()
	s.mu.Lock()
	s.aiLocked().Runs = append(s.aiLocked().Runs, st)
	if len(s.aiLocked().Runs) > maxRuns {
		s.aiLocked().Runs = append([]AIRunStats(nil), s.aiLocked().Runs[len(s.aiLocked().Runs)-maxRuns:]...)
	}
	s.mu.Unlock()
	s.saveAndPublish()
	log.Printf("[catalog] revisão por IA: %d/%d itens, capas trocadas %d, rejeitadas %d, shots aprovadas %d (%s)",
		st.Done, st.Items, st.CoversReplaced, st.CoversRejected, st.ShotsApproved, st.Error)
}

type aiItemResult struct {
	cover *AICoverReview
	game  *AIGame
	err   error
}

// reviewItem runs identify → cover → gameplay for one item. Holds gcMu (read) so blobs downloaded
// for candidates survive until they are committed.
func (s *Service) reviewItem(ctx context.Context, cfg AIConfig, it *Item, doShots, fresh bool) (res aiItemResult) {
	s.aiRun.mu.Lock()
	if s.aiRun.busy == nil {
		s.aiRun.busy = map[string]bool{}
	}
	if s.aiRun.busy[it.ID] {
		s.aiRun.mu.Unlock()
		return aiItemResult{err: ErrBusy}
	}
	s.aiRun.busy[it.ID] = true
	s.aiRun.mu.Unlock()
	defer func() {
		s.aiRun.mu.Lock()
		delete(s.aiRun.busy, it.ID)
		s.aiRun.mu.Unlock()
	}()

	s.gcMu.RLock()
	defer s.gcMu.RUnlock()
	ictx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()

	id, err := s.aiIdentify(ictx, cfg, it, fresh)
	if err != nil {
		if errors.Is(err, ErrAIQuota) || ctx.Err() != nil {
			return aiItemResult{err: err}
		}
		id = nil // reviews still work with the catalog's own title
	}
	cov, err := s.aiReviewCover(ictx, cfg, it, id, fresh)
	if err != nil {
		if errors.Is(err, ErrAIQuota) || ctx.Err() != nil {
			return aiItemResult{err: err}
		}
		cov = &AICoverReview{ItemID: it.ID, Status: CoverError, Error: shorten(err.Error(), 300), ReviewedAt: time.Now()}
		res.err = err
	}
	s.mu.Lock()
	s.aiLocked().Covers[it.ID] = cov
	s.mu.Unlock()
	res.cover = cov
	if doShots {
		g, err := s.aiReviewShots(ictx, cfg, it, id, fresh)
		if err != nil {
			if errors.Is(err, ErrAIQuota) || ctx.Err() != nil {
				return aiItemResult{cover: cov, err: err}
			}
			res.err = err
		}
		res.game = g
	}
	return res
}

func (s *Service) saveAndPublish() {
	s.mu.Lock()
	if err := saveState(filepath.Join(s.cfg.DataDir, "state.json"), s.state); err != nil {
		log.Printf("[catalog] save state: %v", err)
	}
	s.mu.Unlock()
	s.rebuildResponse()
}

// AIProgress = what the admin polls.
type AIProgress struct {
	Running bool       `json:"running"`
	Current []string   `json:"current,omitempty"`
	Run     AIRunStats `json:"run"`
}

func (s *Service) aiProgress() AIProgress {
	s.aiRun.mu.Lock()
	defer s.aiRun.mu.Unlock()
	return AIProgress{Running: s.aiRun.running.Load(), Current: append([]string(nil), s.aiRun.current...), Run: s.aiRun.stats}
}

// aiBlobs = files the AI review keeps (approved screenshots). Caller holds s.mu.
func (s *Service) aiBlobsLocked(keep map[string]bool) {
	for _, g := range s.aiLocked().Games {
		for _, sh := range g.Shots {
			if sh.SHA256 != "" {
				keep[sh.SHA256] = true
			}
		}
	}
}

// aiShotFileLocked finds the content type of an approved screenshot blob. Caller holds s.mu.
func (s *Service) aiShotFileLocked(sha string) (string, bool) {
	for _, g := range s.aiLocked().Games {
		for _, sh := range g.Shots {
			if sh.SHA256 == sha {
				return sh.ContentType, true
			}
		}
	}
	return "", false
}

// aiLiveLocked fills the reviewed artwork of the public response. Caller holds s.mu.
func (s *Service) aiLiveLocked(it *Item, img *liveImages) {
	if st := s.state.Images[imageKey(it.ID, "cover")]; st != nil {
		img.Rejected = append(img.Rejected, st.Rejected...)
		img.CoverVerified = st.approved()
	}
	g := s.aiLocked().Games[aiGameKey(it)]
	if g == nil || g.ReviewedAt.IsZero() || g.Status == "error" {
		return
	}
	img.Reviewed = true
	img.Gameplay = ""
	for _, sh := range g.Shots {
		if sh.SHA256 != "" && s.blobs.has(sh.SHA256) {
			img.Shots = append(img.Shots, s.abs("/api/catalog/images/"+sh.SHA256))
		}
	}
	if len(img.Shots) > 0 {
		img.Gameplay = img.Shots[0]
	}
	for _, sh := range g.Rejected {
		img.Rejected = append(img.Rejected, sh.URL)
	}
	sort.Strings(img.Rejected)
}

// aiLocked returns the AI state, creating it when missing (old state files, tests). Caller holds s.mu.
func (s *Service) aiLocked() *AIState {
	if s.state.AI == nil {
		s.state.AI = (*AIState)(nil).normalized()
	}
	return s.state.AI
}
