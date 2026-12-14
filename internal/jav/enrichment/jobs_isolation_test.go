package enrichment

import (
	"context"
	"sync"
	"testing"
	"time"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentUsesDefaultStoreAndRestoresTestOverride(t *testing.T) {
	first := newTestDependencies()
	firstDB := openEnrichmentTestDB(first, t)
	if err := firstDB.Create(&models.Jav{ReleaseUnix: testReleaseUnix, ID: 1, Code: "SER-001"}).Error; err != nil {
		t.Fatal(err)
	}
	enrich := func(t *testing.T, name string) {
		t.Helper()
		if err := enrichCensoredSeries(t.Context(), func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
			return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: name}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("temporary database", func(t *testing.T) {
		second := newTestDependencies()
		secondDB := openEnrichmentTestDB(second, t)
		if err := secondDB.Create(&models.Jav{ReleaseUnix: testReleaseUnix, ID: 1, Code: "SER-001"}).Error; err != nil {
			t.Fatal(err)
		}
		enrich(t, "temporary")
		var got models.Jav
		if err := secondDB.Preload("Series").First(&got, 1).Error; err != nil {
			t.Fatal(err)
		}
		if got.Series == nil || got.Series.Name != "temporary" {
			t.Fatalf("temporary database not enriched: %+v", got.Series)
		}
	})
	enrich(t, "application")
	var got models.Jav
	if err := firstDB.Preload("Series").First(&got, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got.Series == nil || got.Series.Name != "application" {
		t.Fatalf("default store was not restored: %+v", got.Series)
	}
}

func TestSlowUncensoredProviderDoesNotBlockCensoredEnrichment(t *testing.T) {
	deps := newTestDependencies()
	for _, task := range []struct {
		name       string
		censored   func(context.Context) error
		uncensored func(context.Context) error
		filled     func(models.Jav) bool
	}{
		{"studio", EnrichCensoredStudios, EnrichUncensoredStudios, func(row models.Jav) bool { return row.StudioID != nil }},
		{"series", EnrichCensoredSeries, EnrichUncensoredSeries, func(row models.Jav) bool { return row.SeriesID != nil }},
		{"idol", EnrichCensoredIdols, EnrichUncensoredIdols, func(row models.Jav) bool { return len(row.Idols) != 0 }},
	} {
		t.Run(task.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(deps, t)
			uncensored, censored := true, false
			rows := []models.Jav{
				{ReleaseUnix: testReleaseUnix, Code: "UNC-001", IsUncensored: &uncensored},
				{ReleaseUnix: testReleaseUnix, Code: "CEN-001", IsUncensored: &censored},
				{ReleaseUnix: testReleaseUnix, Code: "UNKNOWN-001"},
			}
			if err := gdb.Create(&rows).Error; err != nil {
				t.Fatal(err)
			}
			started, release := make(chan struct{}), make(chan struct{})
			var startedOnce sync.Once
			cache := &metadataLookupCache{
				values: map[string]scrape.JavInfo{
					testReleaseKey + "v4:jav:avsox:lookup_jav:UNC-001":           {ReleaseUnix: testReleaseUnix, Studio: "Uncensored Studio", Series: "Uncensored Series", Actors: []string{"Uncensored Idol"}},
					testReleaseKey + "v4:jav:javdatabase:lookup_jav:CEN-001":     {ReleaseUnix: testReleaseUnix, Studio: "Censored Studio", Series: "Censored Series", Actors: []string{"Censored Idol"}},
					testReleaseKey + "v4:jav:javdatabase:lookup_jav:UNKNOWN-001": {ReleaseUnix: testReleaseUnix, Studio: "Unknown Studio", Series: "Unknown Series", Actors: []string{"Unknown Idol"}},
				},
				beforeGet: func(key string) {
					if key == testReleaseKey+"v4:jav:avsox:lookup_jav:UNC-001" {
						startedOnce.Do(func() { close(started) })
						<-release
					}
				},
			}
			for _, code := range []string{"CEN-001", "UNKNOWN-001"} {
				cache.values[testReleaseKey+"v5:jav:javmenu:lookup_jav:"+code] = cache.values[testReleaseKey+"v4:jav:javdatabase:lookup_jav:"+code]
				cache.values[testReleaseKey+"v1:jav:avbase:lookup_jav:"+code] = cache.values[testReleaseKey+"v4:jav:javdatabase:lookup_jav:"+code]
			}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			uncensoredDone := make(chan error, 1)
			censoredDone := make(chan error, 1)
			var workers sync.WaitGroup
			// Always unblock and join workers before restoring the metadata cache.
			defer func() {
				close(release)
				cancel()
				workers.Wait()
			}()
			workers.Add(1)
			go func() {
				defer workers.Done()
				uncensoredDone <- task.uncensored(ctx)
			}()
			select {
			case <-started:
			case err := <-uncensoredDone:
				t.Fatalf("uncensored enrichment finished before AVSOX lookup: %v", err)
			case <-ctx.Done():
				t.Fatal("AVSOX lookup did not start")
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				censoredDone <- task.censored(ctx)
			}()
			select {
			case err := <-censoredDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("censored enrichment blocked behind AVSOX")
			}
			for i, row := range rows {
				var got models.Jav
				if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
					t.Fatal(err)
				}
				if task.filled(got) != (i != 0) {
					t.Fatalf("unexpected enrichment while AVSOX is blocked: %+v", got)
				}
			}
		})
	}
}
