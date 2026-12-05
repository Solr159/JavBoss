package enrichment

import (
	"context"
	"strings"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentUsesRemainingProviderForEachJav(t *testing.T) {
	deps := newTestDependencies()
	for _, task := range []struct {
		name       string
		uncensored bool
		run        func(context.Context) error
		fallback   string
		result     scrape.JavInfo
	}{
		{"censored series", false, EnrichCensoredSeries, "v2:jav:javmenu:lookup_jav:", scrape.JavInfo{Series: "Fallback Series"}},
		{"uncensored series", true, EnrichUncensoredSeries, "v4:jav:avsox:lookup_jav:", scrape.JavInfo{Series: "Fallback Series"}},
		{"uncensored idols", true, EnrichUncensoredIdols, "v4:jav:avsox:lookup_jav:", scrape.JavInfo{Actors: []string{"Fallback Idol"}}},
		{"censored idols", false, EnrichCensoredIdols, "v3:jav:jphoo:lookup_jav:", scrape.JavInfo{Actors: []string{"JPHoo Idol"}}},
	} {
		t.Run(task.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(deps, t)
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{}}
			for _, code := range []string{"ORDER-001", "ORDER-002"} {
				row := models.Jav{Code: code, IsUncensored: &task.uncensored}
				if err := gdb.Create(&row).Error; err != nil {
					t.Fatal(err)
				}
				cache.values[task.fallback+code] = task.result
			}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			if err := task.run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(cache.keys) != 2 {
				t.Fatalf("lookups=%v, want one provider per JAV", cache.keys)
			}
			// Candidate order is shuffled; each JAV uses only its remaining provider.
			for _, key := range cache.keys {
				if !strings.HasPrefix(key, task.fallback) {
					t.Fatalf("unexpected provider lookup: %s", key)
				}
				code := strings.TrimPrefix(key, task.fallback)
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
