package migrations

import (
	"database/sql"
	"testing"
)

func TestRemoveDirectoryScanPreferencesPreservesHistory(t *testing.T) {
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
	if err := execStatements(t.Context(), tx,
		"CREATE TABLE directory (id integer PRIMARY KEY, path text, auto_scan_enabled numeric, auto_scan_interval_minutes integer, cloud_scan_mode numeric, last_scan_id integer)",
		"INSERT INTO directory VALUES (1, '/videos', 1, 5, 1, 37)"); err != nil {
		t.Fatal(err)
	}
	if err := removeDirectoryScanPreferences(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	var id, scanID int64
	var path string
	var cloud bool
	if err := tx.QueryRow("SELECT * FROM directory").Scan(&id, &path, &cloud, &scanID); err != nil {
		t.Fatal(err)
	}
	if id != 1 || path != "/videos" || !cloud || scanID != 37 {
		t.Fatalf("unexpected directory: %d %q %t %d", id, path, cloud, scanID)
	}
}
