package controllers

import (
	"net/http"
	"os"

	"app/internal/config"

	"github.com/bwees/gusset/web"
)

const indexPage = "index.html"

type FrontendController struct{ path string }

func NewFrontendController(c config.Config) *FrontendController {
	return &FrontendController{path: c.WebStaticPath}
}

func (c *FrontendController) RegisterRoutes(r *web.Router) {
	if c.path == "" {
		return
	}
	files := os.DirFS(c.path)
	r.WebApp(files)

	// WebApp sends a page only to a client that asks for HTML. A health check on /
	// and the link preview of a chat application do not ask for it.
	index := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, files, indexPage)
	})
	r.Handle("GET /{$}", index, web.Route{Access: web.Public()})
	r.Handle("GET /s/{token}", index, web.Route{Access: web.Public()})
}
