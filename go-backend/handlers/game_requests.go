package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"go-backend/database"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Game requests ("pedidos de jogos"): players ask for a port of a specific game, others vote, and the
// port hunter bot (port_hunter.go) searches GitHub for the most wanted ones by itself. The superadmin
// follows the hunts live on the admin page, can hunt one right away, and answers each request.
//
//	GET    /api/game-requests?status=active|all|<status>&platform=&q=   public list, most voted first
//	POST   /api/game-requests            anyone: {game, platform?, console?, note?, website(honeypot)}
//	POST   /api/game-requests/:id/vote   anyone, once per account/address
//	GET    /api/admin/game-requests?status=
//	PATCH  /api/admin/game-requests/:id  {status?, portId?, reply?, game?, platform?, console?}
//	POST   /api/admin/game-requests/:id/hunt
//	DELETE /api/admin/game-requests/:id
//
// Asking needs no account (like comments): honeypot, no links in the note, the comment rate limits
// per address, and one vote per account or address.

const (
	gameReqMaxGame  = 120
	gameReqMaxNote  = 500
	gameReqListMax  = 200
	gameReqRehunt   = 72 * time.Hour // a request with nothing found is searched again after this
	gameReqTick     = 20 * time.Minute
	gameReqFirstRun = 2 * time.Minute
)

var gameReqStatuses = map[string]bool{
	models.GameRequestOpen: true, models.GameRequestSearching: true, models.GameRequestFound: true,
	models.GameRequestNotFound: true, models.GameRequestDone: true, models.GameRequestRejected: true,
}

// gameReqKey: "Dark Souls II" and "dark souls 2" are the same request (per platform).
func gameReqKey(game, platform string) string {
	return strings.Join(huntTokens(game), " ") + "|" + platform
}

type gameReqView struct {
	models.GameRequest
	Voted bool `json:"voted,omitempty"`
}

func gameReqVoter(c *fiber.Ctx) (string, *models.User, error) {
	user, err := commentUser(c)
	if err != nil {
		return "", nil, err
	}
	if user != nil {
		return "u:" + strconv.FormatUint(uint64(user.ID), 10), user, nil
	}
	if h := commentIPHash(reviewClientIP(c)); h != "" {
		return "ip:" + h, nil, nil
	}
	return "", nil, errors.New("sem endereço")
}

// GetGameRequests: GET /api/game-requests (public)
func GetGameRequests(c *fiber.Ctx) error {
	q := database.DB.Model(&models.GameRequest{})
	switch st := c.Query("status", "active"); st {
	case "all":
	case "active":
		q = q.Where("status <> ?", models.GameRequestRejected)
	default:
		if !gameReqStatuses[st] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Status inválido"})
		}
		q = q.Where("status = ?", st)
	}
	if p := strings.ToLower(c.Query("platform")); p != "" {
		if !reviewPlatforms[p] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Plataforma inválida"})
		}
		q = q.Where("platform = ?", p)
	}
	if s := strings.ToLower(strings.TrimSpace(c.Query("q"))); s != "" {
		q = q.Where("LOWER(game) LIKE ?", "%"+strings.NewReplacer("%", "", "_", "").Replace(s)+"%")
	}
	limit := c.QueryInt("limit", 100)
	if limit < 1 || limit > gameReqListMax {
		limit = 100
	}
	var rows []models.GameRequest
	if err := q.Order("votes DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao listar pedidos"})
	}
	voted := map[uint]bool{}
	if voter, _, err := gameReqVoter(c); err == nil && len(rows) > 0 {
		ids := make([]uint, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		var mine []uint
		database.DB.Model(&models.GameRequestVote{}).Where("voter = ? AND request_id IN ?", voter, ids).Pluck("request_id", &mine)
		for _, id := range mine {
			voted[id] = true
		}
	}
	items := make([]gameReqView, len(rows))
	for i, r := range rows {
		items[i] = gameReqView{GameRequest: r, Voted: voted[r.ID]}
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"items": items})
}

type gameReqInput struct {
	Game     string `json:"game"`
	Platform string `json:"platform"`
	Console  string `json:"console"`
	Note     string `json:"note"`
	Website  string `json:"website"` // honeypot: people never see it, bots fill it
}

