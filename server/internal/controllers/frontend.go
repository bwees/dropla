package controllers

import (
	"os"

	"app/internal/config"

	"github.com/bwees/gusset/web"
)

type FrontendController struct{ path string }

func NewFrontendController(c config.Config) *FrontendController {
	return &FrontendController{path: c.WebStaticPath}
}

func (c *FrontendController) RegisterRoutes(r *web.Router) {
	if c.path != "" {
		r.WebApp(os.DirFS(c.path))
	}
}
