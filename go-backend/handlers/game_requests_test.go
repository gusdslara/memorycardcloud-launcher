package handlers

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go-backend/database"
	"go-backend/models"
)

func TestGameRequestsAskVoteAndHunt(t *testing.T) {
	app, user, other, admin := setupPortSubTest(t)
	if err := database.DB.AutoMigrate(&models.GameRequest{}, &models.GameRequestVote{}, &models.PortComment{}); err != nil {
		t.Fatal(err)
	}
	commentLimiter.Lock()
	commentLimiter.hits = map[string][]time.Time{}
	commentLimiter.Unlock()
	g := app.Group("/api/admin", AuthMiddleware(), AdminMiddleware)
	MountGameRequests(app, g)
	tok := func(u uint) string { return createRomTestToken(u) }

	// a visitor asks; links and the honeypot are refused
	if r := doJSON(t, app, "POST", "/api/game-requests", "", map[string]any{"game": "Dark Souls II", "platform": "android", "note": "veja https://x.y"}); r.Status != 400 {
		t.Fatalf("link in note: %d %s", r.Status, r.Body)
	}
	if r := doJSON(t, app, "POST", "/api/game-requests", "", map[string]any{"game": "Dark Souls II", "website": "spam"}); r.Status != 400 {
		t.Fatalf("honeypot: %d", r.Status)
	}
	r := doJSON(t, app, "POST", "/api/game-requests", tok(user.ID), map[string]any{"game": "Dark Souls II", "platform": "android", "console": "Xbox 360"})
	if r.Status != 201 {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	var created struct {
		Request gameReqView `json:"request"`
	}
	json.Unmarshal(r.Body, &created)
	id := created.Request.ID

	// "dark souls 2" on Android is the same request: a vote, not a new row; the same account votes once
	r = doJSON(t, app, "POST", "/api/game-requests", tok(other.ID), map[string]any{"game": "dark souls 2", "platform": "android"})
	if r.Status != 200 {
		t.Fatalf("same game should be a vote: %d %s", r.Status, r.Body)
	}
	doJSON(t, app, "POST", "/api/game-requests/"+uintToStr(id)+"/vote", tok(other.ID), nil)
	doJSON(t, app, "POST", "/api/game-requests/"+uintToStr(id)+"/vote", tok(user.ID), nil)
	// another system is another request (and the same person asking twice in 20 s is slowed down)
	if r := doJSON(t, app, "POST", "/api/game-requests", tok(user.ID), map[string]any{"game": "Dark Souls II", "platform": "windows"}); r.Status != 429 {
		t.Fatalf("rate limit: %d", r.Status)
	}
	commentLimiter.Lock()
	commentLimiter.hits = map[string][]time.Time{}
	commentLimiter.Unlock()
	if r := doJSON(t, app, "POST", "/api/game-requests", tok(user.ID), map[string]any{"game": "Dark Souls II", "platform": "windows"}); r.Status != 201 {
		t.Fatalf("other platform: %d", r.Status)
	}

	var list struct {
		Items []gameReqView `json:"items"`
	}
	r = doJSON(t, app, "GET", "/api/game-requests", tok(other.ID), nil)
	json.Unmarshal(r.Body, &list)
	if len(list.Items) != 2 || list.Items[0].ID != id || list.Items[0].Votes != 2 || !list.Items[0].Voted {
		t.Fatalf("list: %s", r.Body)
	}

	// the bot picks the most voted request; a hunt that finds candidates marks it "found"
	if next := nextGameRequest(time.Now()); next == nil || next.ID != id {
		t.Fatalf("next: %+v", next)
	}
	gameReqHuntDone(id, huntStatus{Found: 2, Known: 1}, nil)
	var req models.GameRequest
	database.DB.First(&req, id)
	if req.Status != models.GameRequestFound || req.Candidates != 3 || req.HuntCount != 1 || req.HuntedAt == nil {
		t.Fatalf("after hunt: %+v", req)
	}
	// the windows one finds nothing, then waits before the bot tries again
	var win models.GameRequest
	database.DB.Where("platform = ?", "windows").First(&win)
	gameReqHuntDone(win.ID, huntStatus{}, nil)
	if next := nextGameRequest(time.Now()); next != nil {
		t.Fatalf("nothing should be due right after the hunts: %+v", next)
	}
	if next := nextGameRequest(time.Now().Add(gameReqRehunt + time.Hour)); next == nil || next.ID != win.ID {
		t.Fatalf("not_found should come back after %v: %+v", gameReqRehunt, next)
	}
	gameReqHuntDone(win.ID, huntStatus{}, errors.New("rate limited"))
	database.DB.First(&win, win.ID)
	if win.Status != models.GameRequestOpen {
		t.Fatalf("a failed hunt with nothing found goes back to the queue: %s", win.Status)
	}

	// a hunt that only runs into our own catalog (a port for the system asked) answers the request
	var catReq models.GameRequest
	database.DB.Where("platform = ?", "windows").First(&catReq)
	catReq.Status = models.GameRequestOpen
	database.DB.Save(&catReq)
	gameReqHuntDone(catReq.ID, huntStatus{CatalogHits: []string{"nope", catalogWindowsPortID(t)}}, nil)
	database.DB.First(&catReq, catReq.ID)
	if catReq.Status != models.GameRequestDone || catReq.PortID != catalogWindowsPortID(t) {
		t.Fatalf("catalog answer: %+v", catReq)
	}

	// superadmin answers: a port that exists marks it done; an unknown id is refused
	if r := doJSON(t, app, "PATCH", "/api/admin/game-requests/"+uintToStr(id), tok(user.ID), map[string]any{"portId": "x"}); r.Status != 403 {
		t.Fatalf("non-admin patch: %d", r.Status)
	}
	if r := doJSON(t, app, "PATCH", "/api/admin/game-requests/"+uintToStr(id), tok(admin.ID), map[string]any{"portId": "nope-nope"}); r.Status != 400 {
		t.Fatalf("unknown port: %d %s", r.Status, r.Body)
	}
	r = doJSON(t, app, "PATCH", "/api/admin/game-requests/"+uintToStr(id), tok(admin.ID), map[string]any{"status": "rejected", "reply": "Só existe a versão oficial de PC."})
	if r.Status != 200 {
		t.Fatalf("reject: %d %s", r.Status, r.Body)
	}
	r = doJSON(t, app, "GET", "/api/game-requests", "", nil)
	json.Unmarshal(r.Body, &list)
	if len(list.Items) != 1 {
		t.Fatalf("rejected requests leave the public list: %s", r.Body)
	}
}

// catalogWindowsPortID: a port of the test catalog with a Windows build.
func catalogWindowsPortID(t *testing.T) string {
	cat, _ := reviewCatalog()
	for _, id := range cat.PortIDs() {
		for _, os := range cat.Get(id).SupportedOS {
			if os == "windows" {
				return id
			}
		}
	}
	t.Fatal("no windows port in the test catalog")
	return ""
}

func uintToStr(v uint) string {
	b, _ := json.Marshal(v)
	return string(b)
}
