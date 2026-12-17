package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612170001_remove_english_series.go", removeEnglishSeries, irreversibleMigration)
}

func removeEnglishSeries(ctx context.Context, tx *sql.Tx) error {
	// The table-level foreign key on series_en_id requires rebuilding jav.
	const columns = "id, code, title, studio_id, series_id, release_unix, duration_min, fetched_at, created_at, updated_at, is_uncensored, sample_images, favorite_rating, zh_title, watched_ms, cover_crop_position"
	return execStatements(ctx, tx,
		`DELETE FROM jav_favorite_map WHERE entity_type = 'series'
		 AND entity_id IN (SELECT id FROM jav_series WHERE is_english <> 0)`,
		`UPDATE jav SET series_id = NULL WHERE series_id IN (SELECT id FROM jav_series WHERE is_english <> 0)`,
		`DELETE FROM jav_series WHERE is_english <> 0`,
		`DROP INDEX idx_jav_series_name_language`,
		`ALTER TABLE jav_series DROP COLUMN is_english`,
		`CREATE UNIQUE INDEX idx_jav_series_name ON jav_series(name)`,
		`CREATE TABLE __new_jav (
			id integer PRIMARY KEY AUTOINCREMENT,
			code text,
			title text,
			studio_id integer,
			series_id integer,
			release_unix integer,
			duration_min integer,
			fetched_at datetime,
			created_at datetime,
			updated_at datetime,
			is_uncensored numeric,
			sample_images text NOT NULL DEFAULT "[]",
			favorite_rating real NOT NULL DEFAULT 0,
			zh_title text NOT NULL DEFAULT "",
			watched_ms integer NOT NULL DEFAULT 0,
			cover_crop_position real NOT NULL DEFAULT 1,
			CONSTRAINT fk_jav_studio FOREIGN KEY (studio_id) REFERENCES jav_studio(id) ON UPDATE CASCADE ON DELETE SET NULL,
			CONSTRAINT fk_jav_series FOREIGN KEY (series_id) REFERENCES jav_series(id) ON UPDATE CASCADE ON DELETE SET NULL
		)`,
		`INSERT INTO __new_jav (`+columns+`) SELECT `+columns+` FROM jav`,
		`UPDATE sqlite_sequence SET seq = (SELECT seq FROM sqlite_sequence WHERE name = 'jav')
		 WHERE name = '__new_jav' AND seq < (SELECT seq FROM sqlite_sequence WHERE name = 'jav')`,
		`DROP TABLE jav`,
		`ALTER TABLE __new_jav RENAME TO jav`,
		`CREATE UNIQUE INDEX idx_jav_code ON jav(code)`,
		`CREATE INDEX idx_jav_studio_id ON jav(studio_id)`,
		`CREATE INDEX idx_jav_series_id ON jav(series_id)`)
}
