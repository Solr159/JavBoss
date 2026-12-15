package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612140001_jav_scrape.go", createScrapeTasks, irreversibleMigration)
}

func createScrapeTasks(ctx context.Context, tx *sql.Tx) error {
	return execStatements(ctx, tx,
		`ALTER TABLE directory ADD COLUMN last_scan_id integer`,
		`ALTER TABLE directory ADD COLUMN scrape_status text`,
		`ALTER TABLE directory ADD COLUMN scrape_started integer`,
		`ALTER TABLE directory ADD COLUMN scrape_finished integer`,
		`ALTER TABLE directory ADD COLUMN scrape_error text`,
		`CREATE TABLE jav_scrape_file_task (
 id integer PRIMARY KEY AUTOINCREMENT, location_id integer, directory_id integer,
 scan_id integer, sequence integer, code text, jav_id integer,
 status text, started integer, finished integer, error text, steps text,
 CONSTRAINT fk_jav_scrape_file_task_location FOREIGN KEY(location_id) REFERENCES video_location(id) ON DELETE CASCADE
)`,
		`CREATE UNIQUE INDEX idx_jav_scrape_file_task_location_id ON jav_scrape_file_task(location_id)`,
		`CREATE INDEX idx_scrape_scan ON jav_scrape_file_task(directory_id,scan_id,sequence)`,
		`CREATE INDEX idx_jav_scrape_file_task_jav_id ON jav_scrape_file_task(jav_id)`,
		`CREATE TRIGGER reset_scrape_location AFTER UPDATE OF video_id ON video_location
 WHEN old.video_id IS NOT new.video_id BEGIN
 DELETE FROM jav_scrape_file_task WHERE location_id=new.id;
 END`,
		`CREATE TABLE jav_scrape_movie_task (
 jav_id integer PRIMARY KEY, status text, started integer, finished integer, error text, steps text,
 CONSTRAINT fk_jav_scrape_movie_task_movie FOREIGN KEY(jav_id) REFERENCES jav(id) ON DELETE CASCADE
)`)
}
