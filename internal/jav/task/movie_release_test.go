package task

import (
	"strings"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichmentRequiresMatchingReleaseAcrossProviders(test *testing.T) {
	batch, gdb := movieTestBatch(test)
	uncensored := true
	rows := []models.Jav{
		{Code: "NO-DATE"},
		{Code: "IDOL-FALLBACK", ReleaseUnix: testReleaseUnix, IsUncensored: &uncensored},
		{Code: "NO-MATCH", ReleaseUnix: testReleaseUnix},
		{Code: "FALLBACK", ReleaseUnix: testReleaseUnix, IsUncensored: &uncensored},
		{Code: "STUDIO-ONLY", ReleaseUnix: testReleaseUnix},
		{Code: "SERIES-ONLY", ReleaseUnix: testReleaseUnix},
	}
	if err := gdb.Create(&rows).Error; err != nil {
		test.Fatal(err)
	}
	wrong := scrape.JavInfo{ReleaseUnix: testReleaseUnix - 11*86400, Studio: "Wrong Studio", Series: "Wrong Series", Actors: []string{"Wrong Idol"}}
	unknown := wrong
	unknown.ReleaseUnix = 0
	match := scrape.JavInfo{ReleaseUnix: testReleaseUnix + 10*86400, Studio: "Right Studio", Series: "Right Series", Actors: []string{"Right Idol"}}
	cache := &metadataLookupCache{values: map[string]scrape.JavInfo{
		testReleaseKey + "v4:jav:freejavbt:lookup_jav:IDOL-FALLBACK": match,
		testReleaseKey + "v8:jav:javbus:lookup_jav:SERIES-ONLY":      match,
		testReleaseKey + "v1:jav:avbase:lookup_jav:NO-MATCH":         wrong,
		testReleaseKey + "v5:jav:javmenu:lookup_jav:NO-MATCH":        unknown,
		testReleaseKey + "v4:jav:javdatabase:lookup_jav:NO-MATCH":    wrong,
		testReleaseKey + "v4:jav:freejavbt:lookup_jav:NO-MATCH":      wrong,
		testReleaseKey + "v8:jav:javbus:lookup_jav:NO-MATCH":         wrong,
		testReleaseKey + "v4:jav:avsox:lookup_jav:IDOL-FALLBACK":     unknown,
		testReleaseKey + "v4:jav:avsox:lookup_jav:FALLBACK":          match,
		testReleaseKey + "v8:jav:javbus:lookup_jav:FALLBACK":         wrong,
		testReleaseKey + "v4:jav:javdatabase:lookup_jav:STUDIO-ONLY": match,
		testReleaseKey + "v4:jav:freejavbt:lookup_jav:STUDIO-ONLY":   wrong,
	}}
	scrape.SetCache(cache)
	test.Cleanup(func() { scrape.SetCache(nil) })
	for _, row := range rows {
		for _, field := range []string{"idols", "series", "studio"} {
			if _, err := batch.fillMovieMetadata(test.Context(), movieItem(row), field, scrape.LookupJavByCodeAndDate); err != nil {
				test.Fatal(err)
			}
		}
	}
	for _, key := range cache.keys {
		if !strings.HasPrefix(key, testReleaseKey) || strings.HasSuffix(key, ":NO-DATE") || strings.Contains(key, ":avmoo:lookup_jav:") {
			test.Fatalf("unexpected lookup %s", key)
		}
	}
	for _, row := range rows {
		var got models.Jav
		if err := gdb.Preload("Studio").Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
			test.Fatal(err)
		}
		switch row.Code {
		case "IDOL-FALLBACK":
			if got.StudioID != nil || got.SeriesID != nil || len(got.Idols) != 1 || got.Idols[0].Name != match.Actors[0] {
				test.Fatalf("unexpected actor fallback: %+v", got)
			}
		case "FALLBACK":
			if got.Studio == nil || got.Studio.Name != match.Studio || got.Series == nil || got.Series.Name != match.Series || len(got.Idols) != 1 || got.Idols[0].Name != match.Actors[0] {
				test.Fatalf("matching fallback lost: %+v", got)
			}
		case "SERIES-ONLY":
			if got.Series == nil || got.Series.Name != match.Series || got.StudioID != nil || len(got.Idols) != 0 {
				test.Fatalf("unexpected JavBus result: %+v", got)
			}
		case "STUDIO-ONLY":
			if got.Studio == nil || got.Studio.Name != match.Studio || got.SeriesID != nil {
				test.Fatalf("unexpected studio or mismatched series: %+v", got)
			}
		default:
			if got.StudioID != nil || got.SeriesID != nil || len(got.Idols) != 0 {
				test.Fatalf("unexpected metadata: %+v", got)
			}
		}
	}
	var aliases int64
	if err := gdb.Model(&models.JavStudioAlias{}).Count(&aliases).Error; err != nil || aliases != 0 {
		test.Fatalf("mismatched studio aliases=%d err=%v", aliases, err)
	}
}
