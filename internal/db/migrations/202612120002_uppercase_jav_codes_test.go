package migrations

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestUppercaseJavCodesSkipsConflicts(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		CREATE TABLE jav (id INTEGER PRIMARY KEY, code TEXT);
		CREATE UNIQUE INDEX idx_jav_code ON jav(code);
		CREATE INDEX idx_jav_code_nocase ON jav(code COLLATE NOCASE);
		INSERT INTO jav VALUES (1, 'n0646'), (2, 'N0646'), (3, 'Heyzo-0945'), (4, 'fc2_ppv_0012345');
	`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := uppercaseJavCodes(t.Context(), tx); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[int]string{1: "n0646", 2: "N0646", 3: "HEYZO-0945", 4: "FC2_PPV_0012345"} {
		var code string
		if err := tx.QueryRow("SELECT code FROM jav WHERE id = ?", id).Scan(&code); err != nil || code != want {
			t.Fatalf("id %d: got %q, err = %v, want %q", id, code, err, want)
		}
	}
	var indexes string
	if err := tx.QueryRow("SELECT group_concat(name) FROM pragma_index_list('jav')").Scan(&indexes); err != nil || indexes != "idx_jav_code" {
		t.Fatalf("indexes = %q, err = %v", indexes, err)
	}
}
