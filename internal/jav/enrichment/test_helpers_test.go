package enrichment

import (
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"

	"gorm.io/gorm"
)

const (
	testReleaseUnix = 1704067200 // 2024-01-01 UTC
	testReleaseKey  = "release:v2:2024-01-01:"
)

type metadataLookupCache struct {
	mu        sync.Mutex
	beforeGet func(string)
	values    map[string]scrape.JavInfo
	keys      []string
}

func (c *metadataLookupCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	if c.beforeGet != nil {
		c.beforeGet(key)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys = append(c.keys, key)
	info, ok := c.values[key]
	if !ok {
		return []byte(`{"status":"not_found"}`), true, nil
	}
	raw, err := json.Marshal(struct {
		Status string         `json:"status"`
		Data   scrape.JavInfo `json:"data"`
	}{
		Status: "hit",
		Data:   info,
	})
	return raw, true, err
}

func (c *metadataLookupCache) Set(string, []byte, time.Time) error {
	return nil
}

func openEnrichmentTestDB(deps *testDependencies, t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := db.Open(filepath.Join(t.TempDir(), "studios.db"))
	if err != nil {
		t.Fatal(err)
	}

	deps.database = gdb
	deps.bindDatabase(t)

	t.Cleanup(func() {

		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return gdb
}

func movieItem(row models.Jav) db.JavEnrichmentItem {
	return db.JavEnrichmentItem{ID: row.ID, Code: row.Code, ReleaseUnix: row.ReleaseUnix, StudioID: row.StudioID, SeriesID: row.SeriesID, IsUncensored: row.IsUncensored}
}
