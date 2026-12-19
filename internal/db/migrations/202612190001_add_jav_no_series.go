package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612190001_add_jav_no_series.go", addJavNoSeries, irreversibleMigration)
}

func addJavNoSeries(ctx context.Context, tx *sql.Tx) error {
	return addColumnIfMissing(ctx, tx, "jav", "no_series", "numeric NOT NULL DEFAULT false")
}
