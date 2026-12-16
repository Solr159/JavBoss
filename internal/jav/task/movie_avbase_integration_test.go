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

func TestAVBaseEnrichmentLive(test *testing.T) {
	batch, gdb := movieTestBatch(test)
	kv, err := cache.OpenSQLiteKV(filepath.Join(test.TempDir(), "lookup.db"))
	if err != nil {
		test.Fatal(err)
	}
	defer kv.Close()
	scrape.SetCache(kv)
	defer scrape.SetCache(nil)
	censored := false
	row := models.Jav{Code: "SSIS-497", Title: "Original", ReleaseUnix: time.Date(2022, 8, 23, 0, 0, 0, 0, time.UTC).Unix(), IsUncensored: &censored}
	if err := gdb.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "idols", scrape.LookupJavByCodeAndDate); err != nil {
		test.Fatal(err)
	}
	if _, ok, err := kv.Get("release:v2:2022-08-23:v1:jav:avbase:lookup_jav:SSIS-497", time.Now()); err != nil || !ok {
		test.Fatalf("actor job did not cache the AVBASE lookup: %v", err)
	}
	info, err := scrape.LookupJavByCodeAndDate(test.Context(), row.Code, scrape.ProviderAVBase, row.ReleaseUnix)
	if err != nil || info == nil || info.Series == "" || len(info.Actors) == 0 {
		test.Fatalf("AVBASE lookup incomplete: %v", err)
	}
	var got models.Jav
	if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
		test.Fatal(err)
	}
	if len(got.Idols) != len(info.Actors) || got.Idols[0].Name != info.Actors[0] || got.SeriesID != nil {
		test.Fatal("actor job did not fill only actors")
	}
	if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "series", scrape.LookupJavByCodeAndDate); err != nil {
		test.Fatal(err)
	}
	var updated models.Jav
	if err := gdb.Preload("Series").Preload("Idols").First(&updated, row.ID).Error; err != nil {
		test.Fatal(err)
	}
	if updated.Series == nil || updated.Series.Name != info.Series || updated.Title != row.Title || updated.StudioID != nil || len(updated.Idols) != len(got.Idols) {
		test.Fatal("series job did not fill only series")
	}
}
