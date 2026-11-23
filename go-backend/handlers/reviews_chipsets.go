package handlers

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go-backend/database"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
)

// Chipsets of player reviews.
//
// A review carries a free-text hardware line ("Android 15 · Snapdragon 8 Gen 3 · Adreno 750 · 12 GB",
// "AYN Thor", "Galaxy S24 Ultra"…). On phones what decides whether a port runs is the SoC, so these
// endpoints group the reports by chipset family and show where reports are still missing:
//
//	GET /api/reviews/chipsets?port=<id>[&platform=android]   reports of one port per chipset
//	GET /api/reviews/coverage[?platform=android]             every port × chipset, with the gaps
//
// Nothing is stored: the chipset is derived from the hardware text when asked (works for imported
// reports too) and the coverage answer is cached for 5 minutes.

// Chipset is one SoC family.
type Chipset struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Vendor string `json:"vendor"` // qualcomm | mediatek | samsung | google | apple | other
	// Key chipsets are the ones we want at least one report of for every mobile port.
	Key bool `json:"key"`
}

type chipsetRule struct {
	re *regexp.Regexp
	id string
}

var chipsets = []Chipset{
	{"sd-8-elite-gen5", "Snapdragon 8 Elite Gen 5", "qualcomm", true},
	{"sd-8-elite", "Snapdragon 8 Elite", "qualcomm", true},
	{"sd-8-gen3", "Snapdragon 8 Gen 3", "qualcomm", true},
	{"sd-8s-gen3", "Snapdragon 8s Gen 3 / 8s Gen 4", "qualcomm", false},
	{"sd-8-gen2", "Snapdragon 8 Gen 2", "qualcomm", true},
	{"sd-8-gen1", "Snapdragon 8 Gen 1 / 8+ Gen 1", "qualcomm", true},
	{"sd-g3x", "Snapdragon G3x / G3 (portáteis)", "qualcomm", false},
	{"sd-888", "Snapdragon 888", "qualcomm", false},
	{"sd-865", "Snapdragon 865 / 870", "qualcomm", true},
	{"sd-855", "Snapdragon 855 / 860", "qualcomm", false},
	{"sd-845", "Snapdragon 845", "qualcomm", false},
	{"sd-7", "Snapdragon série 7", "qualcomm", true},
	{"sd-6", "Snapdragon série 6 / 4", "qualcomm", false},
	{"dimensity-9000", "Dimensity 9000 a 9500", "mediatek", true},
	{"dimensity-8000", "Dimensity 8000 a 8400", "mediatek", true},
	{"dimensity-7000", "Dimensity 6000 / 7000", "mediatek", false},
	{"dimensity-1000", "Dimensity 700 a 1300", "mediatek", false},
	{"helio", "Helio (G99, G88…)", "mediatek", true},
	{"exynos-2400", "Exynos 2400 / 2500", "samsung", true},
	{"exynos-2200", "Exynos 2100 / 2200", "samsung", false},
	{"exynos", "Exynos (outros)", "samsung", false},
	{"tensor", "Google Tensor (G1 a G5)", "google", true},
	{"unisoc", "Unisoc (T606, T820…)", "other", false},
	{"kirin", "Kirin", "other", false},
	{"apple-a", "Apple A (iPhone / iPad)", "apple", true},
	{"apple-m", "Apple M (iPad)", "apple", false},
}

var chipsetByID = func() map[string]Chipset {
	m := map[string]Chipset{}
	for _, c := range chipsets {
		m[c.ID] = c
	}
	return m
}()

func cr(pattern, id string) chipsetRule {
	return chipsetRule{regexp.MustCompile(`(?i)` + pattern), id}
}

