package task

import (
	"context"
	"sync"
	"testing"
	"time"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestMovieMetadataUsesBatchStore(t *testing.T) {
	taskDB(t) // Install a different default store.
	b, gdb := movieTestBatch(t)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "SER-001"}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := b.fillMovieMetadata(t.Context(), movieItem(row), "series", func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		return &scrape.JavInfo{Series: "Batch Series"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	var got models.Jav
	if err := gdb.Preload("Series").First(&got, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Series == nil || got.Series.Name != "Batch Series" {
		t.Fatalf("batch store not enriched: %+v", got.Series)
	}
}

func TestSlowUncensoredProviderDoesNotBlockCensoredEnrichment(t *testing.T) {
	for _, task := range []struct {
		name   string
		filled func(models.Jav) bool
	}{
		{"studio", func(row models.Jav) bool { return row.StudioID != nil }},
		{"series", func(row models.Jav) bool { return row.SeriesID != nil }},
		{"idols", func(row models.Jav) bool { return len(row.Idols) != 0 }},
	} {
		t.Run(task.name, func(t *testing.T) {
			b, gdb := movieTestBatch(t)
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
				_, err := b.fillMovieMetadata(ctx, movieItem(rows[0]), task.name, scrape.LookupJavByCodeAndDate)
				uncensoredDone <- err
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
				for _, row := range rows[1:] {
					if _, err := b.fillMovieMetadata(ctx, movieItem(row), task.name, scrape.LookupJavByCodeAndDate); err != nil {
						censoredDone <- err
						return
					}
				}
				censoredDone <- nil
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
