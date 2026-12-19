package task

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMovieCensoredSeriesJavMenuFallback(test *testing.T) {
	uncensored, censored := true, false
	for _, tc := range []struct {
		name     string
		state    *bool
		avbase   *scrape.JavInfo
		existing bool
		want     string
		wantKeys []string
	}{
		{"AVBASE not found", &censored, nil, false, "Menu Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001"}},
		{"AVBASE series empty", &censored, &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "  "}, false, "Menu Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001"}},
		{"AVBASE release mismatch", &censored, &scrape.JavInfo{ReleaseUnix: testReleaseUnix - 11*86400, Series: "Wrong series"}, false, "Menu Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001"}},
		{"AVBASE preferred", &censored, &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "AVBASE Series"}, false, "AVBASE Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001"}},
		{"unknown censor state", nil, nil, false, "Menu Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001"}},
		{"uncensored uses AVSOX", &uncensored, nil, false, "", []string{testReleaseKey + "v4:jav:avsox:lookup_jav:SER-001"}},
		{"existing series preserved", &censored, nil, true, "Existing Series", []string{testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001", testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001"}},
	} {
		test.Run(tc.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			studio := models.JavStudio{Name: "Existing Studio"}
			if err := gdb.Create(&studio).Error; err != nil {
				test.Fatal(err)
			}
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "SER-001", Title: "Original", StudioID: &studio.ID, IsUncensored: tc.state}
			if tc.existing {
				series := models.JavSeries{Name: "Existing Series"}
				if err := gdb.Create(&series).Error; err != nil {
					test.Fatal(err)
				}
				row.SeriesID = &series.ID
			}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			cache := &metadataLookupCache{values: map[string]scrape.JavInfo{
				testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001": {ReleaseUnix: testReleaseUnix, Series: " Menu Series ", Studio: "Unwanted Studio", Title: "Unwanted", Actors: []string{"Unwanted Idol"}},
			}}
			if tc.avbase != nil {
				cache.values[testReleaseKey+"v1:jav:avbase:lookup_jav:SER-001"] = *tc.avbase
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
			if tc.want == "" {
				if got.SeriesID != nil {
					test.Fatalf("unexpected series: %+v", got.Series)
				}
			} else if got.Series == nil || got.Series.Name != tc.want {
				test.Fatalf("series=%+v, want %q", got.Series, tc.want)
			}
			if got.Title != row.Title || !reflect.DeepEqual(got.StudioID, row.StudioID) || !reflect.DeepEqual(got.IsUncensored, row.IsUncensored) || len(got.Idols) != 0 {
				test.Fatalf("unrelated metadata changed: %+v", got)
			}
			if !reflect.DeepEqual(cache.keys, tc.wantKeys) {
				test.Fatalf("lookups=%v, want %v", cache.keys, tc.wantKeys)
			}
		})
	}
}

