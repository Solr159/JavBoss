package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("202612220002_separate_scrape_runs.go", separateScrapeRuns, irreversibleMigration)
}

func separateScrapeRuns(ctx context.Context, tx *sql.Tx) error {
	return execStatements(ctx, tx,
		"ALTER TABLE directory ADD COLUMN scrape_total integer NOT NULL DEFAULT 0",
		"ALTER TABLE directory ADD COLUMN scrape_done integer NOT NULL DEFAULT 0",
		// 旧任务混合了执行进度和历史结果。清空刮削记录，保留影片关联及目录扫描摘要。
		"DELETE FROM jav_scrape_file_task",
		"DROP INDEX idx_scrape_scan",
		"ALTER TABLE jav_scrape_file_task DROP COLUMN sequence",
		"CREATE INDEX idx_scrape_scan ON jav_scrape_file_task(directory_id,scan_id)",
		"DELETE FROM jav_scrape_movie_task",
		`UPDATE directory SET last_scan_id=NULL, scrape_status=NULL, scrape_started=NULL,
			scrape_finished=NULL, scrape_error=NULL`,
		`INSERT INTO jav_scrape_file_task(location_id,directory_id,status)
			SELECT id,directory_id,'unprocessed' FROM video_location`,
		`CREATE TRIGGER init_scrape_location AFTER INSERT ON video_location BEGIN
			INSERT INTO jav_scrape_file_task(location_id,directory_id,status) VALUES(new.id,new.directory_id,'unprocessed');
		END`,
		"DROP TRIGGER reset_scrape_location",
		`CREATE TRIGGER reset_scrape_location AFTER UPDATE OF video_id,directory_id ON video_location
			WHEN old.video_id IS NOT new.video_id OR old.directory_id IS NOT new.directory_id BEGIN
			DELETE FROM jav_scrape_file_task WHERE location_id=new.id;
			INSERT INTO jav_scrape_file_task(location_id,directory_id,status) VALUES(new.id,new.directory_id,'unprocessed');
		END`,
		`CREATE TABLE jav_scrape_file_run (
			task_id integer PRIMARY KEY, scan_id integer, code text, jav_id integer,
			status text, started integer, steps text,
			CONSTRAINT fk_jav_scrape_file_run_task FOREIGN KEY(task_id) REFERENCES jav_scrape_file_task(id) ON DELETE CASCADE
		)`,
		"CREATE INDEX idx_jav_scrape_file_run_jav_id ON jav_scrape_file_run(jav_id)",
		`CREATE TABLE jav_scrape_movie_run (
			jav_id integer PRIMARY KEY, started integer, steps text,
			CONSTRAINT fk_jav_scrape_movie_run_movie FOREIGN KEY(jav_id) REFERENCES jav(id) ON DELETE CASCADE
		)`)
}
