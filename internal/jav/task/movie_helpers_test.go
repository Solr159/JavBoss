package task

import (
	"encoding/json"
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

func (cache *metadataLookupCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	if cache.beforeGet != nil {
		cache.beforeGet(key)
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.keys = append(cache.keys, key)
	info, ok := cache.values[key]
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

func (cache *metadataLookupCache) Set(string, []byte, time.Time) error {
	return nil
}

func movieTestBatch(test *testing.T) (*Batch, *gorm.DB) {
	test.Helper()
	conn := openTaskDB(test)
	return &Batch{store: db.NewStore(conn)}, conn
}

func movieItem(row models.Jav) db.JavEnrichmentItem {
	return db.JavEnrichmentItem{ID: row.ID, Code: row.Code, ReleaseUnix: row.ReleaseUnix, StudioID: row.StudioID, SeriesID: row.SeriesID, IsUncensored: row.IsUncensored}
}
