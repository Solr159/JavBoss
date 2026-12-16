//go:build integration

package task

import (
	"path/filepath"
	"testing"
	"time"

	"javboss/internal/cache"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestR18DevStudioLive(test *testing.T) {
	batch, gdb := movieTestBatch(test)
	kv, err := cache.OpenSQLiteKV(filepath.Join(test.TempDir(), "lookup.db"))
	if err != nil {
		test.Fatal(err)
	}
	defer kv.Close()
	scrape.SetCache(kv)
	defer scrape.SetCache(nil)
	censored := false
	row := models.Jav{Code: "IPX-536", Title: "Original", ReleaseUnix: time.Date(2020, 9, 12, 0, 0, 0, 0, time.UTC).Unix(), IsUncensored: &censored}
	if err := gdb.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "studio", scrape.LookupJavByCodeAndDate); err != nil {
		test.Fatal(err)
	}
	if _, ok, err := kv.Get("release:v2:2020-09-12:v3:jav:r18dev:lookup_jav:IPX-536", time.Now()); err != nil || !ok {
		test.Fatalf("missing R18.dev fallback in lookup cache: %v", err)
	}
	var got models.Jav
	if err := gdb.Preload("Studio").First(&got, row.ID).Error; err != nil {
		test.Fatal(err)
	}
	if got.Studio == nil || got.Studio.Name != "Idea Pocket" || got.Title != row.Title || got.ReleaseUnix != row.ReleaseUnix || got.SeriesID != nil {
		test.Fatalf("unexpected studio enrichment: %+v", got)
	}
}
