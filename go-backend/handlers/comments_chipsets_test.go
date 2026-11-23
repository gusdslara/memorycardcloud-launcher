package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/database"
	"go-backend/internal/catalog"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
)

func TestDetectChipset(t *testing.T) {
	cases := map[string]string{
		"Android 15 · Snapdragon 8 Gen 3 · Adreno 750 · 12 GB": "sd-8-gen3",
		"Qualcomm SM8550 · 8 GB":                               "sd-8-gen2",
		"Snapdragon 8 Elite":                                   "sd-8-elite",
		"Snapdragon 8 Elite Gen 5":                             "sd-8-elite-gen5",
		"Snapdragon 8+ Gen 1":                                  "sd-8-gen1",
		"POCO F5 (Snapdragon 7+ Gen 2)":                        "sd-7",
		"Adreno 740":                                           "sd-8-gen2",
		"AYN Thor":                                             "sd-8-gen2",
		"Retroid Pocket 5":                                     "sd-865",
		"Snapdragon 870":                                       "sd-865",
		"MediaTek Dimensity 9300+":                             "dimensity-9000",
		"Dimensity 8300 Ultra":                                 "dimensity-8000",
		"Helio G99":                                            "helio",
		"Exynos 2400 · Xclipse 940":                            "exynos-2400",
		"Pixel 9 Pro":                                          "tensor",
		"Google Tensor G4":                                     "tensor",
		"iPhone 15 Pro":                                        "apple-a",
		"Unisoc T820":                                          "unisoc",
		"um celular qualquer":                                  "",
		"":                                                     "",
	}
	for hw, want := range cases {
		if got := DetectChipset(hw); got != want {
			t.Errorf("%q: got %q want %q", hw, got, want)
		}
	}
	for _, r := range chipsetRules {
		if _, ok := chipsetByID[r.id]; !ok {
			t.Errorf("rule points to unknown chipset %q", r.id)
		}
	}
}

const chipTestCatalog = `{"schemaVersion":1,"ports":[
 {"kind":"port","id":"bo3","name":"BO3 Recomp","projectName":"Call of Duty: Black Ops III","console":"Xbox 360","author":"a","supportedOs":["android","linux"],"downloadUrls":{}},
 {"kind":"port","id":"ds2","name":"DS2 Recomp","author":"a","supportedOs":["android"],"downloadUrls":{}},
 {"kind":"port","id":"pc","name":"PC only","author":"a","supportedOs":["windows"],"downloadUrls":{}}
],"emulators":[]}`

func setupChipTest(t *testing.T) (*fiber.App, models.User, models.User) {
	t.Helper()
	app, user, _, admin := setupPortSubTest(t)
	if err := database.DB.AutoMigrate(&models.PortReview{}, &models.PortComment{}); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Parse([]byte(chipTestCatalog))
	if err != nil {
		t.Fatal(err)
	}
	SetReviewCatalog(cat)
	invalidateReviewCoverage()
	commentLimiter.Lock()
	commentLimiter.hits = map[string][]time.Time{}
	commentLimiter.Unlock()
	app.Get("/api/reviews/chipsets", GetReviewChipsets)
	app.Get("/api/reviews/coverage", GetReviewCoverage)
	app.Get("/api/comments", GetComments)
	app.Post("/api/comments", CreateComment)
	app.Delete("/api/comments/:id", AuthMiddleware(), DeleteComment)
	app.Group("/api/admin", AuthMiddleware(), AdminMiddleware).Get("/comments", AdminListComments)
	return app, user, admin
}