// Most specific first: SoC names and part numbers, then GPUs, then well-known devices.
var chipsetRules = []chipsetRule{
	cr(`8 ?elite ?gen ?5|sm8850`, "sd-8-elite-gen5"),
	cr(`8 ?elite|sm8750`, "sd-8-elite"),
	cr(`8s ?gen ?[34]|sm8635|sm8735`, "sd-8s-gen3"),
	cr(`8 ?gen ?3|sm8650`, "sd-8-gen3"),
	cr(`8 ?gen ?2|sm8550`, "sd-8-gen2"),
	cr(`8 ?\+? ?gen ?1|sm8450|sm8475`, "sd-8-gen1"),
	cr(`\bg3x?\b ?gen|snapdragon g[123]|\bg3x\b`, "sd-g3x"),
	cr(`snapdragon ?888|\bsd ?888|sm8350`, "sd-888"),
	cr(`snapdragon ?8(65|70)|\bsd ?8(65|70)|sm8250`, "sd-865"),
	cr(`snapdragon ?8(55|60)|\bsd ?8(55|60)|sm8150`, "sd-855"),
	cr(`snapdragon ?845|\bsd ?845|sdm845`, "sd-845"),
	cr(`7\+? ?gen ?\d|7s ?gen ?\d|snapdragon ?7\d\d|\bsd ?7\d\dg?\b|sm7\d{3}`, "sd-7"),
	cr(`6s? ?gen ?\d|4s? ?gen ?\d|snapdragon ?[46]\d\d|\bsd ?[46]\d\d\b|sm[46]\d{3}`, "sd-6"),
	cr(`dimensity ?9\d{3}|mt69[89]\d`, "dimensity-9000"),
	cr(`dimensity ?8\d{3}|mt689\d`, "dimensity-8000"),
	cr(`dimensity ?[67]\d{3}|mt68[3-8]\d`, "dimensity-7000"),
	cr(`dimensity ?(1[0-3]|[7-9])\d{2}\b`, "dimensity-1000"),
	cr(`helio|mt67\d\d`, "helio"),
	cr(`exynos ?2[45]00|xclipse ?9[45]0`, "exynos-2400"),
	cr(`exynos ?2[12]00|xclipse ?920`, "exynos-2200"),
	cr(`exynos`, "exynos"),
	cr(`tensor`, "tensor"),
	cr(`unisoc|spreadtrum|\bt(606|612|616|618|620|760|820)\b`, "unisoc"),
	cr(`kirin`, "kirin"),
	cr(`apple m\d|\bm[1-5]\b.*ipad|ipad.*\bm[1-5]\b`, "apple-m"),
	cr(`\ba1\d ?(pro|bionic)?\b|bionic|iphone|ipad`, "apple-a"),
	// GPUs (a report often names only the GPU)
	cr(`adreno ?840`, "sd-8-elite-gen5"),
	cr(`adreno ?830`, "sd-8-elite"),
	cr(`adreno ?750`, "sd-8-gen3"),
	cr(`adreno ?740`, "sd-8-gen2"),
	cr(`adreno ?730`, "sd-8-gen1"),
	cr(`adreno ?a?32`, "sd-g3x"),
	cr(`adreno ?660`, "sd-888"),
	cr(`adreno ?650`, "sd-865"),
	cr(`adreno ?640`, "sd-855"),
	cr(`adreno ?630`, "sd-845"),
	cr(`adreno ?7[012]\d`, "sd-7"),
	cr(`adreno ?6[0-2]\d`, "sd-6"),
	cr(`immortalis-?g(720|925)|mali-?g(720|925)`, "dimensity-9000"),
	cr(`immortalis-?g715|mali-?g(615|715)`, "dimensity-8000"),
	// Devices
	cr(`odin ?3|red ?magic ?1[01]|rog phone 9|galaxy s25|oneplus 13\b|xiaomi 15|poco f7 (pro|ultra)|ayaneo pocket (s2|evo 2)`, "sd-8-elite"),
	cr(`galaxy s24 ultra|red ?magic 9|rog phone 8|oneplus 12\b|xiaomi 14\b|poco f6 pro|ayaneo pocket s\b`, "sd-8-gen3"),
	cr(`ayn thor|odin ?2|retroid pocket 6|\brp6\b|galaxy s23|oneplus 11\b|xiaomi 13\b|red ?magic 8|legion y700 2024|ayaneo pocket (evo|ace|ds)`, "sd-8-gen2"),
	cr(`galaxy s22|oneplus 10|xiaomi 12\b|poco f4 gt|poco f5 pro|legion y700 2023|rog phone 6`, "sd-8-gen1"),
	cr(`poco f6\b`, "sd-8s-gen3"),
	cr(`retroid pocket (5|mini|flip ?2)|\brp5\b|poco f[34]\b|poco x3 pro`, "sd-865"),
	cr(`poco f5\b|poco x[67]\b|nothing phone`, "sd-7"),
	cr(`pixel ?([6-9]|10)`, "tensor"),
	cr(`poco x6 pro|poco x7 pro`, "dimensity-8000"),
	cr(`retroid pocket 4|\brp4\b`, "dimensity-1000"),
	cr(`anbernic|rg ?(405|406|505|556|476)`, "unisoc"),
}

// DetectChipset returns the chipset family a hardware description belongs to ("" = unknown).
func DetectChipset(hardware string) string {
	if strings.TrimSpace(hardware) == "" {
		return ""
	}
	for _, r := range chipsetRules {
		if r.re.MatchString(hardware) {
			return r.id
		}
	}
	return ""
}

