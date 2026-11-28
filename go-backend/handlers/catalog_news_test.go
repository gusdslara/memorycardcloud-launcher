package handlers

import (
	"reflect"
	"testing"

	"go-backend/models"
)

func TestHunterSettingsNormalize(t *testing.T) {
	s := HunterSettings{IntervalHours: 0, AutoMinStars: -3, AutoPlatforms: []string{" Android", "windows", "android", "switch", ""}}
	s.normalize()
	if s.IntervalHours != 1 {
		t.Fatalf("interval = %d, want 1", s.IntervalHours)
	}
	if s.AutoMinStars != 0 {
		t.Fatalf("min stars = %d, want 0", s.AutoMinStars)
	}
	if want := []string{"android", "windows"}; !reflect.DeepEqual(s.AutoPlatforms, want) {
		t.Fatalf("platforms = %v, want %v", s.AutoPlatforms, want)
	}
	s.IntervalHours = 1000
	s.normalize()
	if s.IntervalHours != 168 {
		t.Fatalf("interval = %d, want 168", s.IntervalHours)
	}
}

func TestHuntAutoPublishable(t *testing.T) {
	s := HunterSettings{AutoPublish: true, AutoMinStars: 15, AutoPlatforms: []string{"android"}}
	base := models.PortCandidate{Status: models.PortCandidateNew, Stars: 20, Platforms: "android,windows", Game: "Frostpunk"}
	cases := []struct {
		name string
		edit func(*models.PortCandidate)
		want bool
	}{
		{"passes", func(*models.PortCandidate) {}, true},
		{"few stars", func(c *models.PortCandidate) { c.Stars = 3 }, false},
		{"no binary for the wanted platform", func(c *models.PortCandidate) { c.Platforms = "windows" }, false},
		{"no binary at all", func(c *models.PortCandidate) { c.Platforms = "" }, false},
		{"already handled", func(c *models.PortCandidate) { c.Status = models.PortCandidateDismissed }, false},
		{"no game name", func(c *models.PortCandidate) { c.Game = " " }, false},
	}
	for _, tc := range cases {
		c := base
		tc.edit(&c)
		if got := huntAutoPublishable(&c, s); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// no platform rule: any binary is enough
	s.AutoPlatforms = nil
	c := base
	c.Platforms = "linux"
	if !huntAutoPublishable(&c, s) {
		t.Error("any platform: want true")
	}
}

func TestNewsFromPayload(t *testing.T) {
	p := &PortSubmissionPayload{ID: "frostpunk-x", Name: "Frostpunk (x)", ProjectName: "Frostpunk", Console: "PC / Retro", PortType: "recomp",
		GithubRepo: "x/frostpunk", SupportedOS: []string{"android", "windows"},
		Release: &portSubRelease{Provider: "github", Repo: "x/frostpunk", Assets: map[string]string{"android": "^f\\.apk$"}}}
	cand := &models.PortCandidate{Stars: 42, Assets: `{"android":{"name":"f.apk","url":"u","size":123456}}`}
	n := newsFromPayload(p, models.NewsSourceHunter, nil, cand)
	if n.Platforms != "android" {
		t.Fatalf("platforms = %q, want only the ones with a binary", n.Platforms)
	}
	if n.Stars != 42 || n.Source != models.NewsSourceHunter || n.Game != "Frostpunk" {
		t.Fatalf("unexpected entry %+v", n)
	}
	v := newsViewOf(n)
	if v.PortSizes["android"] != 123456 || !reflect.DeepEqual(v.Platforms, []string{"android"}) {
		t.Fatalf("view = %+v", v)
	}
}
