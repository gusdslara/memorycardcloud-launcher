package handlers

// "Novidades": games/ports that just arrived in the catalog.
//
// Entries come from three places:
//   - the hunter bot (a candidate published by the superadmin, or automatically when the
//     superadmin turned on "publicar sozinho" in /admin → Caçador de ports);
//   - a player's community port approved in "Ports enviados";
//   - new ids in the official catalog (catalog.json) after a deploy (SyncCatalogNews).
//
// The app polls GET /api/news?since=<last id seen>, shows the unseen ones in a modal (cover,
// name, console, platforms, estimated size) and turns them into ONE system notification.
// The superadmin hides/edits entries and controls the bot in /admin.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/database"
	"go-backend/internal/catalog"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm/clause"
)

var newsPlatforms = []string{"windows", "linux", "macos", "android", "ios"}

// ---- hunter / news settings (superadmin) ----------------------------------------------------

// HunterSettings is what the superadmin controls in /admin → Caçador de ports.
type HunterSettings struct {
	// Scheduled hunts on/off and how often (hours, 1–168).
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"intervalHours"`
	// Publish candidates found by a scheduled hunt without waiting for the superadmin, when
	// they have at least AutoMinStars stars and a binary for one of AutoPlatforms (empty = any).
	AutoPublish   bool     `json:"autoPublish"`
	AutoMinStars  int      `json:"autoMinStars"`
	AutoPlatforms []string `json:"autoPlatforms"`
	// New entries are public right away (false: they wait hidden until the superadmin shows them).
	NewsEnabled bool `json:"newsEnabled"`
	// Announce ports that a deploy added to the official catalog.
	NewsFromCatalog bool `json:"newsFromCatalog"`

	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

const hunterSettingsKey = "hunter"

func defaultHunterSettings() HunterSettings {
	// AutoPublish ligado por padrão: sem ele o hunter só guarda candidatos e "Novidades" (GET /api/news,
	// notificação de jogos novos no app) fica vazio até alguém aprovar à mão no /admin.
	s := HunterSettings{Enabled: true, IntervalHours: 12, AutoPublish: true, AutoMinStars: 15, AutoPlatforms: []string{"android", "windows", "linux", "macos"},
		NewsEnabled: true, NewsFromCatalog: true}
	if strings.EqualFold(os.Getenv("PORT_HUNT"), "false") {
		s.Enabled = false
	}
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("PORT_HUNT_INTERVAL"))); err == nil && d >= time.Hour {
		s.IntervalHours = int(d.Hours())
	}
	return s
}

func (s *HunterSettings) normalize() {
	if s.IntervalHours < 1 {
		s.IntervalHours = 1
	}
	if s.IntervalHours > 168 {
		s.IntervalHours = 168
	}
	if s.AutoMinStars < 0 {
		s.AutoMinStars = 0
	}
	var plats []string
	seen := map[string]bool{}
	for _, p := range s.AutoPlatforms {
		p = strings.ToLower(strings.TrimSpace(p))
		for _, ok := range newsPlatforms {
			if p == ok && !seen[p] {
				seen[p] = true
				plats = append(plats, p)
			}
		}
	}
	s.AutoPlatforms = plats
}

var hunterSettingsCache struct {
	sync.Mutex
	v      *HunterSettings
	loaded time.Time
}

// loadHunterSettings reads the saved settings (defaults from the env when never saved).
func loadHunterSettings() HunterSettings {
	hunterSettingsCache.Lock()
	defer hunterSettingsCache.Unlock()
	if hunterSettingsCache.v != nil && time.Since(hunterSettingsCache.loaded) < time.Minute {
		return *hunterSettingsCache.v
	}
	s := defaultHunterSettings()
	if database.DB != nil {
		var row models.BotSetting
		if database.DB.Where("key = ?", hunterSettingsKey).Limit(1).Find(&row).RowsAffected > 0 {
			json.Unmarshal([]byte(row.Value), &s)
			t := row.UpdatedAt
			s.UpdatedAt = &t
		}
	}
	s.normalize()
	hunterSettingsCache.v, hunterSettingsCache.loaded = &s, time.Now()
	return s
}

func saveHunterSettings(s HunterSettings) error {
	s.normalize()
	s.UpdatedAt = nil
	b, _ := json.Marshal(s)
	err := database.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).
		Create(&models.BotSetting{Key: hunterSettingsKey, Value: string(b), UpdatedAt: time.Now()}).Error
	hunterSettingsCache.Lock()
	hunterSettingsCache.v = nil
	hunterSettingsCache.Unlock()
	return err
}

// AdminHuntSettings: GET /api/admin/hunt/settings
func AdminHuntSettings(c *fiber.Ctx) error {
	return c.JSON(loadHunterSettings())
}

// AdminUpdateHuntSettings: PUT /api/admin/hunt/settings (whole object)
func AdminUpdateHuntSettings(c *fiber.Ctx) error {
	var s HunterSettings
	if err := json.Unmarshal(c.Body(), &s); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
	}
	if err := saveHunterSettings(s); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar"})
	}
	huntWake() // a new interval or "ligado" takes effect now, not after the old wait
	return c.JSON(loadHunterSettings())
}

// ---- automatic publishing --------------------------------------------------------------------

// huntAutoPublishable says whether a candidate passes the superadmin's automatic publishing rules.
func huntAutoPublishable(cand *models.PortCandidate, s HunterSettings) bool {
	if cand.Status != models.PortCandidateNew || cand.Stars < s.AutoMinStars || cand.Platforms == "" || strings.TrimSpace(cand.Game) == "" {
		return false
	}
	if len(s.AutoPlatforms) == 0 {
		return true
	}
	for _, p := range strings.Split(cand.Platforms, ",") {
		for _, want := range s.AutoPlatforms {
			if strings.TrimSpace(p) == want {
				return true
			}
		}
	}
	return false
}

// huntAutoPublish publishes the candidates a scheduled hunt checked (including existing projects that gained a build since `since`).
func huntAutoPublish(ctx context.Context, since time.Time) int {
	s := loadHunterSettings()
	if !s.AutoPublish || database.DB == nil {
		return 0
	}
	var admin models.User
	if database.DB.Where("is_admin = ?", true).Order("id").First(&admin).Error != nil {
		log.Println("[hunt] publicação automática: nenhum superadmin para assinar")
		return 0
	}
	var cands []models.PortCandidate
	database.DB.Where("status = ? AND checked_at >= ?", models.PortCandidateNew, since).Order("stars DESC").Find(&cands)
	n := 0
	for i := range cands {
		if ctx.Err() != nil {
			break
		}
		cand := &cands[i]
		portHunter.count(func(st *huntStatus) { st.Phase = "publish"; st.Done = i; st.Total = len(cands); st.Current = cand.Repo })
		if !huntAutoPublishable(cand, s) {
			continue
		}
		var assets map[string]huntAsset
		if err := json.Unmarshal([]byte(cand.Assets), &assets); err != nil || len(assets) == 0 {
			continue
		}
		if apk := assets["android"]; strings.HasSuffix(strings.ToLower(apk.Name), ".apk") {
			check, cancel := context.WithTimeout(ctx, 45*time.Second)
			err := catalog.CheckPortDownload(check, "android", apk.URL)
			cancel()
			if err != nil {
				portHunter.count(func(st *huntStatus) { st.Errors++ })
				portHunter.logf("%s: APK em análise: %v", cand.Repo, err)
				continue
			}
		}
		if _, err := huntSendCandidate(cand, huntSendOpts{Approve: true}, &admin); err != nil {
			portHunter.logf("publicação automática pulou %s: %s", cand.Repo, err.msg)
			continue
		}
		portHunter.logf("publicado sozinho: %s ★%d [%s] %s", cand.Repo, cand.Stars, cand.Platforms, cand.Game)
		n++
	}
	return n
}

// ---- recording -------------------------------------------------------------------------------

// newsFromPayload describes a community port that was just published.
func newsFromPayload(p *PortSubmissionPayload, source string, subID *uint, cand *models.PortCandidate) models.CatalogNews {
	n := models.CatalogNews{PortID: p.ID, Name: p.Name, Game: p.ProjectName, Console: p.Console, PortType: p.PortType,
		Repo: p.GithubRepo, CoverURL: p.CoverURL, Source: source, SubmissionID: subID}
	var plats []string
	for _, plat := range p.SupportedOS {
		if (p.Release != nil && p.Release.Assets[plat] != "") || p.DownloadURLs[plat] != "" {
			plats = append(plats, plat)
		}
	}
	n.Platforms = strings.Join(plats, ",")
	if cand != nil {
		n.Stars = cand.Stars
		var assets map[string]huntAsset
		json.Unmarshal([]byte(cand.Assets), &assets)
		sizes := map[string]int64{}
		for plat, a := range assets {
			if a.Size > 0 {
				sizes[plat] = a.Size
			}
		}
		if len(sizes) > 0 {
			b, _ := json.Marshal(sizes)
			n.PortSizes = string(b)
		}
	}
	return n
}

// recordNews adds (or refreshes) the entry of a port. A port published again keeps its date, so
// nobody gets notified twice for the same game.
func recordNews(n models.CatalogNews) {
	if database.DB == nil || n.PortID == "" {
		return
	}
	var old models.CatalogNews
	if database.DB.Where("port_id = ?", n.PortID).Limit(1).Find(&old).RowsAffected > 0 {
		n.ID, n.CreatedAt, n.Hidden = old.ID, old.CreatedAt, false
		if n.CoverURL == "" {
			n.CoverURL = old.CoverURL
		}
		if n.PortSizes == "" {
			n.PortSizes = old.PortSizes
		}
		if n.Stars == 0 {
			n.Stars = old.Stars
		}
		database.DB.Save(&n)
		return
	}
	n.Hidden = !loadHunterSettings().NewsEnabled
	if err := database.DB.Create(&n).Error; err != nil {
		log.Printf("[news] não gravou %s: %v", n.PortID, err)
	}
}

// hideNewsForSubmission removes an unpublished community port from "Novidades".
func hideNewsForSubmission(subID uint) {
	if database.DB != nil {
		database.DB.Model(&models.CatalogNews{}).Where("submission_id = ?", subID).Update("hidden", true)
	}
}

// CatalogPortInfo is what SyncCatalogNews needs from an official catalog port.
type CatalogPortInfo struct {
	ID, Name, Game, Console, PortType, Repo, Cover string
	Sizes                                          map[string]int64 // platform → bytes (only platforms with a binary)
}

// SyncCatalogNews announces the official catalog ports this server has never seen. On the very
// first run it only remembers them all (otherwise every port would be "new").
func SyncCatalogNews(items []CatalogPortInfo) int {
	if database.DB == nil || len(items) == 0 {
		return 0
	}
	var seen []models.CatalogSeen
	database.DB.Find(&seen)
	known := make(map[string]bool, len(seen))
	for _, s := range seen {
		known[s.PortID] = true
	}
	first := len(seen) == 0
	announce := loadHunterSettings().NewsFromCatalog && !first
	var fresh []models.CatalogSeen
	n := 0
	for _, it := range items {
		if it.ID == "" || known[it.ID] {
			continue
		}
		// a port whose release the scraper has not resolved yet waits for the next sync
		if !first && len(it.Sizes) == 0 {
			continue
		}
		fresh = append(fresh, models.CatalogSeen{PortID: it.ID, CreatedAt: time.Now()})
		if !announce {
			continue
		}
		e := models.CatalogNews{PortID: it.ID, Name: it.Name, Game: it.Game, Console: it.Console, PortType: it.PortType,
			Repo: it.Repo, CoverURL: it.Cover, Source: models.NewsSourceCatalog}
		var plats []string
		sizes := map[string]int64{}
		for _, p := range newsPlatforms {
			if sz, ok := it.Sizes[p]; ok {
				plats = append(plats, p)
				if sz > 0 {
					sizes[p] = sz
				}
			}
		}
		e.Platforms = strings.Join(plats, ",")
		if len(sizes) > 0 {
			b, _ := json.Marshal(sizes)
			e.PortSizes = string(b)
		}
		recordNews(e)
		n++
	}
	if len(fresh) > 0 {
		database.DB.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(fresh, 500)
	}
	if first {
		log.Printf("[news] primeira execução: %d ports do catálogo marcados como já vistos", len(fresh))
	} else if n > 0 {
		log.Printf("[news] %d ports novos do catálogo em Novidades", n)
	}
	return n
}

// ---- HTTP --------------------------------------------------------------------------------------

type newsView struct {
	models.CatalogNews
	Platforms []string         `json:"platforms"`
	PortSizes map[string]int64 `json:"portSizes"`
	// Ready-made notification text, for clients that do not format the entry themselves (the
	// native Android updater gl-updater reads title/body of each item of this feed with the app closed).
	Title string `json:"title"`
	Body  string `json:"body"`
}

var newsPlatformLabel = map[string]string{"windows": "Windows", "linux": "Linux", "macos": "macOS", "android": "Android", "ios": "iOS"}

// newsText is the notification of one entry, in the app's words (src/lib/services/newsFormat.ts).
// `platform` is the platform the feed was asked for ("" = any).
func newsText(n models.CatalogNews, platforms []string, platform string) (title, body string) {
	game := strings.TrimSpace(n.Game)
	if game == "" {
		game = strings.TrimSpace(n.Name)
	}
	if label := newsPlatformLabel[platform]; label != "" {
		title = "Jogo novo para " + label + ": " + game
	} else {
		title = "Jogo novo: " + game
	}
	if c := strings.TrimSpace(n.Console); c != "" && c != "Outros" {
		body = "Port de " + c
	} else {
		body = "Port nativo"
	}
	if platform == "" && len(platforms) > 0 {
		labels := make([]string, 0, len(platforms))
		for _, p := range platforms {
			if l := newsPlatformLabel[p]; l != "" {
				labels = append(labels, l)
			}
		}
		if len(labels) > 0 {
			body += " · " + strings.Join(labels, ", ")
		}
	}
	return title, body
}

func newsViewOf(n models.CatalogNews, platform string) newsView {
	v := newsView{CatalogNews: n, Platforms: []string{}, PortSizes: map[string]int64{}}
	for _, p := range strings.Split(n.Platforms, ",") {
		if p = strings.TrimSpace(p); p != "" {
			v.Platforms = append(v.Platforms, p)
		}
	}
	json.Unmarshal([]byte(n.PortSizes), &v.PortSizes)
	v.Title, v.Body = newsText(n, v.Platforms, platform)
	return v
}

// GetNews: GET /api/news?since=<id>&platform=android&limit=50
// Public entries newer than `since` (last 90 days), newest first. `latestId` lets a fresh install
// start from "now" without notifying the whole history.
func GetNews(c *fiber.Ctx) error {
	since, _ := strconv.Atoi(c.Query("since"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := database.DB.Model(&models.CatalogNews{}).Where("hidden = ? AND created_at >= ?", false, time.Now().AddDate(0, 0, -90))
	if since > 0 {
		q = q.Where("id > ?", since)
	}
	platform := strings.ToLower(strings.TrimSpace(c.Query("platform")))
	if platform != "" {
		q = q.Where("platforms LIKE ?", "%"+platform+"%")
	}
	var rows []models.CatalogNews
	q.Order("id DESC").Limit(limit).Find(&rows)
	var latest models.CatalogNews
	database.DB.Model(&models.CatalogNews{}).Where("hidden = ?", false).Order("id DESC").Select("id").Limit(1).Find(&latest)
	items := make([]newsView, 0, len(rows))
	for _, r := range rows {
		items = append(items, newsViewOf(r, platform))
	}
	c.Set("Cache-Control", "public, max-age=60")
	return c.JSON(fiber.Map{"items": items, "latestId": latest.ID})
}

// AdminListNews: GET /api/admin/news?q=&source=&hidden=1&page=1&size=50
func AdminListNews(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	q := database.DB.Model(&models.CatalogNews{})
	if s := strings.TrimSpace(c.Query("q")); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(game) LIKE ? OR LOWER(repo) LIKE ? OR LOWER(port_id) LIKE ?", like, like, like, like)
	}
	if s := c.Query("source"); s != "" {
		q = q.Where("source = ?", s)
	}
	switch c.Query("hidden") {
	case "1":
		q = q.Where("hidden = ?", true)
	case "0":
		q = q.Where("hidden = ?", false)
	}
	var total int64
	q.Count(&total)
	var rows []models.CatalogNews
	q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
	items := make([]newsView, 0, len(rows))
	for _, r := range rows {
		items = append(items, newsViewOf(r, ""))
	}
	counts := map[string]int64{}
	type row struct {
		Source string
		N      int64
	}
	var bySource []row
	database.DB.Model(&models.CatalogNews{}).Select("source, COUNT(*) AS n").Where("hidden = ?", false).Group("source").Scan(&bySource)
	for _, r := range bySource {
		counts[r.Source] = r.N
	}
	var week int64
	database.DB.Model(&models.CatalogNews{}).Where("hidden = ? AND created_at >= ?", false, time.Now().AddDate(0, 0, -7)).Count(&week)
	return c.JSON(fiber.Map{"items": items, "total": total, "page": page, "size": size, "bySource": counts, "lastWeek": week})
}

// AdminUpdateNews: PATCH /api/admin/news/:id {hidden?, name?, game?, coverUrl?}
func AdminUpdateNews(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	var n models.CatalogNews
	if database.DB.First(&n, id).Error != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Novidade não encontrada"})
	}
	var body struct {
		Hidden   *bool   `json:"hidden"`
		Name     *string `json:"name"`
		Game     *string `json:"game"`
		CoverURL *string `json:"coverUrl"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
	}
	if body.Hidden != nil {
		n.Hidden = *body.Hidden
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		n.Name = truncateRunes(strings.TrimSpace(*body.Name), 160)
	}
	if body.Game != nil && strings.TrimSpace(*body.Game) != "" {
		n.Game = truncateRunes(strings.TrimSpace(*body.Game), 160)
	}
	if body.CoverURL != nil {
		u := strings.TrimSpace(*body.CoverURL)
		if u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "/") {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "A capa precisa ser um endereço https://", "field": "coverUrl"})
		}
		n.CoverURL = truncateRunes(u, 500)
	}
	if err := database.DB.Save(&n).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar"})
	}
	return c.JSON(newsViewOf(n, ""))
}

// AdminDeleteNews: DELETE /api/admin/news/:id (the port stays in the catalog; it just leaves Novidades)
func AdminDeleteNews(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	if err := database.DB.Delete(&models.CatalogNews{}, id).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao apagar"})
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// MountNews registers the public feed and the superadmin routes.
func MountNews(app *fiber.App, admin fiber.Router) {
	app.Get("/api/news", GetNews)
	admin.Get("/news", AdminListNews)
	admin.Patch("/news/:id", AdminUpdateNews)
	admin.Delete("/news/:id", AdminDeleteNews)
	admin.Get("/hunt/settings", AdminHuntSettings)
	admin.Put("/hunt/settings", AdminUpdateHuntSettings)
}
