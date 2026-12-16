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

func TestAVBaseEnrichmentLive(t *testing.T) {
	b, gdb := movieTestBatch(t)
	kv, err := cache.OpenSQLiteKV(filepath.Join(t.TempDir(), "lookup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer kv.Close()
	scrape.SetCache(kv)
	defer scrape.SetCache(nil)
	censored := false
	row := models.Jav{Code: "SSIS-497", Title: "Original", ReleaseUnix: time.Date(2022, 8, 23, 0, 0, 0, 0, time.UTC).Unix(), IsUncensored: &censored}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := b.fillMovieMetadata(t.Context(), movieItem(row), "idols", scrape.LookupJavByCodeAndDate); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := kv.Get("release:v2:2022-08-23:v1:jav:avbase:lookup_jav:SSIS-497", time.Now()); err != nil || !ok {
		t.Fatalf("actor job did not cache the AVBASE lookup: %v", err)
	}
	info, err := scrape.LookupJavByCodeAndDate(t.Context(), row.Code, scrape.ProviderAVBase, row.ReleaseUnix)
	if err != nil || info == nil || info.Series == "" || len(info.Actors) == 0 {
		t.Fatalf("AVBASE lookup incomplete: %v", err)
	}
	var got models.Jav
	if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(got.Idols) != len(info.Actors) || got.Idols[0].Name != info.Actors[0] || got.SeriesID != nil {
		t.Fatal("actor job did not fill only actors")
	}
	if _, err := b.fillMovieMetadata(t.Context(), movieItem(row), "series", scrape.LookupJavByCodeAndDate); err != nil {
		t.Fatal(err)
	}
	var updated models.Jav
	if err := gdb.Preload("Series").Preload("Idols").First(&updated, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Series == nil || updated.Series.Name != info.Series || updated.Title != row.Title || updated.StudioID != nil || len(updated.Idols) != len(got.Idols) {
		t.Fatal("series job did not fill only series")
	}
}
