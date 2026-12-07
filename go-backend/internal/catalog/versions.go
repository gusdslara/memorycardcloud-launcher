package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go-backend/internal/assetkind"
)

// Every version of a port, not only the newest one: players roll back when an update breaks their
// device, try a pre-release, or pick the "zm" build next to the "mp" one. The catalog stores a filename
// pattern per platform; older releases sometimes used other names, so a file the pattern misses is
// still matched by what it looks like (assetkind), flagged as `guessed`.
//
//	GET /api/catalog/items/{id}/versions   →  {id, repos, versions:[{tag, name, publishedAt, prerelease,
//	                                            latest, page, platforms:{android:{name,url,size,inner?}}, files:[…]}]}
//
// Cached per repository (versionsTTL); when GitHub refuses (rate limit) the last good answer is served.

const (
	versionsTTL      = time.Hour
	versionsPerRepo  = 30
	versionsHTMLTags = 8 // without the API (rate limited): releases read from the HTML pages
	versionsPeek     = 3 // zips of the newest release whose contents are listed (APK/EXE inside)
)

type VersionFile struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Size     int64  `json:"size,omitempty"`
	Platform string `json:"platform,omitempty"` // what the file looks like ("" = not a build: checksums, sources…)
	Inner    string `json:"inner,omitempty"`    // archive: the file inside that makes it a build (Game.apk)
	Guessed  bool   `json:"guessed,omitempty"`  // matched by its looks, not by the catalog's pattern
}

type Version struct {
	Repo        string                 `json:"repo"`
	Tag         string                 `json:"tag"`
	Name        string                 `json:"name,omitempty"`
	PublishedAt *time.Time             `json:"publishedAt,omitempty"`
	Prerelease  bool                   `json:"prerelease,omitempty"`
	Latest      bool                   `json:"latest,omitempty"` // the one the app installs by default
	Page        string                 `json:"page"`
	Platforms   map[string]VersionFile `json:"platforms"`
	Files       []VersionFile          `json:"files"`
}

type VersionsResponse struct {
	ID        string    `json:"id"`
	Repos     []string  `json:"repos"`
	Versions  []Version `json:"versions"`
	FetchedAt time.Time `json:"fetchedAt"`
	Stale     bool      `json:"stale,omitempty"` // GitHub refused: last good answer
	Error     string    `json:"error,omitempty"`
}

type repoReleases struct {
	at   time.Time
	rels []rawRelease
	err  error
}

type rawRelease struct {
	Tag         string
	Name        string
	PublishedAt *time.Time
	Prerelease  bool
	Page        string
	Assets      []VersionFile
}

type versionCache struct {
	mu    sync.Mutex
	repos map[string]*repoReleases
	locks map[string]*sync.Mutex
}

func (c *versionCache) lock(repo string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locks == nil {
		c.locks, c.repos = map[string]*sync.Mutex{}, map[string]*repoReleases{}
	}
	if c.locks[repo] == nil {
		c.locks[repo] = &sync.Mutex{}
	}
	return c.locks[repo]
}

// ErrNoVersions: the item has no release source we can list (a fixed URL, a store, a gitea host…).
var ErrNoVersions = errors.New("sem histórico de versões para este item")

