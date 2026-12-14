package enrichment

import (
	"context"
	"reflect"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichUncensoredIdolsAvsoxFallback(t *testing.T) {
	deps := newTestDependencies()
	uncensored, censored := true, false
	for _, tc := range []struct {
		name         string
		state        *bool
		missingField bool
		fc2          bool
		wantFilled   bool
	}{
		{name: "uncensored JPHoo not found", state: &uncensored, wantFilled: true},
		{name: "uncensored JPHoo field empty", state: &uncensored, missingField: true, wantFilled: true},
		{name: "FC2 uses only AVSOX", state: &uncensored, fc2: true, wantFilled: true},
		{name: "censored", state: &censored},
		{name: "unknown censor state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(deps, t)
			code := "UNC-001"
			if tc.fc2 {
				code = "FC2-PPV-1234567"
			}
			avsoxKey := testReleaseKey + "v4:jav:avsox:lookup_jav:" + code
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: code, Title: "Original", IsUncensored: tc.state}
			if err := gdb.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{
				avsoxKey: {ReleaseUnix: testReleaseUnix, Studio: "Unwanted Studio", Series: "AVSOX Series", Actors: []string{"AVSOX Idol"}, Title: "Unwanted title"},
			}}
			if tc.missingField {
				cache.values[testReleaseKey+"v3:jav:jphoo:lookup_jav:UNC-001"] = scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "Unwanted Series", Actors: []string{"", "  "}}
			}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			if err := EnrichUncensoredIdols(context.Background()); err != nil {
				t.Fatal(err)
			}
			var got models.Jav
			if err := gdb.Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
				t.Fatal(err)
			}
			if tc.wantFilled {
				if len(got.Idols) != 1 || got.Idols[0].Name != "AVSOX Idol" {
					t.Fatalf("field not filled: %+v", got)
				}
			} else if len(got.Idols) != 0 {
				t.Fatalf("unexpected enrichment for non-uncensored JAV: %+v", got)
			}
			if got.StudioID != nil || got.Title != row.Title || got.SeriesID != nil || !reflect.DeepEqual(got.IsUncensored, tc.state) {
				t.Fatalf("unrelated metadata changed: %+v", got)
			}
			var wantKeys []string
			if tc.fc2 {
				wantKeys = []string{avsoxKey}
			} else if tc.wantFilled {
				wantKeys = []string{testReleaseKey + "v3:jav:jphoo:lookup_jav:UNC-001", avsoxKey}
			}
			if !reflect.DeepEqual(cache.keys, wantKeys) {
				t.Fatalf("lookups=%v, want %v", cache.keys, wantKeys)
			}
			if tc.wantFilled {
				cache.keys = nil
				if err := EnrichUncensoredIdols(context.Background()); err != nil {
					t.Fatal(err)
				}
				if len(cache.keys) != 0 {
					t.Fatalf("filled field looked up again: %v", cache.keys)
				}
			}
		})
	}
}