func TestFillMovieCensoredSeriesJavBusFallback(test *testing.T) {
	for _, tc := range []struct {
		name         string
		info         map[scrape.Provider]*scrape.JavInfo
		errs         map[scrape.Provider]error
		wantNoSeries bool
		wantSeries   string
		wantCalls    int
	}{
		{name: "all matched without series", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderJavBus: {Series: "  "}}, wantNoSeries: true, wantCalls: 3},
		{name: "AVBASE missing", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderAVBase: nil, scrape.ProviderJavBus: {}}, wantCalls: 3},
		{name: "menu not found", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderJavBus: {}}, errs: map[scrape.Provider]error{scrape.ProviderJavMenu: scrape.ErrNotFound}, wantCalls: 3},
		{name: "first two matched without series", wantSeries: "JavBus Series", wantCalls: 3},
		{name: "AVBASE preferred", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderAVBase: {Series: "AVBASE Series"}}, wantSeries: "AVBASE Series", wantCalls: 1},
		{name: "menu preferred", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderJavMenu: {Series: "Menu Series"}}, wantSeries: "Menu Series", wantCalls: 2},
		{name: "both not found", errs: map[scrape.Provider]error{scrape.ProviderAVBase: scrape.ErrNotFound, scrape.ProviderJavMenu: scrape.ErrNotFound}, wantSeries: "JavBus Series", wantCalls: 3},
		{name: "AVBASE failed", errs: map[scrape.Provider]error{scrape.ProviderAVBase: errors.New("request failed")}, wantSeries: "JavBus Series", wantCalls: 3},
		{name: "menu failed", errs: map[scrape.Provider]error{scrape.ProviderJavMenu: errors.New("request failed")}, wantSeries: "JavBus Series", wantCalls: 3},
		{name: "both returned nil", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderAVBase: nil, scrape.ProviderJavMenu: nil}, wantSeries: "JavBus Series", wantCalls: 3},
		{name: "JavBus nil", info: map[scrape.Provider]*scrape.JavInfo{scrape.ProviderJavBus: nil}, wantCalls: 3},
		{name: "JavBus not found", errs: map[scrape.Provider]error{scrape.ProviderJavBus: scrape.ErrNotFound}, wantCalls: 3},
		{name: "JavBus failed", errs: map[scrape.Provider]error{scrape.ProviderJavBus: errors.New("request failed")}, wantCalls: 3},
	} {
		test.Run(tc.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			censored := false
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "SER-001", Title: "Original", IsUncensored: &censored}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			results := map[scrape.Provider]*scrape.JavInfo{
				scrape.ProviderAVBase:  {Code: "SER-001"},
				scrape.ProviderJavMenu: {Series: "  "},
				scrape.ProviderJavBus:  {Series: " JavBus Series ", Studio: "Unwanted Studio", Title: "Unwanted Title", Actors: []string{"Unwanted Idol"}},
			}
			for provider, info := range tc.info {
				results[provider] = info
			}
			var calls []scrape.Provider
			data, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "series", func(_ context.Context, code string, provider scrape.Provider, _ int64) (*scrape.JavInfo, error) {
				if code != row.Code {
					test.Fatalf("code=%s, want %s", code, row.Code)
				}
				calls = append(calls, provider)
				info, ok := results[provider]
				if !ok {
					test.Fatalf("unexpected provider: %v", provider)
				}
				return info, tc.errs[provider]
			})
			wantErr := tc.errs[scrape.ProviderJavBus]
			if errors.Is(wantErr, scrape.ErrNotFound) {
				wantErr = nil
			}
			if !errors.Is(err, wantErr) {
				test.Fatalf("err=%v, want %v", err, wantErr)
			}
			wantProviders := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu, scrape.ProviderJavBus}
			if !reflect.DeepEqual(calls, wantProviders[:tc.wantCalls]) {
				test.Fatalf("providers=%v, want %v", calls, wantProviders[:tc.wantCalls])
			}
			var got models.Jav
			if err := gdb.Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
				test.Fatal(err)
			}
			if got.NoSeries != tc.wantNoSeries || (data["no_series"] == true) != tc.wantNoSeries {
				test.Fatalf("no_series=%v data=%v, want confirmed=%v", got.NoSeries, data, tc.wantNoSeries)
			}
			if tc.wantSeries == "" {
				if got.SeriesID != nil {
					test.Fatalf("unexpected series: %+v", got.Series)
				}
			} else if got.Series == nil || got.Series.Name != tc.wantSeries {
				test.Fatalf("series=%+v, want %s", got.Series, tc.wantSeries)
			}
			if got.Title != row.Title || got.StudioID != nil || len(got.Idols) != 0 || !reflect.DeepEqual(got.IsUncensored, row.IsUncensored) {
				test.Fatalf("unrelated metadata changed: %+v", got)
			}
		})
	}
}