func (in *gameReqInput) normalize() string {
	in.Game = huntFields(in.Game)
	in.Note = strings.TrimSpace(in.Note)
	in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
	switch {
	case len([]rune(in.Game)) < 2:
		return "Diga o nome do jogo."
	case len([]rune(in.Game)) > gameReqMaxGame:
		return "Nome do jogo longo demais."
	case len(huntTokens(in.Game)) == 0:
		return "Nome do jogo inválido."
	case in.Platform != "" && !reviewPlatforms[in.Platform]:
		return "Plataforma inválida."
	case in.Console != "" && !portSubConsoles[in.Console]:
		return "Console inválido."
	case len([]rune(in.Note)) > gameReqMaxNote:
		return "Observação longa demais (máximo 500 caracteres)."
	case commentLinkRE.MatchString(in.Note) || commentLinkRE.MatchString(in.Game):
		return "Sem links no pedido, por favor: diga o nome do jogo e o sistema."
	}
	return ""
}

// CreateGameRequest: POST /api/game-requests. Same game + platform as an existing request = a vote.
func CreateGameRequest(c *fiber.Ctx) error {
	var in gameReqInput
	if err := json.Unmarshal(c.Body(), &in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
	}
	if in.Website != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Pedido recusado."})
	}
	if msg := in.normalize(); msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": msg})
	}
	voter, user, err := gameReqVoter(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Sessão inválida: entre de novo ou peça sem conta."})
	}
	if msg := allowComment("req:"+voter, time.Now()); msg != "" {
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"message": strings.Replace(msg, "comentar", "pedir", 1)})
	}
	key := gameReqKey(in.Game, in.Platform)
	var req models.GameRequest
	created := false
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("request_key = ?", key).First(&req).Error; err == nil {
			return gameReqAddVote(tx, &req, voter)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		req = models.GameRequest{RequestKey: key, Game: in.Game, Platform: in.Platform, Console: in.Console,
			Note: in.Note, Votes: 1, Status: models.GameRequestOpen}
		if user != nil {
			req.UserID = &user.ID
		}
		if err := tx.Create(&req).Error; err != nil {
			return err
		}
		created = true
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.GameRequestVote{RequestID: req.ID, Voter: voter}).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar o pedido"})
	}
	status := fiber.StatusOK
	if created {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(fiber.Map{"request": gameReqView{GameRequest: req, Voted: true}, "created": created})
}

// gameReqAddVote counts one vote per voter (a second one is a no-op).
func gameReqAddVote(tx *gorm.DB, req *models.GameRequest, voter string) error {
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.GameRequestVote{RequestID: req.ID, Voter: voter})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil
	}
	if err := tx.Model(req).UpdateColumn("votes", gorm.Expr("votes + 1")).Error; err != nil {
		return err
	}
	req.Votes++
	// someone else wants it too: a request the bot gave up on goes back to the queue
	if req.Status == models.GameRequestNotFound {
		req.Status = models.GameRequestOpen
		tx.Model(req).UpdateColumn("status", req.Status)
	}
	return nil
}

// VoteGameRequest: POST /api/game-requests/:id/vote
func VoteGameRequest(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	voter, _, err := gameReqVoter(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Sessão inválida"})
	}
	var req models.GameRequest
	if err := database.DB.First(&req, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Pedido não encontrado"})
	}
	if req.Status == models.GameRequestRejected {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": "Este pedido foi encerrado."})
	}
	if err := database.DB.Transaction(func(tx *gorm.DB) error { return gameReqAddVote(tx, &req, voter) }); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao votar"})
	}
	return c.JSON(gameReqView{GameRequest: req, Voted: true})
}

// ---- superadmin ------------------------------------------------------------------------------

// MountGameRequests registers the public and the superadmin routes.
func MountGameRequests(app fiber.Router, admin fiber.Router) {
	app.Get("/api/game-requests", GetGameRequests)
	app.Post("/api/game-requests", CreateGameRequest)
	app.Post("/api/game-requests/:id/vote", VoteGameRequest)
	admin.Get("/game-requests", AdminGameRequests)
	admin.Patch("/game-requests/:id", AdminUpdateGameRequest)
	admin.Post("/game-requests/:id/hunt", AdminHuntGameRequest)
	admin.Delete("/game-requests/:id", AdminDeleteGameRequest)
}

