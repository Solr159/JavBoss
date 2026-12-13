package migrations

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestRemoveIdolJapaneseName(t *testing.T) {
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
 CREATE TABLE jav_idol (id INTEGER PRIMARY KEY, name TEXT UNIQUE, roman_name TEXT, chinese_name TEXT, japanese_name TEXT);
 CREATE TABLE jav_idol_alias (jav_idol_id INTEGER, alias TEXT UNIQUE, created_at DATETIME);
 INSERT INTO jav_idol VALUES
 (1,'Primary',NULL,NULL,' かな '),
 (2,'Other',NULL,NULL,'Primary'),
 (3,'Third',NULL,NULL,'Existing'),
 (4,'Fourth','Roman',NULL,'Roman'),
 (5,'Fifth',NULL,'中文','中文'),
 (6,'Sixth',NULL,NULL,'Shared'),
 (7,'Seventh',NULL,NULL,' Shared '),
 (8,'Same',NULL,NULL,'Same'),
 (9,'Empty',NULL,NULL,'  '),
 (10,'Missing',NULL,NULL,NULL);
 INSERT INTO jav_idol_alias VALUES (2,'Existing',CURRENT_TIMESTAMP);
 `); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := removeIdolJapaneseName(t.Context(), tx); err != nil {
			t.Fatal(err)
		}
	}
	if exists, err := columnExists(t.Context(), tx, "jav_idol", "japanese_name"); err != nil || exists {
		t.Fatalf("column exists=%v err=%v", exists, err)
	}
	var got string
	if err := tx.QueryRow(`SELECT group_concat(jav_idol_id || '=' || alias) FROM (SELECT * FROM jav_idol_alias ORDER BY jav_idol_id)`).Scan(&got); err != nil || got != "1=かな,2=Existing" {
		t.Fatalf("aliases=%q err=%v", got, err)
	}
}
