package enrichment

import (
	"context"
	"strings"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentPrefersJPHooForEachJav(t *testing.T) {
	const primary = testReleaseKey + "v3:jav:jphoo:lookup_jav:"
	deps := newTestDependencies()
	for _, task := range []struct {
		name       string
		uncensored bool
		run        func(context.Context) error
		result     scrape.JavInfo
	}{
		{"censored series", false, EnrichCensoredSeries, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "JPHoo Series"}},
		{"uncensored series", true, EnrichUncensoredSeries, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "JPHoo Series"}},
		{"uncensored idols", true, EnrichUncensoredIdols, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"JPHoo Idol"}}},
		{"censored idols", false, EnrichCensoredIdols, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"JPHoo Idol"}}},
	} {
		t.Run(task.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(deps, t)
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{}}
			for _, code := range []string{"ORDER-001", "ORDER-002"} {
				row := models.Jav{ReleaseUnix: testReleaseUnix, Code: code, IsUncensored: &task.uncensored}
				if err := gdb.Create(&row).Error; err != nil {
					t.Fatal(err)
				}
				cache.values[primary+code] = task.result
			}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			if err := task.run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(cache.keys) != 2 {
				t.Fatalf("lookups=%v, want one provider per JAV", cache.keys)
			}
			// Candidate order is shuffled; a JPHoo hit must skip every fallback.
			for _, key := range cache.keys {
				if !strings.HasPrefix(key, primary) {
					t.Fatalf("unexpected provider lookup: %s", key)
				}
				code := strings.TrimPrefix(key, primary)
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