// ChipsetStats are the reports of one port on one chipset.
type ChipsetStats struct {
	Chipset string   `json:"chipset"` // id ("" = not identified)
	Total   int      `json:"total"`
	Runs    int      `json:"runs"`
	Issues  int      `json:"issues"`
	Broken  int      `json:"broken"`
	AvgFPS  *float64 `json:"avgFps"`
	Verdict string   `json:"verdict"` // runs | issues | broken: what most reports say

	fpsSum int64
	fpsN   int
}

func (s *ChipsetStats) add(verdict string, fps *int) {
	s.Total++
	switch verdict {
	case "runs":
		s.Runs++
	case "issues":
		s.Issues++
	case "broken":
		s.Broken++
	}
	if fps != nil {
		s.fpsSum += int64(*fps)
		s.fpsN++
	}
}

func (s *ChipsetStats) finish() {
	if s.fpsN > 0 {
		v := roundTo(float64(s.fpsSum)/float64(s.fpsN), 1)
		s.AvgFPS = &v
	}
	switch {
	case s.Runs >= s.Issues && s.Runs >= s.Broken && s.Runs > 0:
		s.Verdict = "runs"
	case s.Issues >= s.Broken && s.Issues > 0:
		s.Verdict = "issues"
	case s.Broken > 0:
		s.Verdict = "broken"
	}
}

type chipsetRow struct {
	PortID   string
	Platform string
	Hardware string
	Verdict  string
	FPS      *int `gorm:"column:fps"`
}

func mobilePlatform(p string) bool { return p == "android" || p == "ios" }

// GetReviewChipsets: GET /api/reviews/chipsets?port=<id>[&platform=android] (public).
// Without platform it covers the mobile reports (android + ios).
func GetReviewChipsets(c *fiber.Ctx) error {
	portID := strings.TrimSpace(c.Query("port"))
	if portID == "" || !isReviewablePort(portID) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Port não encontrado no catálogo"})
	}
	platform := strings.ToLower(strings.TrimSpace(c.Query("platform")))
	if platform != "" && !mobilePlatform(platform) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Chipsets só existem para android e ios"})
	}
	q := database.DB.Model(&models.PortReview{}).Select("port_id, platform, hardware, verdict, fps").
		Where("port_id = ? AND hidden = ?", portID, false)
	if platform != "" {
		q = q.Where("platform = ?", platform)
	} else {
		q = q.Where("platform IN ?", []string{"android", "ios"})
	}
	var rows []chipsetRow
	if err := q.Scan(&rows).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao carregar avaliações"})
	}
	by := map[string]*ChipsetStats{}
	for _, r := range rows {
		id := DetectChipset(r.Hardware)
		if by[id] == nil {
			by[id] = &ChipsetStats{Chipset: id}
		}
		by[id].add(r.Verdict, r.FPS)
	}
	items := make([]*ChipsetStats, 0, len(by))
	for _, s := range by {
		s.finish()
		items = append(items, s)
	}
	sort.Slice(items, func(i, j int) bool {
		if (items[i].Chipset == "") != (items[j].Chipset == "") {
			return items[j].Chipset == "" // unknown last
		}
		if items[i].Total != items[j].Total {
			return items[i].Total > items[j].Total
		}
		return items[i].Chipset < items[j].Chipset
	})
	missing := []string{}
	if cat, err := reviewCatalog(); err == nil && cat != nil {
		if it := cat.Get(portID); it != nil {
			for _, ch := range chipsets {
				if !ch.Key || by[ch.ID] != nil {
					continue
				}
				apple := ch.Vendor == "apple"
				for _, os := range it.SupportedOS {
					if (os == "ios" && apple) || (os == "android" && !apple) {
						if platform == "" || platform == os {
							missing = append(missing, ch.ID)
						}
						break
					}
				}
			}
		}
	}
	c.Set(fiber.HeaderCacheControl, "public, max-age=120")
	return c.JSON(fiber.Map{"port": portID, "platform": platform, "items": items, "missing": missing, "chipsets": chipsets})
}

type coveragePort struct {
	ID       string                   `json:"id"`
	Name     string                   `json:"name"`
	Game     string                   `json:"game,omitempty"`
	Console  string                   `json:"console,omitempty"`
	Total    int                      `json:"total"`   // mobile reports
	Unknown  int                      `json:"unknown"` // reports whose hardware names no chipset
	Chipsets map[string]*ChipsetStats `json:"chipsets"`
	Missing  []string                 `json:"missing"` // key chipsets with no report
}

type coverageChipset struct {
	Chipset
	Reports int `json:"reports"`
	Ports   int `json:"ports"` // ports with at least one report on it
}

