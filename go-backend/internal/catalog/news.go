package catalog

import "encoding/json"

// NewsItem is the summary of one catalog port used by "Novidades" (handlers.SyncCatalogNews).
type NewsItem struct {
	ID, Name, Game, Console, PortType, Repo, Cover string
	// Platforms that have a binary right now → its size in bytes (0 when unknown).
	Sizes map[string]int64
}

// NewsItems lists the catalog's ports with the platforms already resolved by the scraper.
func (s *Service) NewsItems() []NewsItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]NewsItem, 0, len(s.Catalog().Items))
	for _, it := range s.Catalog().Items {
		if it.Kind != "port" || it.AlternativeOf != "" {
			continue
		}
		var extra struct {
			PortType string `json:"portType"`
		}
		json.Unmarshal(it.Raw, &extra)
		n := NewsItem{ID: it.ID, Name: it.Name, Game: it.ProjectName, Console: it.Console, PortType: extra.PortType, Repo: it.GithubRepo,
			Sizes: map[string]int64{}}
		if n.Game == "" {
			n.Game = it.Name
		}
		live := s.liveLocked(it)
		for p, lp := range live.Platforms {
			n.Sizes[p] = lp.Size
		}
		for p, u := range it.DownloadURLs {
			if _, ok := n.Sizes[p]; !ok && u != "" {
				n.Sizes[p] = 0
			}
		}
		n.Cover = live.Images.Cover
		out = append(out, n)
	}
	return out
}