// Versions lists the releases of an item, newest first.
func (s *Service) Versions(ctx context.Context, id string) (*VersionsResponse, error) {
	it := s.Catalog().Get(id)
	if it == nil {
		return nil, ErrNotFound
	}
	if it.Release == nil || it.Release.Provider != "github" || it.Release.Repo == "" {
		return nil, ErrNoVersions
	}
	// repositories and the platforms each one publishes
	repoPlatforms := map[string][]string{}
	var repos []string
	for _, p := range Platforms {
		if it.Release.Assets[p] == "" {
			continue
		}
		r := it.Release.RepoFor(p)
		if _, ok := repoPlatforms[r]; !ok {
			repos = append(repos, r)
		}
		repoPlatforms[r] = append(repoPlatforms[r], p)
	}
	if len(repos) == 0 {
		repos = []string{it.Release.Repo}
		repoPlatforms[it.Release.Repo] = it.SupportedOS
	}
	out := &VersionsResponse{ID: id, Repos: repos, Versions: []Version{}}
	latestTag := map[string]string{}
	s.mu.Lock()
	for _, p := range Platforms {
		if r := s.state.Resolved[resolvedKey(id, p)]; r != nil && r.Version != "" {
			latestTag[it.Release.RepoFor(p)] = r.Version
		}
	}
	s.mu.Unlock()

	for _, repo := range repos {
		rr := s.repoReleases(ctx, repo)
		if rr.err != nil {
			out.Error = rr.err.Error()
			if len(rr.rels) > 0 {
				out.Stale = true
			}
		}
		if out.FetchedAt.IsZero() || rr.at.Before(out.FetchedAt) {
			out.FetchedAt = rr.at
		}
		for i, rel := range rr.rels {
			v := Version{Repo: repo, Tag: rel.Tag, Name: rel.Name, PublishedAt: rel.PublishedAt, Prerelease: rel.Prerelease,
				Page: rel.Page, Files: rel.Assets, Platforms: map[string]VersionFile{}}
			if lt := latestTag[repo]; lt != "" {
				v.Latest = lt == rel.Tag
			} else {
				v.Latest = i == firstStable(rr.rels)
			}
			for _, p := range repoPlatforms[repo] {
				if f, ok := matchVersionFile(rel.Assets, it.Release.Assets[p], p); ok {
					v.Platforms[p] = f
				}
			}
			out.Versions = append(out.Versions, v)
		}
	}
	if len(repos) > 1 {
		sort.SliceStable(out.Versions, func(i, j int) bool {
			a, b := out.Versions[i].PublishedAt, out.Versions[j].PublishedAt
			return a != nil && (b == nil || a.After(*b))
		})
	}
	if len(out.Versions) == 0 && out.Error != "" {
		return out, errors.New(out.Error)
	}
	return out, nil
}

func firstStable(rels []rawRelease) int {
	for i, r := range rels {
		if !r.Prerelease {
			return i
		}
	}
	return -1
}

// matchVersionFile: the catalog's pattern first (the file the app installs); else the best file that
// looks like a build for the platform, including an archive whose contents were listed.
func matchVersionFile(files []VersionFile, pattern, platform string) (VersionFile, bool) {
	if pattern != "" {
		if re, err := regexp.Compile("(?i)" + pattern); err == nil {
			for _, f := range files {
				if !noiseRE.MatchString(f.Name) && re.MatchString(f.Name) {
					return f, true
				}
			}
		}
	}
	best, score, found := VersionFile{}, -1<<30, false
	for _, f := range files {
		sc := assetkind.Score(platform, f.Name)
		switch {
		case f.Platform == platform && f.Inner != "":
			sc = assetkind.Score(platform, f.Inner) - 1
		case f.Platform == platform:
		case platform == "windows" && f.Platform == "" && f.Inner == "" && assetkind.Platform(f.Name) == "?":
			sc -= 5 // a plain archive: the PC build when nothing says Windows
		default:
			continue
		}
		if !found || sc > score {
			best, score, found = f, sc, true
		}
	}
	best.Guessed = found
	return best, found
}

func (s *Service) repoReleases(ctx context.Context, repo string) repoReleases {
	l := s.versions.lock(repo)
	l.Lock()
	defer l.Unlock()
	s.versions.mu.Lock()
	cur := s.versions.repos[repo]
	s.versions.mu.Unlock()
	if cur != nil && time.Since(cur.at) < versionsTTL {
		return *cur
	}
	rels, err := s.fetchReleasesAPI(ctx, repo)
	if err != nil {
		var err2 error
		if rels, err2 = s.fetchReleasesHTML(ctx, repo); err2 != nil {
			err = fmt.Errorf("%v; html: %v", err, err2)
		} else {
			err = nil
		}
	}
	if err == nil && len(rels) > 0 {
		s.peekNewest(ctx, rels)
	}
	next := &repoReleases{at: time.Now(), rels: rels, err: err}
	if err != nil {
		if cur != nil && len(cur.rels) > 0 {
			next.rels, next.at = cur.rels, cur.at // keep serving the last good list
		}
		// retry sooner than the TTL: pretend it was fetched (TTL - 5 min) ago
		next.at = time.Now().Add(-versionsTTL + 5*time.Minute)
	}
	s.versions.mu.Lock()
	s.versions.repos[repo] = next
	s.versions.mu.Unlock()
	return *next
}

// classifyFiles fills Platform from the file name; a plain archive ("Game-v1.2.zip") stays "" until its
// contents are listed (peekNewest) or a Windows build is missing (matchVersionFile).
func classifyFiles(files []VersionFile) []VersionFile {
	for i := range files {
		if p := assetkind.Platform(files[i].Name); p != "?" {
			files[i].Platform = p
		}
	}
	return files
}

