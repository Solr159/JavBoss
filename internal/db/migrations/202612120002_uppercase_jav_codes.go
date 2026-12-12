package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612120002_uppercase_jav_codes.go", uppercaseJavCodes, irreversibleMigration)
}

func uppercaseJavCodes(ctx context.Context, tx *sql.Tx) error {
	// Keep each conflicting row and its associations unchanged. The unique
	// index on jav.code still allows the remaining rows to be normalized.
	return execStatements(ctx, tx,
		`DROP INDEX IF EXISTS idx_jav_code_nocase`,
		`UPDATE OR IGNORE jav SET code = UPPER(TRIM(code)) WHERE code <> UPPER(TRIM(code))`,
	)
}
