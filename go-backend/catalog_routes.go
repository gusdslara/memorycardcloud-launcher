package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"go-backend/database"
	"go-backend/handlers"
	"go-backend/internal/catalog"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
)

// mountCatalog wires the public catalog service (internal/catalog) into Fiber, and the superadmin
// view of its scraping bots into `admin` (the /api/admin group, already behind Auth + AdminMiddleware).
func mountCatalog(app *fiber.App, admin fiber.Router) {
	disabled := func(reason string) {
		// The admin page still loads and explains why there is nothing to supervise.
		admin.Get("/scrape/status", func(c *fiber.Ctx) error {
			return c.JSON(fiber.Map{"enabled": false, "reason": reason})
		})
		admin.All("/scrape*", func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"message": reason})
		})
	}
	if strings.EqualFold(os.Getenv("CATALOG_ENABLED"), "false") {
		disabled("O catálogo está desativado neste servidor (CATALOG_ENABLED=false).")
		return
	}
	cfg := catalog.ConfigFromEnv()
	cfg.OnCatalogPublished = handlers.SetReviewCatalog
	cfg.ApprovedPorts = func() ([]string, error) {
		var rows []string
		err := database.DB.Model(&models.PortSubmission{}).Where("status = ?", models.PortSubmissionApproved).Order("id").Pluck("payload", &rows).Error
		return rows, err
	}
	svc, err := catalog.New(cfg)
	if err != nil {
		log.Printf("[catalog] disabled: %v", err)
		disabled("O catálogo não carregou: " + err.Error())
		return
	}
	handlers.SetReviewCatalog(svc.Catalog())
	// Admin: scraping bots (status, per-item attempts, re-scrape, run now, build-time report).
	admin.All("/scrape*", adaptor.HTTPHandler(svc.AdminHandler()))
	if !strings.EqualFold(os.Getenv("CATALOG_SCRAPER"), "false") {
		go svc.Run(context.Background())
	}
	// "Novidades": ports a deploy added to the official catalog (checked after the scraper resolved
	// their releases, then every 30 min)
	go func() {
		time.Sleep(3 * time.Minute)
		for {
			items := svc.NewsItems()
			infos := make([]handlers.CatalogPortInfo, 0, len(items))
			for _, it := range items {
				infos = append(infos, handlers.CatalogPortInfo{ID: it.ID, Name: it.Name, Game: it.Game, Console: it.Console,
					PortType: it.PortType, Repo: it.Repo, Cover: it.Cover, Sizes: it.Sizes})
			}
			handlers.SyncCatalogNews(infos)
			time.Sleep(30 * time.Minute)
		}
	}()

	// Large files are streamed by Fiber (Range requests supported), never buffered.
	app.Get("/api/catalog/mirror/:id/:platform", func(c *fiber.Ctx) error {
		f, err := svc.MirrorFile(c.Params("id"), c.Params("platform"))
		if err != nil {
			return c.SendStatus(fiber.StatusNotFound)
		}
		if f.Path == "" {
			// App (?ponte=1): repassa a release oficial sem gravar; se a ponte não abrir, vai para a origem.
			if c.Query("ponte") == "1" && c.Method() == fiber.MethodGet {
				if b, err := catalog.OpenBridge(context.Background(), f.RedirectURL, c.Get(fiber.HeaderRange)); err == nil {
					c.Status(b.Status).Attachment(b.FileName)
					c.Set(fiber.HeaderContentType, fiber.MIMEOctetStream)
					c.Set(fiber.HeaderCacheControl, "no-store")
					if b.ContentRange != "" {
						c.Set(fiber.HeaderContentRange, b.ContentRange)
					}
					return c.SendStream(b.Body, int(b.Size))
				}
			}
			return c.Redirect(f.RedirectURL, fiber.StatusFound)
		}
		c.Set("Cache-Control", "public, max-age=86400")
		return c.Download(f.Path, f.FileName)
	})
	app.Get("/api/catalog/images/:sha", func(c *fiber.Ctx) error {
		f, err := svc.ImageFile(c.Params("sha"))
		if err != nil {
			return c.SendStatus(fiber.StatusNotFound)
		}
		if err := c.SendFile(f.Path); err != nil {
			return err
		}
		for k, v := range f.Headers() {
			c.Set(k, v)
		}
		return nil
	})
	// JSON endpoints (catalog, items, status, refresh)
	app.All("/api/catalog*", adaptor.HTTPHandler(svc.Handler()))
}

// Force Rebuild for SSE Endpoint
