package enrichment

import (
	"context"
	"strings"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentUsesPrimaryProviderForEachJav(t *testing.T) {
	const idolKey = testReleaseKey + "v4:jav:avsox:lookup_jav:"
	deps := newTestDependencies()
	for _, task := range []struct {
		name       string
		uncensored bool
		run        func(context.Context) error
		primary    string
		result     scrape.JavInfo
	}{
		{"censored series", false, EnrichCensoredSeries, testReleaseKey + "v1:jav:avbase:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "AVBASE Series"}},
		{"uncensored series", true, EnrichUncensoredSeries, testReleaseKey + "v4:jav:avsox:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "AVSOX Series"}},
		{"uncensored idols", true, EnrichUncensoredIdols, idolKey, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"AVSOX Idol"}}},
		{"censored idols", false, EnrichCensoredIdols, testReleaseKey + "v1:jav:avbase:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"AVBASE Idol"}}},
	} {
		t.Run(task.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(deps, t)
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{}}
			for _, code := range []string{"ORDER-001", "ORDER-002"} {
				row := models.Jav{ReleaseUnix: testReleaseUnix, Code: code, IsUncensored: &task.uncensored}
				if err := gdb.Create(&row).Error; err != nil {
					t.Fatal(err)
				}
				cache.values[task.primary+code] = task.result
			}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			if err := task.run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(cache.keys) != 2 {
				t.Fatalf("lookups=%v, want one provider per JAV", cache.keys)
			}
			// Candidate order is shuffled; a primary hit must skip every fallback.
			for _, key := range cache.keys {
				if !strings.HasPrefix(key, task.primary) {
					t.Fatalf("unexpected provider lookup: %s", key)
				}
				code := strings.TrimPrefix(key, task.primary)
				var got models.Jav
				if err := gdb.Preload("Series").Preload("Idols").Where("code = ?", code).First(&got).Error; err != nil {
					t.Fatal(err)
				}
				if task.result.Series != "" {
					if got.Series == nil || got.Series.Name != task.result.Series {
						t.Fatalf("series not filled: %+v", got.Series)
					}
				} else if len(got.Idols) != 1 || got.Idols[0].Name != task.result.Actors[0] {
					t.Fatalf("idols not filled: %+v", got.Idols)
				}
			}
		})
	}
}
