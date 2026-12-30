package catalog

// Superadmin API of the AI review (mounted by AdminHandler, behind the admin auth):
//
//	GET  /api/admin/scrape/ai                       config (no keys) + progress + usage + last runs + counts
//	PUT  /api/admin/scrape/ai/config                change config (provider, keys, models, toggles)
//	POST /api/admin/scrape/ai/test                  one tiny request to the chosen provider
//	GET  /api/admin/scrape/ai/models?provider=      models the key can use
//	POST /api/admin/scrape/ai/run?scope=&limit=&fresh=1   start a review run → 202 (409 running)
//	POST /api/admin/scrape/ai/stop
//	GET  /api/admin/scrape/ai/items?filter=&q=&page=&size=
//	GET  /api/admin/scrape/ai/items/{id}
//	POST /api/admin/scrape/ai/items/{id}/review     review one item now (fresh, background) → 202
//	POST /api/admin/scrape/ai/items/{id}/cover      {"action":"approve|reject|set","url":""}
//	POST /api/admin/scrape/ai/items/{id}/shot       {"action":"approve|reject","url":""}

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Service) mountAIAdmin(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/scrape/ai", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.aiOverview())
	})
	mux.HandleFunc("PUT /api/admin/scrape/ai/config", func(w http.ResponseWriter, r *http.Request) {
		var p AIConfigPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&p); err != nil {
			writeMsg(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		cfg, err := s.ai.update(p)
		if err != nil {
			writeMsg(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cfg.view())
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/test", func(w http.ResponseWriter, r *http.Request) {
		cfg := s.ai.get()
		if p := r.URL.Query().Get("provider"); p == ProviderOpenAI || p == ProviderGemini {
			cfg.Provider = p
		}
		if cfg.key() == "" {
			writeMsg(w, http.StatusBadRequest, "sem chave para "+cfg.Provider)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		var ans struct {
			OK    bool   `json:"ok"`
			Reply string `json:"reply"`
		}
		start := time.Now()
		_, err := s.aiAsk(ctx, cfg, "Answer only with JSON.", `Reply with {"ok":true,"reply":"pronto"}`, nil, &ans)
		if err != nil {
			writeMsg(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": ans.OK, "provider": cfg.Provider, "model": cfg.model(), "ms": time.Since(start).Milliseconds()})
	})
	mux.HandleFunc("GET /api/admin/scrape/ai/models", func(w http.ResponseWriter, r *http.Request) {
		cfg := s.ai.get()
		p := r.URL.Query().Get("provider")
		key := cfg.OpenAIKey
		if p == ProviderGemini {
			key = cfg.GeminiKey
		} else {
			p = ProviderOpenAI
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		models, err := s.aiModels(ctx, p, key)
		if err != nil {
			writeMsg(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"provider": p, "models": models})
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/run", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		scope := q.Get("scope")
		switch scope {
		case ScopeAll, ScopeProblems, ScopeUnreviewed:
		default:
			scope = ScopeUnreviewed
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		n, err := s.StartAIReview(scope, limit, nil, "admin", q.Get("fresh") == "1")
		switch {
		case errors.Is(err, ErrBusy):
			writeMsg(w, http.StatusConflict, "a revisão por IA já está rodando")
		case err != nil:
			writeMsg(w, http.StatusBadRequest, err.Error())
		default:
			writeJSON(w, http.StatusAccepted, map[string]any{"started": true, "items": n})
		}
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/stop", func(w http.ResponseWriter, r *http.Request) {
		if !s.StopAIReview() {
			writeMsg(w, http.StatusConflict, "a revisão por IA não está rodando")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]bool{"stopping": true})
	})
	mux.HandleFunc("GET /api/admin/scrape/ai/items", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		writeJSON(w, http.StatusOK, s.aiItems(q.Get("filter"), q.Get("q"), page, size))
	})
	mux.HandleFunc("GET /api/admin/scrape/ai/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		it := s.Catalog().Get(r.PathValue("id"))
		if it == nil || it.Kind != "port" {
			writeMsg(w, http.StatusNotFound, "port não encontrado no catálogo")
			return
		}
		s.mu.Lock()
		row := s.aiRowLocked(it, true)
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, row)
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/items/{id}/review", func(w http.ResponseWriter, r *http.Request) {
		it := s.Catalog().Get(r.PathValue("id"))
		if it == nil || it.Kind != "port" {
			writeMsg(w, http.StatusNotFound, "port não encontrado no catálogo")
			return
		}
		if err := s.ReviewOne(it, true); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrBusy) {
				code = http.StatusConflict
			}
			writeMsg(w, code, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]bool{"queued": true})
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/items/{id}/cover", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Action, URL string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeMsg(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		if err := s.OverrideCover(ctx, r.PathValue("id"), body.Action, strings.TrimSpace(body.URL)); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrNotFound) {
				code = http.StatusNotFound
			}
			writeMsg(w, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/admin/scrape/ai/items/{id}/shot", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Action, URL string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeMsg(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		if err := s.OverrideShot(ctx, r.PathValue("id"), body.Action, strings.TrimSpace(body.URL)); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrNotFound) {
				code = http.StatusNotFound
			}
			writeMsg(w, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// ReviewOne reviews a single item in the background, ignoring cached verdicts when fresh.
func (s *Service) ReviewOne(it *Item, fresh bool) error {
	cfg := s.ai.get()
	if !cfg.Ready() {
		return ErrAIDisabled
	}
	s.aiRun.mu.Lock()
	busy := s.aiRun.busy[it.ID]
	s.aiRun.mu.Unlock()
	if busy {
		return ErrBusy
	}
	go func() {
		res := s.reviewItem(context.Background(), cfg, it, true, fresh)
		if res.err != nil && errors.Is(res.err, ErrBusy) {
			return
		}
		s.saveAndPublish()
	}()
	return nil
}

func manualVerdict(ok bool, reason string) *AIVerdict {
	return &AIVerdict{OK: ok, SameGame: ok, Confidence: 1, Manual: true, Reason: reason, Provider: "admin", At: time.Now()}
}

// OverrideCover: approve the stored cover, reject it (and look for another), or set one from a URL.
func (s *Service) OverrideCover(ctx context.Context, id, action, u string) error {
	it := s.Catalog().Get(id)
	if it == nil || it.Kind != "port" {
		return ErrNotFound
	}
	key := imageKey(id, "cover")
	switch action {
	case "approve":
		s.mu.Lock()
		st := s.state.Images[key]
		if st == nil || st.SHA256 == "" {
			s.mu.Unlock()
			return errors.New("este port não tem capa guardada para aprovar")
		}
		st.AI = manualVerdict(true, "Aprovada pelo superadmin.")
		s.aiLocked().Covers[id] = &AICoverReview{ItemID: id, Status: CoverManual, SourceURL: st.SourceURL, SHA256: st.SHA256, Verdict: st.AI, ReviewedAt: time.Now()}
		s.mu.Unlock()
	case "reject":
		s.mu.Lock()
		st := s.state.Images[key]
		if st == nil || st.SourceURL == "" {
			s.mu.Unlock()
			return errors.New("este port não tem capa para rejeitar")
		}
		prev := st.SourceURL
		if !st.isRejected(prev) {
			st.Rejected = append(st.Rejected, prev)
		}
		st.SHA256, st.SourceURL, st.Source, st.ContentType, st.ETag, st.AI = "", "", "", "", "", nil
		st.LastError = "capa rejeitada pelo superadmin"
		st.NextCheckAt = time.Time{} // the scraper looks for another (skipping rejected URLs)
		s.aiLocked().Covers[id] = &AICoverReview{ItemID: id, Status: CoverRejected, Previous: prev, Verdict: manualVerdict(false, "Rejeitada pelo superadmin."), ReviewedAt: time.Now()}
		s.mu.Unlock()
		if s.ai.get().Ready() {
			_ = s.ReviewOne(it, false) // the AI looks for a replacement now
		} else {
			_, _ = s.RescrapeItem(id, "cover")
		}
	case "set":
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return errors.New("informe a URL da imagem (http/https)")
		}
		s.gcMu.RLock()
		defer s.gcMu.RUnlock()
		sha, ctype, err := s.fetchImage(ctx, u)
		if err != nil {
			return err
		}
		now := time.Now()
		s.mu.Lock()
		st := s.state.Images[key]
		var rejected []string
		if st != nil {
			rejected = st.Rejected
			if st.SourceURL != "" && st.SourceURL != u {
				rejected = append(rejected, st.SourceURL)
			}
		}
		v := manualVerdict(true, "Definida pelo superadmin.")
		next := &ImageState{ItemID: id, Kind: "cover", Source: "manual", SourceURL: u, SHA256: sha, ContentType: ctype,
			FetchedAt: now, CheckedAt: now, NextCheckAt: now.Add(s.cfg.ImageInterval), AI: v, Rejected: without(rejected, u)}
		s.measureCover(it, next)
		s.state.Images[key] = next
		s.aiLocked().Covers[id] = &AICoverReview{ItemID: id, Status: CoverManual, SourceURL: u, SHA256: sha, Verdict: v, ReviewedAt: now}
		s.mu.Unlock()
	default:
		return errors.New("ação inválida (approve, reject ou set)")
	}
	s.saveAndPublish()
	return nil
}

func without(list []string, u string) []string {
	out := list[:0:0]
	for _, x := range list {
		if x != u {
			out = append(out, x)
		}
	}
	return out
}

// OverrideShot moves a screenshot between approved and rejected (manual decisions survive new reviews).
func (s *Service) OverrideShot(ctx context.Context, id, action, u string) error {
	it := s.Catalog().Get(id)
	if it == nil || it.Kind != "port" {
		return ErrNotFound
	}
	if u == "" {
		return errors.New("informe a URL da screenshot")
	}
	key := aiGameKey(it)
	switch action {
	case "approve":
		s.gcMu.RLock()
		defer s.gcMu.RUnlock()
		sha, ctype, err := s.fetchImage(ctx, u)
		if err != nil {
			return err
		}
		s.mu.Lock()
		g := s.aiGameLocked(it, key)
		g.Rejected = removeShot(g.Rejected, u)
		g.Shots = append(removeShot(g.Shots, u), AIShot{URL: u, Source: "manual", SHA256: sha, ContentType: ctype, Verdict: manualVerdict(true, "Aprovada pelo superadmin.")})
		g.Status = "approved"
		s.mu.Unlock()
	case "reject":
		s.mu.Lock()
		g := s.aiGameLocked(it, key)
		g.Shots = removeShot(g.Shots, u)
		g.Rejected = append(removeShot(g.Rejected, u), AIShot{URL: u, Source: "manual", Verdict: manualVerdict(false, "Rejeitada pelo superadmin.")})
		if len(g.Shots) == 0 {
			g.Status = "none"
		}
		s.mu.Unlock()
	default:
		return errors.New("ação inválida (approve ou reject)")
	}
	s.saveAndPublish()
	return nil
}

func (s *Service) aiGameLocked(it *Item, key string) *AIGame {
	g := s.aiLocked().Games[key]
	if g == nil {
		g = &AIGame{Key: key, Title: it.ProjectName}
		s.aiLocked().Games[key] = g
	}
	if g.ReviewedAt.IsZero() {
		g.ReviewedAt = time.Now()
	}
	return g
}

func removeShot(list []AIShot, u string) []AIShot {
	out := list[:0:0]
	for _, sh := range list {
		if sh.URL != u {
			out = append(out, sh)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Views
// ---------------------------------------------------------------------------

type AIOverview struct {
	Config   AIConfigView   `json:"config"`
	Progress AIProgress     `json:"progress"`
	Usage    AIUsage        `json:"usage"`
	Runs     []AIRunStats   `json:"runs"` // newest first
	Counts   map[string]int `json:"counts"`
	Pending  map[string]int `json:"pending"` // items each scope would review now
}

func (s *Service) aiOverview() AIOverview {
	out := AIOverview{Config: s.ai.get().view(), Progress: s.aiProgress(), Pending: map[string]int{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	out.Usage = s.aiLocked().Usage
	for i := len(s.aiLocked().Runs) - 1; i >= 0; i-- {
		out.Runs = append(out.Runs, s.aiLocked().Runs[i])
	}
	out.Counts = map[string]int{}
	for _, it := range s.Catalog().Items {
		if it.Kind != "port" {
			continue
		}
		for _, f := range aiFilters {
			if s.aiMatchLocked(it, f) {
				out.Counts[f]++
			}
		}
		for _, sc := range []string{ScopeUnreviewed, ScopeProblems, ScopeAll} {
			if s.aiNeedsLocked(it, sc) {
				out.Pending[sc]++
			}
		}
	}
	return out
}

var aiFilters = []string{"all", "pending", "replaced", "rejected", "doubtful", "nocover", "noshots", "approved", "errors"}

func (s *Service) aiMatchLocked(it *Item, filter string) bool {
	cov := s.aiLocked().Covers[it.ID]
	g := s.aiLocked().Games[aiGameKey(it)]
	img := s.state.Images[imageKey(it.ID, "cover")]
	switch filter {
	case "pending":
		return cov == nil
	case "replaced":
		return cov != nil && (cov.Status == CoverReplaced || cov.Status == CoverFound)
	case "rejected":
		return (cov != nil && cov.Status == CoverRejected) || (g != nil && len(g.Rejected) > 0)
	case "doubtful":
		return cov != nil && cov.Status == CoverDoubtful
	case "nocover":
		return img == nil || img.SHA256 == ""
	case "noshots":
		return g != nil && !g.ReviewedAt.IsZero() && len(g.Shots) == 0
	case "approved":
		return cov != nil && (cov.Status == CoverApproved || cov.Status == CoverManual)
	case "errors":
		return (cov != nil && cov.Status == CoverError) || (g != nil && g.Status == "error")
	}
	return true
}

type AIShotView struct {
	URL     string     `json:"url"`              // original URL
	Served  string     `json:"served,omitempty"` // our copy
	Source  string     `json:"source,omitempty"`
	Verdict *AIVerdict `json:"verdict,omitempty"`
}

type AIItemRow struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	ProjectName   string         `json:"projectName,omitempty"`
	Console       string         `json:"console,omitempty"`
	AlternativeOf string         `json:"alternativeOf,omitempty"`
	Cover         AdminImage     `json:"cover"`
	CoverVerdict  *AIVerdict     `json:"coverVerdict,omitempty"`
	Review        *AICoverReview `json:"review,omitempty"`
	Identity      *AIIdentity    `json:"identity,omitempty"`
	GameStatus    string         `json:"gameStatus,omitempty"`
	Shots         []AIShotView   `json:"shots"`
	RejectedShots []AIShotView   `json:"rejectedShots"`
	Rejected      []string       `json:"rejectedCovers,omitempty"`
	Busy          bool           `json:"busy,omitempty"`
}

func (s *Service) aiRowLocked(it *Item, full bool) AIItemRow {
	row := AIItemRow{ID: it.ID, Name: it.Name, ProjectName: it.ProjectName, Console: it.Console, AlternativeOf: it.AlternativeOf,
		Cover: s.imageViewLocked(it, "cover", false), Shots: []AIShotView{}, RejectedShots: []AIShotView{}}
	if st := s.state.Images[imageKey(it.ID, "cover")]; st != nil {
		row.CoverVerdict = st.AI
		row.Rejected = st.Rejected
	}
	if cov := s.aiLocked().Covers[it.ID]; cov != nil {
		c := *cov
		if !full {
			c.Tried = nil
		}
		row.Review = &c
	}
	if g := s.aiLocked().Games[aiGameKey(it)]; g != nil {
		row.Identity, row.GameStatus = g.Identity, g.Status
		for _, sh := range g.Shots {
			v := AIShotView{URL: sh.URL, Source: sh.Source, Verdict: sh.Verdict}
			if sh.SHA256 != "" && s.blobs.has(sh.SHA256) {
				v.Served = s.abs("/api/catalog/images/" + sh.SHA256)
			}
			row.Shots = append(row.Shots, v)
		}
		for _, sh := range g.Rejected {
			row.RejectedShots = append(row.RejectedShots, AIShotView{URL: sh.URL, Source: sh.Source, Verdict: sh.Verdict})
		}
	}
	s.aiRun.mu.Lock()
	row.Busy = s.aiRun.busy[it.ID]
	s.aiRun.mu.Unlock()
	return row
}

type AIItemsResponse struct {
	Total  int            `json:"total"`
	Page   int            `json:"page"`
	Size   int            `json:"size"`
	Filter string         `json:"filter"`
	Counts map[string]int `json:"counts"`
	Items  []AIItemRow    `json:"items"`
}

func (s *Service) aiItems(filter, query string, page, size int) AIItemsResponse {
	if filter == "" {
		filter = "all"
	}
	page = max(page, 1)
	if size <= 0 {
		size = 30
	}
	size = min(size, 100)
	query = strings.ToLower(strings.TrimSpace(query))
	out := AIItemsResponse{Page: page, Size: size, Filter: filter, Counts: map[string]int{}, Items: []AIItemRow{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	var match []*Item
	for _, it := range s.Catalog().Items {
		if it.Kind != "port" {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(it.Name+"\x00"+it.ProjectName+"\x00"+it.ID+"\x00"+it.Console), query) {
			continue
		}
		for _, f := range aiFilters {
			if s.aiMatchLocked(it, f) {
				out.Counts[f]++
			}
		}
		if s.aiMatchLocked(it, filter) {
			match = append(match, it)
		}
	}
	// most recently reviewed first, then by name
	reviewed := func(it *Item) time.Time {
		if c := s.aiLocked().Covers[it.ID]; c != nil {
			return c.ReviewedAt
		}
		return time.Time{}
	}
	sort.SliceStable(match, func(i, j int) bool {
		a, b := reviewed(match[i]), reviewed(match[j])
		if !a.Equal(b) {
			return a.After(b)
		}
		return strings.ToLower(match[i].Name) < strings.ToLower(match[j].Name)
	})
	out.Total = len(match)
	for i := (page - 1) * size; i < len(match) && i < page*size; i++ {
		out.Items = append(out.Items, s.aiRowLocked(match[i], false))
	}
	return out
}
