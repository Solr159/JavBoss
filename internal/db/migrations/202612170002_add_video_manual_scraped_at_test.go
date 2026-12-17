package migrations

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestAddVideoManualScrapedAt(t *testing.T) {
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	tx, err := database.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE video (id integer PRIMARY KEY, jav_scrape_override text);
 INSERT INTO video VALUES (1, ':manual:ABC-001')`); err != nil {
		t.Fatal(err)
	}
	if err := addVideoManualScrapedAt(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	var timestamp int64
	if err := tx.QueryRow(`SELECT manual_scraped_at FROM video WHERE jav_scrape_override = ':manual:ABC-001'`).Scan(&timestamp); err != nil {
		t.Fatal(err)
	}
	if timestamp != 0 {
		t.Fatalf("legacy manual scrape timestamp = %d, want 0", timestamp)
	}
}
