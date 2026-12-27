package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612270002_add_jav_filter_preset.go", addJavFilterPreset, irreversibleMigration)
}

func addJavFilterPreset(ctx context.Context, tx *sql.Tx) error {
	return execDB(ctx, tx, `CREATE TABLE jav_filter_preset (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		filters TEXT NOT NULL,
		created_at datetime,
		updated_at datetime
	)`)
}
