package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go-backend/database"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

// Open comments of catalog ports: our own discussion area, for everyone.
//
//	GET    /api/comments?port=<id>&limit=50&offset=0   public: newest threads first, replies inside
//	POST   /api/comments                               anyone: {port, body, parentId?, nickname?, platform?, hardware?}
//	DELETE /api/comments/:id                           the author (account) or the superadmin
//	GET    /api/admin/comments?limit=100&offset=0&q=   superadmin: newest of every port (moderation)
//
// Reviews ("avaliações") stay one per account and feed the "runs well" numbers; comments are free
// conversation (tips, settings, questions) and need no account. Because of that the door is guarded:
// a hidden honeypot field, no links from visitors, one comment per 20 s and 15 per hour per address,
// and the superadmin removes anything from the site.

const (
	commentMaxBody     = 1500
	commentMinBody     = 2
	commentMaxNick     = 30
	commentListDefault = 50
	commentListMax     = 200
	commentGap         = 20 * time.Second
	commentsPerHour    = 15
)

var (
	commentLinkRE = regexp.MustCompile(`(?i)https?://|www\.[a-z0-9-]+\.[a-z]{2,}`)
	commentNickRE = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{1,29}$`)
)

var commentLimiter = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

// allowComment returns "" when the address may post now, else a pt-BR message.
func allowComment(key string, now time.Time) string {
	if key == "" {
		return ""
	}
	commentLimiter.Lock()
	defer commentLimiter.Unlock()
	cutoff := now.Add(-time.Hour)
	kept := commentLimiter.hits[key][:0]
	for _, t := range commentLimiter.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	commentLimiter.hits[key] = kept
	if n := len(kept); n > 0 && now.Sub(kept[n-1]) < commentGap {
		return "Espere alguns segundos antes de comentar de novo."
	}
	if len(kept) >= commentsPerHour {
		return "Muitos comentários em pouco tempo. Tente de novo mais tarde."
	}
	commentLimiter.hits[key] = append(kept, now)
	if len(commentLimiter.hits) > 50000 {
		for k, v := range commentLimiter.hits {
			if len(v) == 0 || v[len(v)-1].Before(cutoff) {
				delete(commentLimiter.hits, k)
			}
		}
	}
	return ""
}

func commentIPHash(ip string) string {
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(os.Getenv("JWT_SECRET") + "|comment|" + ip))
	return hex.EncodeToString(sum[:16])
}

var errCommentBadToken = errors.New("invalid token")

// commentUser returns the signed-in user when the request carries a token (nil, nil for visitors).
func commentUser(c *fiber.Ctx) (*models.User, error) {
	raw := strings.TrimSpace(c.Get("Authorization"))
	if raw == "" {
		return nil, nil
	}
	raw = strings.TrimPrefix(raw, "Bearer ")
	tok, err := jwt.Parse(raw, func(*jwt.Token) (interface{}, error) { return []byte(os.Getenv("JWT_SECRET")), nil })
	if err != nil || !tok.Valid {
		return nil, errCommentBadToken
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errCommentBadToken
	}
	var user models.User
	if err := database.DB.First(&user, claims["sub"]).Error; err != nil {
		return nil, errCommentBadToken
	}
	return &user, nil
}

// isCommentablePort: a port of the catalog or an approved community port.
func isCommentablePort(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	if isReviewablePort(id) {
		return true
	}
	var n int64
	database.DB.Model(&models.PortSubmission{}).Where("status = ? AND port_id = ?", models.PortSubmissionApproved, id).Count(&n)
	return n > 0
}

type commentView struct {
	models.PortComment
	Mine    bool          `json:"mine,omitempty"`
	Replies []commentView `json:"replies,omitempty"`
}

// GetComments: GET /api/comments?port=<id> (public). Threads newest first; replies oldest first.
func GetComments(c *fiber.Ctx) error {
	portID := strings.TrimSpace(c.Query("port"))
	if !isCommentablePort(portID) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Port não encontrado no catálogo"})
	}
	limit := c.QueryInt("limit", commentListDefault)
	if limit < 1 || limit > commentListMax {
		limit = commentListDefault
	}
	offset := c.QueryInt("offset", 0)
	if offset < 0 {
		offset = 0
	}
	var total, threads int64
	database.DB.Model(&models.PortComment{}).Where("port_id = ?", portID).Count(&total)
	database.DB.Model(&models.PortComment{}).Where("port_id = ? AND parent_id IS NULL", portID).Count(&threads)
	var roots []models.PortComment
	if err := database.DB.Where("port_id = ? AND parent_id IS NULL", portID).Order("created_at DESC, id DESC").
		Limit(limit).Offset(offset).Find(&roots).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao carregar comentários"})
	}
	ids := make([]uint, len(roots))
	for i, r := range roots {
		ids[i] = r.ID
	}
	var replies []models.PortComment
	if len(ids) > 0 {
		database.DB.Where("parent_id IN ?", ids).Order("created_at ASC, id ASC").Find(&replies)
	}
	var me uint
	if u, err := commentUser(c); err == nil && u != nil {
		me = u.ID
	}
	mine := func(m models.PortComment) bool { return me != 0 && m.UserID != nil && *m.UserID == me }
	byParent := map[uint][]commentView{}
	for _, r := range replies {
		byParent[*r.ParentID] = append(byParent[*r.ParentID], commentView{PortComment: r, Mine: mine(r)})
	}
	items := make([]commentView, len(roots))
	for i, r := range roots {
		items[i] = commentView{PortComment: r, Mine: mine(r), Replies: byParent[r.ID]}
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(fiber.Map{"port": portID, "total": total, "threads": threads, "items": items})
}

type commentInput struct {
	Port     string `json:"port"`
	Body     string `json:"body"`
	ParentID *uint  `json:"parentId"`
	Nickname string `json:"nickname"`
	Platform string `json:"platform"`
	Hardware string `json:"hardware"`
	Website  string `json:"website"` // honeypot: people never see this field
}

// CreateComment: POST /api/comments (anyone).
func CreateComment(c *fiber.Ctx) error {
	var in commentInput
	if len(c.Body()) > 16<<10 {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{"message": "Comentário grande demais"})
	}
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Dados inválidos"})
	}
	if strings.TrimSpace(in.Website) != "" {
		// a bot filled the hidden field: pretend it worked
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": 0})
	}
	user, err := commentUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Sessão expirada. Entre de novo ou comente como visitante."})
	}
	if user != nil && user.Disabled {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"message": "Conta suspensa"})
	}
	in.Port = strings.TrimSpace(in.Port)
	in.Body = strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	in.Nickname = strings.Join(strings.Fields(in.Nickname), " ")
	in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
	in.Hardware = strings.Join(strings.Fields(in.Hardware), " ")
	switch n := utf8.RuneCountInString(in.Body); {
	case !isCommentablePort(in.Port):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Port não encontrado no catálogo"})
	case n < commentMinBody:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Escreva o comentário", "field": "body"})
	case n > commentMaxBody:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Comentário: no máximo 1500 caracteres", "field": "body"})
	case in.Platform != "" && !reviewPlatforms[in.Platform]:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Plataforma inválida", "field": "platform"})
	case utf8.RuneCountInString(in.Hardware) > 120:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Aparelho: no máximo 120 caracteres", "field": "hardware"})
	}
	m := models.PortComment{PortID: in.Port, Body: in.Body, Platform: in.Platform, Hardware: in.Hardware}
	if user != nil {
		id := user.ID
		m.UserID, m.Author, m.Admin = &id, reviewAuthorName(user.Name), user.IsAdmin
	} else {
		if !commentNickRE.MatchString(in.Nickname) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Escolha um apelido de 2 a 30 letras ou números", "field": "nickname"})
		}
		if commentLinkRE.MatchString(in.Body) || commentLinkRE.MatchString(in.Hardware) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Visitantes não podem colocar links. Entre na sua conta para postar links.", "field": "body"})
		}
		m.Author, m.Guest = in.Nickname, true
	}
	if in.ParentID != nil {
		var parent models.PortComment
		if database.DB.First(&parent, *in.ParentID).Error != nil || parent.PortID != in.Port {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "O comentário respondido não existe mais"})
		}
		pid := parent.ID
		if parent.ParentID != nil { // one level: a reply to a reply joins the same thread
			pid = *parent.ParentID
		}
		m.ParentID = &pid
	}
	ip := reviewClientIP(c)
	m.IPHash = commentIPHash(ip)
	if user == nil || !user.IsAdmin {
		key := m.IPHash
		if user != nil {
			key = "u" + strconv.FormatUint(uint64(user.ID), 10)
		}
		if msg := allowComment(key, time.Now()); msg != "" {
			c.Set(fiber.HeaderRetryAfter, "30")
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"message": msg})
		}
		// the same text twice in a row on the same port is a double click or a bot
		var dup int64
		database.DB.Model(&models.PortComment{}).Where("port_id = ? AND ip_hash = ? AND body = ? AND created_at > ?",
			in.Port, m.IPHash, in.Body, time.Now().Add(-24*time.Hour)).Count(&dup)
		if dup > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"message": "Você já enviou este comentário."})
		}
	}
	if err := database.DB.Create(&m).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao salvar o comentário"})
	}
	return c.Status(fiber.StatusCreated).JSON(commentView{PortComment: m, Mine: user != nil})
}

// DeleteComment: DELETE /api/comments/:id (auth). The author or the superadmin. Replies go with it.
func DeleteComment(c *fiber.Ctx) error {
	user, err := reviewUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Faça login"})
	}
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ID inválido"})
	}
	var m models.PortComment
	if r := database.DB.Limit(1).Find(&m, id); r.Error != nil || r.RowsAffected == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Comentário não encontrado"})
	}
	if !(m.UserID != nil && *m.UserID == user.ID) && !user.IsAdmin {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"message": "Você só pode apagar os seus comentários"})
	}
	if err := database.DB.Where("id = ? OR parent_id = ?", m.ID, m.ID).Delete(&models.PortComment{}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao apagar o comentário"})
	}
	return c.JSON(fiber.Map{"ok": true, "id": m.ID})
}

// AdminListComments: GET /api/admin/comments?limit=100&offset=0&q=texto (newest first, every port).
func AdminListComments(c *fiber.Ctx) error {
	limit := c.QueryInt("limit", 100)
	if limit < 1 || limit > 500 {
		limit = 100
	}
	offset := c.QueryInt("offset", 0)
	if offset < 0 {
		offset = 0
	}
	q := database.DB.Model(&models.PortComment{})
	if s := strings.ToLower(strings.TrimSpace(c.Query("q"))); s != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(s) + "%"
		q = q.Where("LOWER(body) LIKE ? OR LOWER(author) LIKE ? OR port_id LIKE ?", like, like, like)
	}
	var total int64
	q.Count(&total)
	type row struct {
		models.PortComment
		Sender string `json:"sender"` // short hash of the address: spot one visitor posting a lot
	}
	var list []models.PortComment
	if err := q.Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Erro ao listar comentários"})
	}
	items := make([]row, len(list))
	for i, m := range list {
		s := m.IPHash
		if len(s) > 8 {
			s = s[:8]
		}
		items[i] = row{PortComment: m, Sender: s}
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(fiber.Map{"items": items, "total": total})
}