func chipReq(t *testing.T, app *fiber.App, method, path, token, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestReviewChipsetsAndCoverage(t *testing.T) {
	app, _, _ := setupChipTest(t)
	fps := 60
	add := func(port, platform, hw, verdict string, key string) {
		k := key
		r := models.PortReview{PortID: port, Source: models.ReviewSourceQuiver, ExternalKey: &k, Platform: platform, Hardware: hw, Verdict: verdict, FPS: &fps}
		if err := database.DB.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	add("bo3", "android", "Snapdragon 8 Gen 3 · Adreno 750", "runs", "1")
	add("bo3", "android", "Galaxy S24 Ultra", "runs", "2")
	add("bo3", "android", "Helio G99", "broken", "3")
	add("bo3", "android", "meu celular", "issues", "4")
	add("bo3", "linux", "Ryzen 7 · RTX 4070", "runs", "5")

	code, out := chipReq(t, app, "GET", "/api/reviews/chipsets?port=bo3", "", "")
	items := out["items"].([]any)
	if code != 200 || len(items) != 3 {
		t.Fatalf("chipsets: %d %v", code, out)
	}
	first := items[0].(map[string]any)
	if first["chipset"] != "sd-8-gen3" || first["total"].(float64) != 2 || first["verdict"] != "runs" || first["avgFps"].(float64) != 60 {
		t.Fatalf("first: %v", first)
	}
	if last := items[2].(map[string]any); last["chipset"] != "" {
		t.Fatalf("unknown hardware should come last: %v", last)
	}
	missing := out["missing"].([]any)
	if len(missing) == 0 || missing[0] != "sd-8-elite-gen5" {
		t.Fatalf("missing: %v", missing)
	}
	for _, m := range missing {
		if m == "sd-8-gen3" || m == "helio" || m == "apple-a" {
			t.Fatalf("%v should not be missing", m)
		}
	}

	code, out = chipReq(t, app, "GET", "/api/reviews/coverage", "", "")
	if code != 200 {
		t.Fatalf("coverage: %d %v", code, out)
	}
	totals := out["totals"].(map[string]any)
	if totals["ports"].(float64) != 2 || totals["withoutReports"].(float64) != 1 || totals["reports"].(float64) != 4 || totals["unknownChipset"].(float64) != 1 {
		t.Fatalf("totals: %v", totals)
	}
	ports := out["ports"].([]any)
	if ports[0].(map[string]any)["id"] != "ds2" { // no report at all: first
		t.Fatalf("ports order: %v", ports)
	}
	if code, _ := chipReq(t, app, "GET", "/api/reviews/coverage?platform=windows", "", ""); code != 400 {
		t.Fatalf("windows coverage: %d", code)
	}
}

func TestComments(t *testing.T) {
	app, user, admin := setupChipTest(t)
	userTok, adminTok := createRomTestToken(user.ID), createRomTestToken(admin.ID)

	// visitor: needs a nickname, no links, honeypot silently dropped
	if code, out := chipReq(t, app, "POST", "/api/comments", "", `{"port":"bo3","body":"Roda liso no Thor"}`); code != 400 || out["field"] != "nickname" {
		t.Fatalf("no nickname: %d %v", code, out)
	}
	if code, out := chipReq(t, app, "POST", "/api/comments", "", `{"port":"bo3","nickname":"Zé","body":"veja https://spam.example"}`); code != 400 || out["field"] != "body" {
		t.Fatalf("guest link: %d %v", code, out)
	}
	if code, _ := chipReq(t, app, "POST", "/api/comments", "", `{"port":"bo3","nickname":"Bot","body":"compre agora","website":"x"}`); code != 201 {
		t.Fatalf("honeypot: %d", code)
	}
	if code, _ := chipReq(t, app, "POST", "/api/comments", "", `{"port":"nope","nickname":"Zé","body":"oi oi"}`); code != 404 {
		t.Fatalf("unknown port: %d", code)
	}
	code, out := chipReq(t, app, "POST", "/api/comments", "", `{"port":"bo3","nickname":"Zé do Thor","body":"Roda liso no Thor","platform":"android","hardware":"AYN Thor"}`)
	if code != 201 || out["guest"] != true || out["author"] != "Zé do Thor" {
		t.Fatalf("guest comment: %d %v", code, out)
	}
	rootID := int(out["id"].(float64))
	// too fast from the same address
	if code, _ := chipReq(t, app, "POST", "/api/comments", "", `{"port":"bo3","nickname":"Zé do Thor","body":"outro comentário"}`); code != 429 {
		t.Fatalf("rate limit: %d", code)
	}
	// account: replies, may post links, name from the account
	code, out = chipReq(t, app, "POST", "/api/comments", userTok, `{"port":"bo3","parentId":`+itoa(rootID)+`,"body":"Config: https://example.com/cfg"}`)
	if code != 201 || out["guest"] != false || out["author"] != "Ana S." {
		t.Fatalf("user reply: %d %v", code, out)
	}
	replyID := int(out["id"].(float64))

	code, out = chipReq(t, app, "GET", "/api/comments?port=bo3", userTok, "")
	items := out["items"].([]any)
	if code != 200 || len(items) != 1 || out["total"].(float64) != 2 {
		t.Fatalf("list: %d %v", code, out)
	}
	root := items[0].(map[string]any)
	replies := root["replies"].([]any)
	if len(replies) != 1 || replies[0].(map[string]any)["mine"] != true || root["mine"] == true {
		t.Fatalf("thread: %v", root)
	}
	if _, has := root["ipHash"]; has {
		t.Fatal("ip hash leaked")
	}

	// only the author or the admin deletes
	if code, _ := chipReq(t, app, "DELETE", "/api/comments/"+itoa(rootID), userTok, ""); code != 403 {
		t.Fatalf("delete someone else's: %d", code)
	}
	if code, out := chipReq(t, app, "GET", "/api/admin/comments", adminTok, ""); code != 200 || out["total"].(float64) != 2 {
		t.Fatalf("admin list: %d %v", code, out)
	}
	if code, _ := chipReq(t, app, "DELETE", "/api/comments/"+itoa(rootID), adminTok, ""); code != 200 {
		t.Fatalf("admin delete: %d", code)
	}
	var n int64
	database.DB.Model(&models.PortComment{}).Count(&n)
	if n != 0 {
		t.Fatalf("replies should go with the thread (reply %d): %d left", replyID, n)
	}
}

func itoa(n int) string { return fmtInt(n) }

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
