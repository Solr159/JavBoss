package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612170002_add_video_manual_scraped_at.go", addVideoManualScrapedAt, irreversibleMigration)
}

func addVideoManualScrapedAt(ctx context.Context, tx *sql.Tx) error {
	return addColumnIfMissing(ctx, tx, "video", "manual_scraped_at", "integer NOT NULL DEFAULT 0")
}