// peekNewest lists the zips of the newest release: "Game-v1.2.zip" may hold the APK or the EXE.
func (s *Service) peekNewest(ctx context.Context, rels []rawRelease) {
	n := 0
	for i := range rels[0].Assets {
		f := &rels[0].Assets[i]
		p := assetkind.Platform(f.Name)
		if !assetkind.IsZip(f.Name) || p == "" || p == "linux" || p == "macos" || n >= versionsPeek {
			continue
		}
		n++
		pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		files, err := assetkind.ListZip(pctx, s.client, f.URL, s.cfg.UserAgent, f.Size)
		cancel()
		if err != nil {
			continue
		}
		if in := assetkind.Inside(files); len(in) > 0 {
			f.Platform, f.Inner = in[0].Platform, in[0].File
		}
	}
}

func (s *Service) fetchReleasesAPI(ctx context.Context, repo string) ([]rawRelease, error) {
	u := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", s.cfg.GitHubAPI, repo, versionsPerRepo)
	req, err := s.newRequest(ctx, http.MethodGet, u)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if s.cfg.GitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.GitHubToken)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, fmt.Errorf("GitHub API %s", resp.Status)
	}
	var body []struct {
		TagName     string    `json:"tag_name"`
		Name        string    `json:"name"`
		HTMLURL     string    `json:"html_url"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&body); err != nil {
		return nil, err
	}
	var out []rawRelease
	for _, r := range body {
		if r.Draft || len(r.Assets) == 0 {
			continue
		}
		rel := rawRelease{Tag: r.TagName, Name: strings.TrimSpace(r.Name), Prerelease: r.Prerelease, Page: r.HTMLURL}
		if !r.PublishedAt.IsZero() {
			t := r.PublishedAt
			rel.PublishedAt = &t
		}
		for _, a := range r.Assets {
			rel.Assets = append(rel.Assets, VersionFile{Name: a.Name, URL: a.URL, Size: a.Size})
		}
		rel.Assets = classifyFiles(rel.Assets)
		out = append(out, rel)
	}
	return out, nil
}

var (
	htmlTagRE  = regexp.MustCompile(`/releases/tag/([^"?#/]+)"`)
	htmlPreRE  = regexp.MustCompile(`(?i)>\s*Pre-release\s*<`)
	htmlTimeRE = regexp.MustCompile(`<relative-time[^>]*datetime="([^"]+)"`)
)

// fetchReleasesHTML: the /releases page (no API quota) and the expanded assets of the first tags.
func (s *Service) fetchReleasesHTML(ctx context.Context, repo string) ([]rawRelease, error) {
	req, err := s.newRequest(ctx, http.MethodGet, fmt.Sprintf("%s/%s/releases", s.cfg.GitHubWeb, repo))
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub %s", resp.Status)
	}
	page := string(body)
	var tags []string
	seen := map[string]bool{}
	for _, m := range htmlTagRE.FindAllStringSubmatchIndex(page, -1) {
		tag, _ := url.PathUnescape(page[m[2]:m[3]])
		if seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
		if len(tags) >= versionsHTMLTags {
			break
		}
	}
	var out []rawRelease
	for i, tag := range tags {
		rel, err := s.fetchGitHubHTML(ctx, SourceRef{Provider: "github", Repo: repo, Tag: tag}, nil)
		if err != nil {
			continue
		}
		r := rawRelease{Tag: tag, Page: rel.ReleasePage}
		// the section of the page between this tag and the next one says pre-release and the date
		start := strings.Index(page, "/releases/tag/"+url.PathEscape(tag)+`"`)
		end := len(page)
		if i+1 < len(tags) {
			if e := strings.Index(page, "/releases/tag/"+url.PathEscape(tags[i+1])+`"`); e > start {
				end = e
			}
		}
		if start >= 0 && end > start {
			chunk := page[start:end]
			r.Prerelease = htmlPreRE.MatchString(chunk)
			if m := htmlTimeRE.FindStringSubmatch(chunk); m != nil {
				if t, err := time.Parse(time.RFC3339, m[1]); err == nil {
					r.PublishedAt = &t
				}
			}
		}
		for _, a := range rel.Assets {
			r.Assets = append(r.Assets, VersionFile{Name: a.Name, URL: a.URL, Size: a.Size})
		}
		r.Assets = classifyFiles(r.Assets)
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nenhuma release publicada em %s", repo)
	}
	return out, nil
}
