package migrations

import (
	"context"
	"database/sql"
	"testing"
)

func TestAddDirectoryCloudScanModePreservesExistingDirectories(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE directory (id integer PRIMARY KEY, path text); INSERT INTO directory VALUES (1, '/media')`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := addDirectoryCloudScanMode(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var path string
	var cloudMode bool
	if err := db.QueryRow(`SELECT path, cloud_scan_mode FROM directory WHERE id = 1`).Scan(&path, &cloudMode); err != nil {
		t.Fatal(err)
	}
	if path != "/media" || cloudMode {
		t.Fatalf("migrated directory = %q, cloud=%t", path, cloudMode)
	}
}