// AdminGameRequests: GET /api/admin/game-requests?status=
func AdminGameRequests(c *fiber.Ctx) error {
	q := database.DB.Model(&models.GameRequest{})
	if st := c.Query("status"); st != "" && st != "all" {
		if st == "active" {
			q = q.Where("status NOT IN ?", []string{models.GameRequestDone, models.GameRequestRejected})
		} else {
			q = q.Where("status = ?", st)
		}
	}
	var rows []models.GameRequest
	if err := q.Order("votes DESC, id DESC").Limit(500).Find(&rows).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao listar pedidos"})
	}
	counts := map[string]int64{}
	var agg []struct {
		Status string
		N      int64
	}
	database.DB.Model(&models.GameRequest{}).Select("status, COUNT(*) AS n").Group("status").Scan(&agg)
	for _, r := range agg {
		counts[r.Status] = r.N
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"items": rows, "counts": counts})
}

func gameReqLoad(c *fiber.Ctx) (*models.GameRequest, error) {
	id, err := c.ParamsInt("id")
	if err != nil || id <= 0 {
		return nil, c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	var req models.GameRequest
	if err := database.DB.First(&req, id).Error; err != nil {
		return nil, c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Pedido não encontrado"})
	}
	return &req, nil
}

// AdminUpdateGameRequest: PATCH /api/admin/game-requests/:id
func AdminUpdateGameRequest(c *fiber.Ctx) error {
	req, err := gameReqLoad(c)
	if req == nil {
		return err
	}
	var body struct {
		Status   *string `json:"status"`
		PortID   *string `json:"portId"`
		Reply    *string `json:"reply"`
		Game     *string `json:"game"`
		Platform *string `json:"platform"`
		Console  *string `json:"console"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "JSON inválido"})
	}
	if body.Status != nil {
		if !gameReqStatuses[*body.Status] {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Status inválido"})
		}
		req.Status = *body.Status
	}
	if body.PortID != nil {
		id := strings.TrimSpace(*body.PortID)
		if id != "" && !isCommentablePort(id) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Port \"" + id + "\" não existe no catálogo", "field": "portId"})
		}
		req.PortID = id
		if id != "" && body.Status == nil {
			req.Status = models.GameRequestDone
		}
	}
	if body.Reply != nil {
		req.Reply = truncateRunes(strings.TrimSpace(*body.Reply), 300)
	}
	if body.Game != nil || body.Platform != nil || body.Console != nil {
		in := gameReqInput{Game: req.Game, Platform: req.Platform, Console: req.Console}
		if body.Game != nil {
			in.Game = *body.Game
		}
		if body.Platform != nil {
			in.Platform = *body.Platform
		}
		if body.Console != nil {
			in.Console = *body.Console
		}
		if msg := in.normalize(); msg != "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": msg})
		}
		key := gameReqKey(in.Game, in.Platform)
		var clash int64
		database.DB.Model(&models.GameRequest{}).Where("request_key = ? AND id <> ?", key, req.ID).Count(&clash)
		if clash > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": "Já existe um pedido para este jogo e sistema."})
		}
		req.Game, req.Platform, req.Console, req.RequestKey = in.Game, in.Platform, in.Console, key
	}
	if err := database.DB.Save(req).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar"})
	}
	return c.JSON(req)
}

// AdminHuntGameRequest: POST /api/admin/game-requests/:id/hunt (runs the hunter for this game now)
func AdminHuntGameRequest(c *fiber.Ctx) error {
	req, err := gameReqLoad(c)
	if req == nil {
		return err
	}
	switch err := portHunter.start(gameReqHunt(req), "pedido"); {
	case errors.Is(err, errHuntBusy):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": err.Error() + ": espere terminar ou pare a busca atual."})
	case err != nil:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
	}
	database.DB.Model(req).UpdateColumn("status", models.GameRequestSearching)
	req.Status = models.GameRequestSearching
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"request": req, "status": portHunter.status()})
}

// AdminDeleteGameRequest: DELETE /api/admin/game-requests/:id
func AdminDeleteGameRequest(c *fiber.Ctx) error {
	req, err := gameReqLoad(c)
	if req == nil {
		return err
	}
	database.DB.Where("request_id = ?", req.ID).Delete(&models.GameRequestVote{})
	if err := database.DB.Delete(req).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao remover"})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ---- the hunter and the requests --------------------------------------------------------------

// gameReqHunt: the hunt for one request. Any release counts (an early build is what people want to
// know about) and no "recent" limit: an old port nobody listed is still an answer.
func gameReqHunt(req *models.GameRequest) HuntRequest {
	return HuntRequest{Game: req.Game, Platform: req.Platform, Console: req.Console, RequestID: req.ID}
}

// gameReqHuntDone records what a hunt for a request left. Called by the hunter when the run ends.
func gameReqHuntDone(id uint, st huntStatus, runErr error) {
	if id == 0 || database.DB == nil {
		return
	}
	var req models.GameRequest
	if database.DB.First(&req, id).Error != nil {
		return
	}
	now := time.Now()
	req.HuntedAt = &now
	req.HuntCount++
	req.Candidates = st.Found + st.Known
	if portID := gameReqCatalogAnswer(&req, st.CatalogHits); portID != "" && req.Candidates == 0 &&
		req.Status != models.GameRequestDone && req.Status != models.GameRequestRejected {
		// the game is already in our catalog for the system asked: point the players to it
		req.Status, req.PortID = models.GameRequestDone, portID
		if req.Reply == "" {
			req.Reply = "Já está no catálogo."
		}
	}
	if req.Status == models.GameRequestSearching || req.Status == models.GameRequestOpen || req.Status == models.GameRequestNotFound {
		switch {
		case runErr != nil && req.Candidates == 0:
			req.Status = models.GameRequestOpen // try again on the next tick
		case req.Candidates > 0:
			req.Status = models.GameRequestFound
		default:
			req.Status = models.GameRequestNotFound
		}
	}
	database.DB.Save(&req)
}

// gameReqCatalogAnswer: the first catalog port the hunt ran into that runs on the requested system.
func gameReqCatalogAnswer(req *models.GameRequest, hits []string) string {
	cat, err := reviewCatalog()
	if err != nil || cat == nil {
		return ""
	}
	for _, id := range hits {
		it := cat.Get(id)
		if it == nil {
			continue
		}
		if req.Platform == "" {
			return id
		}
		for _, os := range it.SupportedOS {
			if os == req.Platform {
				return id
			}
		}
	}
	return ""
}

// nextGameRequest: the most voted request the bot should look for now (never searched, or searched
// without results more than gameReqRehunt ago).
func nextGameRequest(now time.Time) *models.GameRequest {
	var req models.GameRequest
	err := database.DB.Where("(status = ? AND hunted_at IS NULL) OR (status IN ? AND hunted_at < ?)",
		models.GameRequestOpen, []string{models.GameRequestOpen, models.GameRequestNotFound}, now.Add(-gameReqRehunt)).
		Order("votes DESC, id ASC").First(&req).Error
	if err != nil {
		return nil
	}
	return &req
}

// StartGameRequestHunter hunts the most wanted requests one at a time, whenever the hunter is idle.
// PORT_HUNT=false turns it off together with the scheduled preset hunts.
func StartGameRequestHunter(ctx context.Context) {
	if database.DB != nil { // a restart in the middle of a hunt
		database.DB.Model(&models.GameRequest{}).Where("status = ?", models.GameRequestSearching).Update("status", models.GameRequestOpen)
	}
	if strings.EqualFold(os.Getenv("PORT_HUNT"), "false") {
		return
	}
	go func() {
		wait := gameReqFirstRun
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = gameReqTick
			if portHunter.status().Running {
				continue
			}
			req := nextGameRequest(time.Now())
			if req == nil {
				continue
			}
			if err := portHunter.start(gameReqHunt(req), "pedido"); err != nil {
				log.Printf("[hunt] pedido %d (%s): %v", req.ID, req.Game, err)
				continue
			}
			database.DB.Model(req).UpdateColumn("status", models.GameRequestSearching)
		}
	}()
}
