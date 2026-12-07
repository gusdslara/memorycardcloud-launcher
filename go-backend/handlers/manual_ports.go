package handlers

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"go-backend/internal/catalog"
	"go-backend/internal/uploads"
)

var editionSuffix = regexp.MustCompile(`-(gold|deluxe|standard|complete|game-of-the-year)-edition$`)

func artworkTitle(s string) string {
	return editionSuffix.ReplaceAllString(slugifyPortID(s), "")
}

// Only fixed public Steam endpoints receive the title. Match the title before using its artwork.
func fetchGameArt(ctx context.Context, titles ...string) (cover, shot string) {
	if cat, err := reviewCatalog(); err == nil {
		for _, title := range titles {
			key := artworkTitle(title)
			if key == "" {
				continue
			}
			for _, item := range cat.Items {
				if item.Kind != "port" || (artworkTitle(item.Name) != key && artworkTitle(item.ProjectName) != key) {
					continue
				}
				if cover == "" && item.Art != nil {
					cover = item.Art.Cover
				}
				if shot == "" {
					shot = item.GameplayURL
				}
				if cover != "" && shot != "" {
					return
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	get := func(endpoint string, out any) bool {
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return false
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out) == nil
	}
	seen := map[string]bool{}
	for _, title := range titles {
		key := artworkTitle(title)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		var list struct {
			Items []struct {
				ID   int
				Name string
			}
		}
		if !get("https://store.steampowered.com/api/storesearch/?cc=US&l=english&term="+url.QueryEscape(title), &list) {
			continue
		}
		for _, item := range list.Items {
			if artworkTitle(item.Name) != key {
				continue
			}
			var details map[string]struct {
				Data struct {
					Cover   string `json:"header_image"`
					Screens []struct {
						Full string `json:"path_full"`
					} `json:"screenshots"`
				}
			}
			id := fmt.Sprint(item.ID)
			if get("https://store.steampowered.com/api/appdetails?appids="+id+"&l=english", &details) {
				d := details[id].Data
				if shot == "" && len(d.Screens) > 0 {
					shot = d.Screens[0].Full
				}
				if cover == "" {
					cover = d.Cover
				}
				return
			}
		}
	}
	return
}

// Repository artwork is useful for homebrew titles absent from game storefronts.
// Inspect labelled image files on the default branch, without downloading the whole release.
func repoArt(ctx context.Context, repo, cover, shot string) (string, string) {
	if repo == "" || (cover != "" && shot != "") {
		return cover, shot
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	h := hunter{token: os.Getenv("GITHUB_TOKEN")}
	resp, err := h.huntGet(ctx, huntAPIBase+"/repos/"+repo+"/git/trees/HEAD?recursive=1", true, huntHTTP)
	if err != nil {
		return cover, shot
	}
	defer resp.Body.Close()
	var tree struct {
		SHA  string
		Tree []struct {
			Path, Type string
			Size       int64
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&tree) != nil || tree.SHA == "" {
		return cover, shot
	}
	for _, entry := range tree.Tree {
		path := strings.ToLower(entry.Path)
		ext := filepath.Ext(path)
		if entry.Type != "blob" || entry.Size < 4096 || (ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp") {
			continue
		}
		u := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + repo + "/HEAD/" + entry.Path}
		if cover == "" && (strings.Contains(path, "boxart") || strings.Contains(path, "cover")) {
			cover = u.String()
		}
		if shot == "" && (strings.Contains(path, "gameplay") || strings.Contains(path, "screenshot")) {
			shot = u.String()
		}
		if cover != "" && shot != "" {
			break
		}
	}
	return cover, shot
}

func AdminInspectPort(c *fiber.Ctx) error {
	var input struct {
		Name, Repo, ProjectName string
		MediaOnly               bool
	}
	if err := c.BodyParser(&input); err != nil || len(input.Name) > 160 || len(input.ProjectName) > 160 {
		return c.Status(400).JSON(fiber.Map{"message": "Nome de jogo inválido"})
	}
	repo, ok := normalizeGithubRepo(input.Repo)
	if !ok || (repo == "" && strings.TrimSpace(input.Name) == "") {
		return c.Status(400).JSON(fiber.Map{"message": "Informe um título ou repositório válido"})
	}
	ctx, cancel := context.WithTimeout(c.UserContext(), 35*time.Second)
	defer cancel()
	repoTitle := ""
	if repo != "" {
		repoTitle = strings.NewReplacer("-", " ", "_", " ").Replace(strings.Split(repo, "/")[1])
	}
	cover, shot := fetchGameArt(ctx, input.ProjectName, input.Name, repoTitle)
	result := fiber.Map{"coverUrl": cover, "gameplayUrl": shot, "downloadUrls": map[string]string{}}
	if repo != "" {
		result["repo"] = repo
	}
	if input.MediaOnly {
		result["coverUrl"], result["gameplayUrl"] = repoArt(ctx, repo, cover, shot)
		return c.JSON(result)
	}
	h := &hunter{token: os.Getenv("GITHUB_TOKEN")}
	if repo == "" {
		rows, err := h.searchRepos(ctx, huntQuery{Q: input.Name + " in:name,description"}, 1)
		if err != nil {
			return c.Status(502).JSON(fiber.Map{"message": err.Error()})
		}
		candidates := []string{}
		for _, r := range rows {
			if !r.Archived && huntMentionsGame(input.Name, r) {
				candidates = append(candidates, r.FullName)
				if len(candidates) == 8 {
					break
				}
			}
		}
		if len(candidates) != 1 {
			result["repos"] = candidates
			return c.JSON(result)
		}
		repo = candidates[0]
	}
	rel, err := h.latestRelease(ctx, repo)
	if err != nil {
		return c.Status(502).JSON(fiber.Map{"message": err.Error()})
	}
	links := map[string]string{}
	patterns := map[string]string{}
	if rel != nil {
		for platform, a := range huntPlatformAssets(rel, h.huntPeeker(ctx, repo, 4)) {
			if platform == "android" && !strings.HasSuffix(strings.ToLower(a.Name), ".apk") {
				continue
			}
			links[platform] = a.URL
			patterns[platform] = a.Pattern
		}
	}
	result["repo"] = repo
	result["downloadUrls"] = links
	result["patterns"] = patterns
	result["coverUrl"], result["gameplayUrl"] = repoArt(ctx, repo, cover, shot)
	return c.JSON(result)
}

var manualFileID = regexp.MustCompile("^[a-f0-9]{32}$")
var manualExtensions = map[string][]string{
	"android": {".apk"}, "windows": {".exe", ".msi", ".zip", ".7z"}, "linux": {".appimage", ".tar.gz", ".zip", ".deb", ".tar.xz"}, "macos": {".dmg", ".pkg", ".zip"},
}

func portFileDir() string {
	base := os.Getenv("DATA_DIR")
	if base == "" {
		base = "./data"
	}
	return filepath.Join(base, "port-files")
}
func stagePortFile(c *fiber.Ctx, platform, id string) (string, string, error) {
	src, up, err := uploads.Default().Take(adminUserID(c), id)
	if err != nil {
		return "", "", err
	}
	ext := ""
	for _, e := range manualExtensions[platform] {
		if strings.HasSuffix(strings.ToLower(up.FileName), e) {
			ext = e
			break
		}
	}
	if ext == "" {
		return "", "", errors.New("Formato incompatível com " + platform)
	}
	if ext == ".apk" {
		if err := catalog.VerifyAPK(src); err != nil {
			return "", "", err
		}
	}
	if ext == ".zip" {
		z, e := zip.OpenReader(src)
		if e != nil {
			return "", "", errors.New("ZIP inválido")
		}
		z.Close()
	}
	if ext == ".exe" {
		f, e := os.Open(src)
		if e != nil {
			return "", "", e
		}
		var sig [2]byte
		_, e = io.ReadFull(f, sig[:])
		f.Close()
		if e != nil || string(sig[:]) != "MZ" {
			return "", "", errors.New("Executável Windows inválido")
		}
	}
	if err := os.MkdirAll(portFileDir(), 0755); err != nil {
		return "", "", err
	}
	name := id + ext
	path := filepath.Join(portFileDir(), name)
	if err := os.Link(src, path); err != nil {
		return "", "", err
	}
	base := strings.TrimSuffix(strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"), "/api")
	if base == "" {
		base = c.BaseURL()
	}
	return base + "/api/ports/files/" + name, path, nil
}
func DownloadManualPort(c *fiber.Ctx) error {
	name := c.Params("name")
	id, _, ok := strings.Cut(name, ".")
	if !ok || !manualFileID.MatchString(id) {
		return c.SendStatus(404)
	}
	for _, exts := range manualExtensions {
		for _, ext := range exts {
			if name == id+ext {
				path := filepath.Join(portFileDir(), name)
				if _, err := os.Stat(path); err != nil {
					return c.SendStatus(404)
				}
				c.Set("X-Content-Type-Options", "nosniff")
				return c.Download(path, "port"+ext)
			}
		}
	}
	return c.SendStatus(404)
}
