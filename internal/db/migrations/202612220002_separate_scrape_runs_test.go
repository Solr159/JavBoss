package migrations

import (
	"database/sql"
	"testing"
)

func TestSeparateScrapeRunsResetsTaskHistory(t *testing.T) {
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	check(execStatements(ctx, tx,
		"CREATE TABLE directory (id integer PRIMARY KEY,cloud_scan_mode numeric,last_scan_summary text)",
		"CREATE TABLE video_location (id integer PRIMARY KEY,directory_id integer,video_id integer,jav_id integer)",
		"CREATE TABLE jav (id integer PRIMARY KEY,code text)"))
	check(createScrapeTasks(ctx, tx))
	check(execStatements(ctx, tx,
		`INSERT INTO directory(id,cloud_scan_mode,last_scan_summary,last_scan_id,scrape_status,scrape_started,scrape_finished,scrape_error)
			VALUES(1,1,'{"files_seen":5}',20,'failed',10,20,'old error')`,
		"INSERT INTO jav VALUES (1,'ABC-001'),(2,'ABC-002')",
		"INSERT INTO video_location VALUES(1,1,1,1),(2,1,2,1),(3,1,3,2),(4,1,4,NULL),(5,1,5,NULL)",
		`INSERT INTO jav_scrape_file_task(id,location_id,directory_id,scan_id,status,finished,error,steps) VALUES
		(10,1,1,19,'failed',1,'old failure','[]'),(11,2,1,20,'success',2,'','[]'),
		(12,3,1,20,'canceled',3,'','[]'),(13,4,1,20,'enriching',0,'','[]')`,
		`INSERT INTO jav_scrape_movie_task(jav_id,status,finished,steps) VALUES
		(1,'partial',2,'[{"name":"series","status":"failed"}]'),(2,'canceled',3,'[]')`))
	check(separateScrapeRuns(ctx, tx))
	for query, want := range map[string]int{
		`SELECT count(*) FROM directory WHERE last_scan_id IS NULL AND scrape_status IS NULL
			AND scrape_started IS NULL AND scrape_finished IS NULL AND scrape_error IS NULL
			AND scrape_total=0 AND scrape_done=0 AND cloud_scan_mode=1 AND last_scan_summary='{"files_seen":5}'`: 1,
		"SELECT count(*) FROM jav_scrape_movie_task": 0,
		"SELECT count(*) FROM jav_scrape_file_task":  5,
		`SELECT count(*) FROM jav_scrape_file_task t JOIN video_location vl
			ON t.location_id=vl.id AND t.directory_id=vl.directory_id
			WHERE t.id>13 AND t.status='unprocessed' AND t.scan_id IS NULL AND t.error IS NULL AND t.steps IS NULL`: 5,
		"SELECT count(*) FROM video_location vl JOIN jav j ON j.id=vl.jav_id WHERE j.code='ABC-001'": 2,
		"SELECT count(*) FROM video_location vl JOIN jav j ON j.id=vl.jav_id WHERE j.code='ABC-002'": 1,
	} {
		var got int
		check(tx.QueryRow(query).Scan(&got))
		if got != want {
			t.Errorf("%s: got %d want %d", query, got, want)
		}
	}
}
