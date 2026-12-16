package task

import (
	"strings"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentUsesPrimaryProviderForEachJav(test *testing.T) {
	const idolKey = testReleaseKey + "v4:jav:avsox:lookup_jav:"
	for _, task := range []struct {
		name       string
		uncensored bool
		field      string
		primary    string
		result     scrape.JavInfo
	}{
		{"censored series", false, "series", testReleaseKey + "v1:jav:avbase:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "AVBASE Series"}},
		{"uncensored series", true, "series", testReleaseKey + "v4:jav:avsox:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "AVSOX Series"}},
		{"uncensored idols", true, "idols", idolKey, scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"AVSOX Idol"}}},
		{"censored idols", false, "idols", testReleaseKey + "v1:jav:avbase:lookup_jav:", scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"AVBASE Idol"}}},
	} {
		test.Run(task.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{}}
			var rows []models.Jav
			for _, code := range []string{"ORDER-001", "ORDER-002"} {
				row := models.Jav{ReleaseUnix: testReleaseUnix, Code: code, IsUncensored: &task.uncensored}
				if err := gdb.Create(&row).Error; err != nil {
					test.Fatal(err)
				}
				rows = append(rows, row)
				cache.values[task.primary+code] = task.result
			}
			scrape.SetCache(cache)
			test.Cleanup(func() { scrape.SetCache(nil) })
			for _, row := range rows {
				if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), task.field, scrape.LookupJavByCodeAndDate); err != nil {
					test.Fatal(err)
				}
			}
			if len(cache.keys) != 2 {
				test.Fatalf("lookups=%v, want one provider per JAV", cache.keys)
			}
			// A primary hit must skip every fallback.
			for _, key := range cache.keys {
				if !strings.HasPrefix(key, task.primary) {
					test.Fatalf("unexpected provider lookup: %s", key)
				}
				code := strings.TrimPrefix(key, task.primary)
				var got models.Jav
				if err := gdb.Preload("Series").Preload("Idols").Where("code = ?", code).First(&got).Error; err != nil {
					test.Fatal(err)
				}
				if task.result.Series != "" {
					if got.Series == nil || got.Series.Name != task.result.Series {
						test.Fatalf("series not filled: %+v", got.Series)
					}
				} else if len(got.Idols) != 1 || got.Idols[0].Name != task.result.Actors[0] {
					test.Fatalf("idols not filled: %+v", got.Idols)
				}
			}
		})
	}
}
