package migrations

import (
	"database/sql"
	"embed"
	"fmt"

	"github.com/pressly/goose/v3"
)

//go:embed [0-9]*.sql
var FS embed.FS

//go:embed app_role.sql
var appRoleSQL string

// RunMigrations applies all pending goose migrations against the given database.
// SQL files are embedded in the binary at compile time. It then creates the
// restricted role the app's pool runs as (app_role.sql).
// Returns an error if any migration fails; caller should treat non-nil as fatal.
func RunMigrations(db *sql.DB) error {
	goose.SetBaseFS(FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.Up(db, "."); err != nil {
		return err
	}
	if _, err := db.Exec(appRoleSQL); err != nil {
		return fmt.Errorf("create the app role: %w", err)
	}
	return nil
}
