package catalog

import (
	"encoding/json"
	"net/url"
	"strings"
)

const communityPrefix = "community~"

func communityItems(payloads []string, official *Catalog) []*Item {
	var items []*Item
	for _, raw := range payloads {
		var it Item
		if json.Unmarshal([]byte(raw), &it) != nil || it.ID == "" || official.Get(it.ID) != nil {
			continue
		}
		if it.Release != nil && it.Release.Provider != "github" {
			it.Release = nil
		}
		for platform, u := range it.DownloadURLs {
			parsed, err := url.Parse(u)
			if err != nil || !publicDownloadURL(parsed) {
				delete(it.DownloadURLs, platform)
			}
		}
		it.ID, it.Kind = communityPrefix+it.ID, "port"
		items = append(items, &it)
	}
	return items
}

func (s *Service) updateCommunity() error {
	if s.cfg.ApprovedPorts == nil {
		return nil
	}
	rows, err := s.cfg.ApprovedPorts()
	if err != nil {
		return err
	}
	items := communityItems(rows, s.Catalog())
	s.mu.Lock()
	defer s.mu.Unlock()
	current := map[string]bool{}
	for _, it := range items {
		for _, platform := range it.SupportedOS {
			if it.DownloadURLs[platform] != "" || (it.Release != nil && it.Release.Assets[platform] != "") {
				current[resolvedKey(it.ID, platform)] = true
			}
		}
	}
	for key := range s.state.Resolved {
		if strings.HasPrefix(key, communityPrefix) && !current[key] {
			delete(s.state.Resolved, key)
		}
	}
	ids := map[string]bool{}
	for _, it := range items {
		ids[it.ID] = true
	}
	for key, st := range s.state.Images {
		if strings.HasPrefix(key, communityPrefix) && !ids[st.ItemID] {
			delete(s.state.Images, key)
		}
	}
	s.community = items
	return nil
}
