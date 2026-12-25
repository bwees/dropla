// Command schema writes the next migration file: go run ./tools/schema diff <name>
package main

import (
	"app/internal/database/models"

	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"
)

func main() {
	migrate.Main[models.Tables](sqlite.Dialect, migrate.Config{Dir: "internal/database/migrations"})
}
