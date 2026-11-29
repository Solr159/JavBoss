package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202611290001_add_directory_cloud_scan_mode.go", addDirectoryCloudScanMode, irreversibleMigration)
}

func addDirectoryCloudScanMode(ctx context.Context, tx *sql.Tx) error {
	return addColumnIfMissing(ctx, tx, "directory", "cloud_scan_mode", `numeric NOT NULL DEFAULT 0`)
}
