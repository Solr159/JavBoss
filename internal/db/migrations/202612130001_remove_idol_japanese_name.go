package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612130001_remove_idol_japanese_name.go", removeIdolJapaneseName, irreversibleMigration)
}

func removeIdolJapaneseName(ctx context.Context, tx *sql.Tx) error {
	exists, err := columnExists(ctx, tx, "jav_idol", "japanese_name")
	if err != nil || !exists {
		return err
	}
	// Never assign a shared spelling to an arbitrary idol.
	return execStatements(ctx, tx,
		`WITH candidates AS (
			SELECT id, trim(japanese_name) AS alias,
				count(*) OVER (PARTITION BY trim(japanese_name)) AS owners
			FROM jav_idol WHERE trim(japanese_name) <> ''
		)
		INSERT INTO jav_idol_alias (jav_idol_id, alias, created_at)
		SELECT c.id, c.alias, CURRENT_TIMESTAMP FROM candidates c
		JOIN jav_idol i ON i.id = c.id
		WHERE c.owners = 1
			AND c.alias NOT IN (trim(i.name), trim(coalesce(i.roman_name,'')), trim(coalesce(i.chinese_name,'')))
			AND NOT EXISTS (SELECT 1 FROM jav_idol WHERE name = c.alias)
			AND NOT EXISTS (SELECT 1 FROM jav_idol_alias WHERE alias = c.alias)`,
		`ALTER TABLE jav_idol DROP COLUMN japanese_name`)
}