var reviewCoverageCache = struct {
	sync.Mutex
	at   map[string]time.Time
	body map[string][]byte
}{at: map[string]time.Time{}, body: map[string][]byte{}}

const reviewCoverageTTL = 5 * time.Minute

func invalidateReviewCoverage() {
	reviewCoverageCache.Lock()
	reviewCoverageCache.body = map[string][]byte{}
	reviewCoverageCache.Unlock()
}

// GetReviewCoverage: GET /api/reviews/coverage[?platform=android|ios] (public, default android).
// Every catalog port that has a build for the platform, the chipsets that already reported and the
// key chipsets nobody tested yet. Ports with no report at all come first in "ports" when sorted by
// "missing" on the client; here they are sorted by fewest reports, then name.
func GetReviewCoverage(c *fiber.Ctx) error {
	platform := strings.ToLower(strings.TrimSpace(c.Query("platform", "android")))
	if !mobilePlatform(platform) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Use platform=android ou platform=ios"})
	}
	reviewCoverageCache.Lock()
	if b := reviewCoverageCache.body[platform]; b != nil && time.Since(reviewCoverageCache.at[platform]) < reviewCoverageTTL {
		reviewCoverageCache.Unlock()
		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
		c.Set(fiber.HeaderCacheControl, "public, max-age=300")
		return c.Send(b)
	}
	reviewCoverageCache.Unlock()

	cat, err := reviewCatalog()
	if err != nil || cat == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"message": "Catálogo indisponível"})
	}
	var rows []chipsetRow
	if err := database.DB.Model(&models.PortReview{}).Select("port_id, platform, hardware, verdict, fps").
		Where("platform = ? AND hidden = ?", platform, false).Scan(&rows).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao carregar avaliações"})
	}
	byPort := map[string]*coveragePort{}
	ports := []*coveragePort{}
	for _, it := range cat.Items {
		if it.Kind != "port" {
			continue
		}
		has := false
		for _, os := range it.SupportedOS {
			if os == platform {
				has = true
			}
		}
		if !has {
			continue
		}
		p := &coveragePort{ID: it.ID, Name: it.Name, Game: it.ProjectName, Console: it.Console, Chipsets: map[string]*ChipsetStats{}}
		byPort[it.ID] = p
		ports = append(ports, p)
	}
	totals := map[string]*coverageChipset{}
	for _, ch := range chipsets {
		totals[ch.ID] = &coverageChipset{Chipset: ch}
	}
	reports, unknown := 0, 0
	for _, r := range rows {
		p := byPort[r.PortID]
		if p == nil {
			continue
		}
		reports++
		p.Total++
		id := DetectChipset(r.Hardware)
		if id == "" {
			p.Unknown++
			unknown++
			continue
		}
		if p.Chipsets[id] == nil {
			p.Chipsets[id] = &ChipsetStats{Chipset: id}
			totals[id].Ports++
		}
		p.Chipsets[id].add(r.Verdict, r.FPS)
		totals[id].Reports++
	}
	withReports := 0
	for _, p := range ports {
		if p.Total > 0 {
			withReports++
		}
		p.Missing = []string{}
		for _, ch := range chipsets {
			if ch.Key && (ch.Vendor == "apple") == (platform == "ios") && p.Chipsets[ch.ID] == nil {
				p.Missing = append(p.Missing, ch.ID)
			}
		}
		for _, s := range p.Chipsets {
			s.finish()
		}
	}
	sort.SliceStable(ports, func(i, j int) bool {
		if ports[i].Total != ports[j].Total {
			return ports[i].Total < ports[j].Total
		}
		return strings.ToLower(ports[i].Name) < strings.ToLower(ports[j].Name)
	})
	list := []*coverageChipset{}
	for _, ch := range chipsets {
		if (ch.Vendor == "apple") == (platform == "ios") {
			list = append(list, totals[ch.ID])
		}
	}
	body, err := json.Marshal(fiber.Map{
		"platform": platform,
		"chipsets": list,
		"ports":    ports,
		"totals": fiber.Map{"ports": len(ports), "withReports": withReports, "withoutReports": len(ports) - withReports,
			"reports": reports, "unknownChipset": unknown},
		"generatedAt": time.Now().UTC(),
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao montar a cobertura"})
	}
	reviewCoverageCache.Lock()
	reviewCoverageCache.body[platform], reviewCoverageCache.at[platform] = body, time.Now()
	reviewCoverageCache.Unlock()
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	c.Set(fiber.HeaderCacheControl, "public, max-age=300")
	return c.Send(body)
}
