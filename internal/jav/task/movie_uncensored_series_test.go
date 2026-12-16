package task

import (
	"reflect"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMovieUncensoredSeriesAvsox(test *testing.T) {
	uncensored, censored := true, false
	for _, tc := range []struct {
		name         string
		state        *bool
		missingField bool
		wantFilled   bool
	}{
		{name: "uncensored", state: &uncensored, wantFilled: true},
		{name: "AVSOX series empty", state: &uncensored, missingField: true},
		{name: "censored", state: &censored},
		{name: "unknown censor state"},
	} {
		test.Run(tc.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "UNC-001", Title: "Original", IsUncensored: tc.state}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{
				testReleaseKey + "v4:jav:avsox:lookup_jav:UNC-001": {ReleaseUnix: testReleaseUnix, Studio: "Unwanted Studio", Series: "AVSOX Series", Actors: []string{"AVSOX Idol"}, Title: "Unwanted title"},
			}}
			if tc.missingField {
				cache.values[testReleaseKey+"v4:jav:avsox:lookup_jav:UNC-001"] = scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "  ", Actors: []string{"Unwanted Idol"}}
			}
			scrape.SetCache(cache)
			test.Cleanup(func() { scrape.SetCache(nil) })
			if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "series", scrape.LookupJavByCodeAndDate); err != nil {
				test.Fatal(err)
			}
			var got models.Jav
			if err := gdb.Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
				test.Fatal(err)
			}
			if tc.wantFilled {
				if got.Series == nil || got.Series.Name != "AVSOX Series" {
					test.Fatalf("field not filled: %+v", got)
				}
			} else if got.SeriesID != nil {
				test.Fatalf("unexpected series enrichment: %+v", got)
			}
			if got.StudioID != nil || got.Title != row.Title || len(got.Idols) != 0 || !reflect.DeepEqual(got.IsUncensored, tc.state) {
				test.Fatalf("unrelated metadata changed: %+v", got)
			}
			var wantKeys []string
			if tc.state == &uncensored {
				wantKeys = []string{testReleaseKey + "v4:jav:avsox:lookup_jav:UNC-001"}
			} else {
				wantKeys = []string{testReleaseKey + "v1:jav:avbase:lookup_jav:UNC-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:UNC-001", testReleaseKey + "v4:jav:freejavbt:lookup_jav:UNC-001"}
			}
			if !reflect.DeepEqual(cache.keys, wantKeys) {
				test.Fatalf("lookups=%v, want %v", cache.keys, wantKeys)
			}
		})
	}
}
