package main

import (
	"os"

	"app/internal/config"
	"app/internal/controllers"
	"app/internal/database"
	"app/internal/database/models"
	"app/internal/repositories"
	"app/internal/services"
	"app/internal/storage"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/uploads"
	"github.com/bwees/gusset/web"
)

// gusset listens on 8080 without PORT, and dropla always had a different default.
const (
	portVariable = "PORT"
	defaultPort  = "3000"
)

const (
	Controller gusset.Layer = "controller"
	Service    gusset.Layer = "service"
	Repository gusset.Layer = "repository"
	Storage    gusset.Layer = "storage"
	Database   gusset.Layer = "database"
)

var dropla = gusset.Module{
	Name: "dropla",
	Layers: gusset.Layers{
		Controller: {
			controllers.NewSignIn,
			controllers.NewAuthController,
			controllers.NewUsersController,
			controllers.NewTokensController,
			controllers.NewSharesController,
			controllers.NewPublicController,
			controllers.NewConfigController,
			controllers.NewDownloadsController,
			controllers.NewUploadsController,
			controllers.NewCliController,
			controllers.NewFrontendController,
		},
		Service: {
			services.NewAuthService,
			services.NewSharesService,
			services.NewNotifyService,
			services.NewSweepService,
		},
		Repository: {
			repositories.NewUsersRepository,
			repositories.NewSessionsRepository,
			repositories.NewAccessTokensRepository,
			repositories.NewSharesRepository,
		},
		Storage:  {storage.New},
		Database: {database.Open, database.SQL, database.NewTables},
	},
}

var sessions = session.Module[models.Session](session.Config{Idle: models.SessionLifetime, Longest: models.SessionLifetime})

func New(c config.Config) gusset.App {
	return gusset.App{
		Modules: []gusset.Module{web.Module(c.PublicWeb()), uploads.Module(c.Uploads()), sessions, dropla},
		Rules: gusset.Rules{
			Controller: {Service, Storage},
			Service:    {Repository, Storage},
			Repository: {Database},
			Storage:    {},
			Database:   {Database},
		},
	}
}

func main() {
	if os.Getenv(portVariable) == "" {
		if err := os.Setenv(portVariable, defaultPort); err != nil {
			panic(err)
		}
	}
	gusset.Main(New)
}
