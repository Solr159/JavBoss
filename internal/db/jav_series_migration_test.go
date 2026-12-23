package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestRemoveEnglishSeriesMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upgrade.db")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if err := goose.UpToContext(t.Context(), legacy, migrationDir, 202612140001); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
		INSERT INTO jav_studio(id,name) VALUES (1,'Studio'), (2,'Other');
		INSERT INTO jav_series(id,name,zh_name,is_english,studio_id) VALUES
			(1,'Shared','译名',0,1), (2,'Shared','',1,1), (3,'Hidden','',1,NULL);
		INSERT INTO jav(id,code,series_id,series_en_id,watched_ms) VALUES
			(1,'ABC-001',1,2,1200), (2,'ABC-002',NULL,3,500), (99,'OLD',NULL,NULL,0);
		DELETE FROM jav WHERE id = 99;
		INSERT INTO jav_scrape_movie_task(jav_id,status) VALUES (1,'success');
		INSERT INTO jav_favorite_group(id,entity_type,name) VALUES (1,'series','Favorites'), (2,'studio','Studios');
		INSERT INTO jav_favorite_map(jav_favorite_group_id,entity_type,entity_id) VALUES
			(1,'series',1), (1,'series',2), (2,'studio',2);
	`); err != nil {
		t.Fatal(err)
	}
	// 检查重建 jav 表时保留关联任务，后续刮削迁移会主动清空这些任务。
	if err := goose.UpToContext(t.Context(), legacy, migrationDir, 202612170001); err != nil {
		t.Fatal(err)
	}
	var tasks int
	if err := legacy.QueryRow("SELECT count(*) FROM jav_scrape_movie_task WHERE jav_id=1").Scan(&tasks); err != nil || tasks != 1 {
		t.Fatalf("scrape tasks after series migration: %d, err=%v", tasks, err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	upgraded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDBForSchemaCompare(t, upgraded)
	fresh, err := Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeDBForSchemaCompare(t, fresh)
	assertSchemaSnapshotEqual(t, loadSchemaSnapshot(t, upgraded), loadSchemaSnapshot(t, fresh))

	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT count(*) FROM jav_series", 1},
		{"SELECT count(*) FROM jav_series WHERE id=1 AND name='Shared' AND zh_name='译名' AND studio_id=1", 1},
		{"SELECT count(*) FROM jav WHERE id=1 AND series_id=1 AND watched_ms=1200", 1},
		{"SELECT count(*) FROM jav WHERE id=2 AND series_id IS NULL AND watched_ms=500", 1},
		{"SELECT count(*) FROM jav_scrape_movie_task", 0},
		{"SELECT count(*) FROM jav_favorite_map WHERE entity_type='series' AND entity_id=1", 1},
		{"SELECT count(*) FROM jav_favorite_map WHERE entity_type='studio' AND entity_id=2", 1},
		{"SELECT count(*) FROM jav_favorite_map", 2},
		{"SELECT seq FROM sqlite_sequence WHERE name='jav'", 99},
		{"SELECT count(*) FROM pragma_foreign_key_check", 0},
	} {
		var got int
		if err := upgraded.Raw(check.query).Scan(&got).Error; err != nil || got != check.want {
			t.Errorf("%s: got %d, want %d, err=%v", check.query, got, check.want, err)
		}
	}
}
