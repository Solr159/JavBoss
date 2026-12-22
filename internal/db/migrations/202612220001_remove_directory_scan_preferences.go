package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612220001_remove_directory_scan_preferences.go", removeDirectoryScanPreferences, irreversibleMigration)
}

func removeDirectoryScanPreferences(ctx context.Context, tx *sql.Tx) error {
	return execStatements(ctx, tx,
		"ALTER TABLE directory DROP COLUMN auto_scan_enabled",
		"ALTER TABLE directory DROP COLUMN auto_scan_interval_minutes")
}
