package task

import (
	"reflect"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMovieUncensoredIdolsFreeJavBTFallback(test *testing.T) {
	uncensored, censored := true, false
	for _, tc := range []struct {
		name         string
		state        *bool
		missingField bool
		fc2          bool
		wantFilled   bool
	}{
		{name: "uncensored AVSOX not found", state: &uncensored, wantFilled: true},
		{name: "uncensored AVSOX field empty", state: &uncensored, missingField: true, wantFilled: true},
		{name: "FC2 also falls back to FreeJavBT", state: &uncensored, fc2: true, wantFilled: true},
		{name: "censored", state: &censored},
		{name: "unknown censor state"},
	} {
		test.Run(tc.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			code := "UNC-001"
			if tc.fc2 {
				code = "FC2-PPV-1234567"
			}
			avsoxKey := testReleaseKey + "v4:jav:avsox:lookup_jav:" + code
			freeKey := testReleaseKey + "v4:jav:freejavbt:lookup_jav:" + code
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: code, Title: "Original", IsUncensored: tc.state}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{
				freeKey: {ReleaseUnix: testReleaseUnix, Studio: "Unwanted Studio", Series: "FreeJavBT Series", Actors: []string{"FreeJavBT Idol"}, Title: "Unwanted title"},
			}}
			if tc.missingField {
				cache.values[avsoxKey] = scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "Unwanted Series", Actors: []string{"", "  "}}
			}
			scrape.SetCache(cache)
			test.Cleanup(func() { scrape.SetCache(nil) })
			if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "idols", scrape.LookupJavByCodeAndDate); err != nil {
				test.Fatal(err)
			}
			var got models.Jav
			if err := gdb.Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
				test.Fatal(err)
			}
			if tc.wantFilled {
				if len(got.Idols) != 1 || got.Idols[0].Name != "FreeJavBT Idol" {
					test.Fatalf("field not filled: %+v", got)
				}
			} else if len(got.Idols) != 0 {
				test.Fatalf("unexpected enrichment for non-uncensored JAV: %+v", got)
			}
			if got.StudioID != nil || got.Title != row.Title || got.SeriesID != nil || !reflect.DeepEqual(got.IsUncensored, tc.state) {
				test.Fatalf("unrelated metadata changed: %+v", got)
			}
			var wantKeys []string
			if tc.fc2 {
				wantKeys = []string{testReleaseKey + "v4:jav:airav:lookup_jav:" + code, freeKey}
			} else if tc.wantFilled {
				wantKeys = []string{avsoxKey, freeKey}
			} else {
				wantKeys = []string{testReleaseKey + "v1:jav:avbase:lookup_jav:UNC-001"}
			}
			if !reflect.DeepEqual(cache.keys, wantKeys) {
				test.Fatalf("lookups=%v, want %v", cache.keys, wantKeys)
			}
		})
	}
}