func TestFillMovieCensoredSeriesStopsAfterCanceledJavMenu(test *testing.T) {
	batch, gdb := movieTestBatch(test)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "SER-001"}
	if err := gdb.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls []scrape.Provider
	_, err := batch.fillMovieMetadata(ctx, movieItem(row), "series", func(_ context.Context, _ string, provider scrape.Provider, _ int64) (*scrape.JavInfo, error) {
		calls = append(calls, provider)
		if provider == scrape.ProviderJavMenu {
			cancel()
			return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "Canceled Series"}, nil
		}
		return nil, scrape.ErrNotFound
	})
	if !errors.Is(err, context.Canceled) {
		test.Fatalf("err=%v, want cancellation", err)
	}
	if !reflect.DeepEqual(calls, []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu}) {
		test.Fatalf("unexpected calls after cancellation: %v", calls)
	}
}

func TestCensoredEmptySeriesCompletesOnce(test *testing.T) {
	batch, conn := movieTestBatch(test)
	studio := models.JavStudio{Name: "Studio"}
	idol := models.JavIdol{Name: "Idol"}
	for _, record := range []any{&studio, &idol} {
		if err := conn.Create(record).Error; err != nil {
			test.Fatal(err)
		}
	}
	censored := false
	row := models.Jav{Code: "SER-001", ReleaseUnix: testReleaseUnix, StudioID: &studio.ID, IsUncensored: &censored}
	if err := conn.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	if err := conn.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
		test.Fatal(err)
	}
	keys := []string{
		testReleaseKey + "v1:jav:avbase:lookup_jav:SER-001",
		testReleaseKey + "v5:jav:javmenu:lookup_jav:SER-001",
		testReleaseKey + "v8:jav:javbus:lookup_jav:SER-001",
	}
	cache := &metadataLookupCache{values: map[string]scrape.JavInfo{}}
	for _, key := range keys {
		cache.values[key] = scrape.JavInfo{ReleaseUnix: testReleaseUnix, Series: "  "}
	}
	scrape.SetCache(cache)
	test.Cleanup(func() { scrape.SetCache(nil) })
	for pass := range 2 {
		movie, err := batch.store.ScrapeMovie(test.Context(), row.ID)
		if err != nil {
			test.Fatal(err)
		}
		var recorded []models.JavScrapeStep
		work := movieSteps{batch: batch, movie: movie, steps: steps{list: &recorded, flush: func() error { return nil }}}
		if err := work.runMetadata(test.Context()); err != nil {
			test.Fatal(err)
		}
		if work.partial || len(recorded) != 4 || recorded[2].SkipReason != "no_series" || recorded[3].Name != "idols" {
			test.Fatalf("unexpected steps: %+v", recorded)
		}
		step := recorded[1]
		if pass == 0 && (step.Status != "success" || step.Data["no_series"] != true) ||
			pass == 1 && (step.Status != "skipped" || step.SkipReason != "confirmed_no_series") {
			test.Fatalf("pass %d: %+v", pass, step)
		}
	}
	if !reflect.DeepEqual(cache.keys, keys) {
		test.Fatalf("lookups: %v", cache.keys)
	}
}

func TestCensoredEmptySeriesPreservesConcurrentEdits(test *testing.T) {
	for _, change := range []struct {
		field string
		value any
	}{
		{"series_id", int64(1)}, {"code", "NEW-002"}, {"release_unix", testReleaseUnix + 86400}, {"is_uncensored", true},
	} {
		test.Run(change.field, func(test *testing.T) {
			batch, conn := movieTestBatch(test)
			row := models.Jav{Code: "SER-001", ReleaseUnix: testReleaseUnix}
			if err := conn.Create(&models.JavSeries{ID: 1, Name: "Manual"}).Error; err != nil {
				test.Fatal(err)
			}
			if err := conn.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			data, err := batch.fillSeries(test.Context(), movieItem(row), func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
				if err := conn.Model(&row).Update(change.field, change.value).Error; err != nil {
					test.Fatal(err)
				}
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix}, nil
			})
			if err != nil || len(data) != 0 {
				test.Fatalf("data=%v err=%v", data, err)
			}
			got, err := batch.store.ScrapeMovie(test.Context(), row.ID)
			if err != nil || got.NoSeries || (change.field == "series_id" && got.SeriesID == nil) {
				test.Fatalf("movie=%+v err=%v", got, err)
			}
		})
	}
}
