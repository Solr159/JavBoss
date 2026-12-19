package db

import (
	"context"
	"testing"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
)

func TestAutomaticJavMetadataDefersStudioAndSeriesToEnrichment(t *testing.T) {
	deps := newTestDependencies()
	for _, provider := range []metadata.Provider{
		metadata.ProviderJavBus, metadata.ProviderJavDB, metadata.ProviderJavDBAPI,
		metadata.ProviderAvmoo, metadata.ProviderAvsox, metadata.ProviderJavMenu,
		metadata.ProviderUnknown,
	} {
		t.Run(provider.String(), func(t *testing.T) {
			gdb := openTestDB(deps, t)
			ctx := context.Background()
			info := &metadata.JavInfo{Code: "STUDIO-001", ReleaseUnix: 1704067200, Title: "Title", Studio: "Scraped Studio", Series: "Scraped Series", Provider: provider}
			rec, err := deps.store.SaveJavInfo(ctx, info)
			if err != nil {
				t.Fatal(err)
			}
			if rec.StudioID != nil || rec.SeriesID != nil {
				t.Fatal("automatic save filled studio or series")
			}
			var count int64
			if err := gdb.Model(&models.JavStudio{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("automatic save created studio: count=%d err=%v", count, err)
			}
			if err := gdb.Model(&models.JavSeries{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("automatic save created series: count=%d err=%v", count, err)
			}
			if updated, err := deps.store.UpdateJavSeriesIfMissing(ctx, enrichmentItem(*rec), "Background Series"); err != nil || !updated {
				t.Fatalf("fill series: updated=%v err=%v", updated, err)
			}
			if updated, err := deps.store.UpdateJavStudioIfMissing(ctx, rec.ID, "Scanner Studio"); err != nil || !updated {
				t.Fatalf("fill studio: updated=%v err=%v", updated, err)
			}
			info.Studio = "Replacement Studio"
			info.Series = "Replacement Series"
			if _, err := deps.store.SaveJavInfo(ctx, info); err != nil {
				t.Fatal(err)
			}
			assertJavStudio(t, gdb, info.Code, "Scanner Studio")
			assertJavSeries(t, gdb, info.Code, "Background Series")
			if err := gdb.Model(&models.JavSeries{}).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("refresh created unwanted series: count=%d err=%v", count, err)
			}
			if err := gdb.Model(&models.JavStudio{}).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("refresh created unwanted studio: count=%d err=%v", count, err)
			}
		})
	}
}

func TestManualJavMetadataSavesAndUpdatesStudioAndSeries(t *testing.T) {
	deps := newTestDependencies()
	for _, provider := range []metadata.Provider{metadata.ProviderUser, metadata.ProviderManualScrape} {
		t.Run(provider.String(), func(t *testing.T) {
			gdb := openTestDB(deps, t)
			info := &metadata.JavInfo{Code: "STUDIO-001", Title: "Title", Studio: "Manual Studio", Series: "Manual Series", Provider: provider}
			if _, err := deps.store.SaveJavInfo(context.Background(), info); err != nil {
				t.Fatal(err)
			}
			assertJavStudio(t, gdb, info.Code, "Manual Studio")
			assertJavSeries(t, gdb, info.Code, "Manual Series")
			info.Studio = "Edited Studio"
			info.Series = "Edited Series"
			if _, err := deps.store.SaveJavInfo(context.Background(), info); err != nil {
				t.Fatal(err)
			}
			assertJavStudio(t, gdb, info.Code, "Edited Studio")
			assertJavSeries(t, gdb, info.Code, "Edited Series")
		})
	}
}

func TestNoSeriesBlocksInFlightEnrichmentUntilReset(t *testing.T) {
	deps := newTestDependencies()
	conn := openTestDB(deps, t)
	ctx := t.Context()
	row := models.Jav{Code: "TEST-002", ReleaseUnix: 1704067200}
	if err := conn.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	pending, err := deps.store.ListJavsMissingSeries(ctx)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending=%v error=%v", pending, err)
	}
	for _, confirmed := range []bool{true, false} {
		saved, err := deps.store.UpdateJav(ctx, row.ID, JavUpdateInput{NoSeries: &confirmed}, nil)
		if err != nil || saved.NoSeries != confirmed || saved.SeriesID != nil {
			t.Fatalf("saved=%v error=%v", saved, err)
		}
		candidates, err := deps.store.ListJavsMissingSeries(ctx)
		if err != nil || (len(candidates) == 0) != confirmed {
			t.Fatalf("candidates=%v error=%v", candidates, err)
		}
		updated, err := deps.store.UpdateJavSeriesIfMissing(ctx, pending[0], "Background Series")
		if err != nil || updated == confirmed {
			t.Fatalf("confirmed=%v updated=%v error=%v", confirmed, updated, err)
		}
		if confirmed {
			var count int64
			if err := conn.Model(&models.JavSeries{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("unexpected series count=%d error=%v", count, err)
			}
		}
	}
}
