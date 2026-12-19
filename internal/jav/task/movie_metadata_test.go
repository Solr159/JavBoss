package task

import (
	"context"
	"slices"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMoviePreservesExistingMetadata(test *testing.T) {
	for _, field := range []string{"series", "idols"} {
		test.Run(field, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			series := models.JavSeries{Name: "Original"}
			idol := models.JavIdol{Name: "Existing Idol"}
			for _, record := range []any{&series, &idol} {
				if err := gdb.Create(record).Error; err != nil {
					test.Fatal(err)
				}
			}
			row := models.Jav{Code: "KEEP-001", ReleaseUnix: testReleaseUnix, SeriesID: &series.ID}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			if err := gdb.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
				test.Fatal(err)
			}
			data, err := batch.fillMovieMetadata(test.Context(), movieItem(row), field, func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
				return &scrape.JavInfo{Series: "Replacement", Actors: []string{"New Idol"}}, nil
			})
			if err != nil || len(data) != 0 {
				test.Fatalf("data=%v err=%v", data, err)
			}
			var got models.Jav
			if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
				test.Fatal(err)
			}
			if got.SeriesID == nil || *got.SeriesID != series.ID || len(got.Idols) != 1 || got.Idols[0].ID != idol.ID {
				test.Fatalf("existing metadata changed: %+v", got)
			}
		})
	}
}

func TestFillMovieRejectsUnknownField(test *testing.T) {
	item := movieItem(models.Jav{Code: "TEST-001", ReleaseUnix: testReleaseUnix})
	batch := &Batch{}
	data, err := batch.fillMovieMetadata(test.Context(), item, "unknown", func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		test.Fatal("unexpected provider lookup")
		return nil, nil
	})
	if err == nil || len(data) != 0 {
		test.Fatalf("data=%v err=%v", data, err)
	}
}

func TestUndatedMovieLinksExistingSeries(test *testing.T) {
	batch, conn := movieTestBatch(test)
	studio := models.JavStudio{Name: "Studio"}
	series := models.JavSeries{Name: "Series"}
	for _, record := range []any{&studio, &series} {
		if err := conn.Create(record).Error; err != nil {
			test.Fatal(err)
		}
	}
	row := models.Jav{Code: "TEST-001", StudioID: &studio.ID, SeriesID: &series.ID}
	if err := conn.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	movie, err := batch.store.ScrapeMovie(test.Context(), row.ID)
	if err != nil {
		test.Fatal(err)
	}
	var recorded []models.JavScrapeStep
	work := movieSteps{batch: batch, movie: movie, steps: steps{list: &recorded, flush: func() error { return nil }}}
	if err := work.runMetadata(test.Context()); err != nil {
		test.Fatal(err)
	}
	if work.partial || len(recorded) != 4 {
		test.Fatalf("unexpected metadata steps: %+v", recorded)
	}
	for index, want := range []struct{ name, status, reason string }{
		{"studio", "skipped", "exists"},
		{"series", "skipped", "exists"},
		{"series_studio", "success", ""},
		{"idols", "skipped", "undated"},
	} {
		got := recorded[index]
		if got.Name != want.name || got.Status != want.status || got.SkipReason != want.reason {
			test.Fatalf("step %d: got %+v, want %+v", index, got, want)
		}
	}
}

func TestFC2MetadataProviders(test *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		field string
		state *bool
		hit   scrape.Provider
	}{
		{"studio", &no, scrape.ProviderAirAV},
		{"series", nil, scrape.ProviderFreeJavBT},
		{"idols", &yes, scrape.ProviderAvsox},
	} {
		test.Run(tc.field, func(test *testing.T) {
			batch, conn := movieTestBatch(test)
			row := models.Jav{Code: "FC2_PPV_0012345", ReleaseUnix: testReleaseUnix, IsUncensored: tc.state}
			if err := conn.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			var calls []scrape.Provider
			lookup := func(_ context.Context, code string, provider scrape.Provider, release int64) (*scrape.JavInfo, error) {
				if code != "FC2-PPV-0012345" || release != row.ReleaseUnix {
					test.Fatalf("lookup code=%q release=%d", code, release)
				}
				calls = append(calls, provider)
				if provider != tc.hit {
					return &scrape.JavInfo{}, nil
				}
				return &scrape.JavInfo{Studio: "Studio", Series: "Series", Actors: []string{"Actor"}}, nil
			}
			data, err := batch.fillMovieMetadata(test.Context(), movieItem(row), tc.field, lookup)
			order := []scrape.Provider{scrape.ProviderAirAV, scrape.ProviderFreeJavBT, scrape.ProviderAvsox}
			want := order[:slices.Index(order, tc.hit)+1]
			if err != nil || len(data) != 1 || !slices.Equal(calls, want) {
				test.Fatalf("calls=%v want=%v data=%v err=%v", calls, want, data, err)
			}
			var got models.Jav
			if err := conn.Preload("Idols").First(&got, row.ID).Error; err != nil {
				test.Fatal(err)
			}
			if got.Code != row.Code || (got.StudioID != nil) != (tc.field == "studio") || (got.SeriesID != nil) != (tc.field == "series") || (len(got.Idols) > 0) != (tc.field == "idols") {
				test.Fatalf("unexpected enrichment: %+v", got)
			}
		})
	}
}

func TestConfirmedNoSeriesSkipsLookupAndLink(test *testing.T) {
	batch, conn := movieTestBatch(test)
	studio := models.JavStudio{Name: "Studio"}
	idol := models.JavIdol{Name: "Idol"}
	for _, record := range []any{&studio, &idol} {
		if err := conn.Create(record).Error; err != nil {
			test.Fatal(err)
		}
	}
	row := models.Jav{Code: "TEST-002", ReleaseUnix: testReleaseUnix, NoSeries: true, StudioID: &studio.ID}
	if err := conn.Create(&row).Error; err != nil {
		test.Fatal(err)
	}
	if err := conn.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
		test.Fatal(err)
	}
	movie, err := batch.store.ScrapeMovie(test.Context(), row.ID)
	if err != nil {
		test.Fatal(err)
	}
	var recorded []models.JavScrapeStep
	work := movieSteps{batch: batch, movie: movie, steps: steps{list: &recorded, flush: func() error { return nil }}}
	if err := work.runMetadata(test.Context()); err != nil {
		test.Fatal(err)
	}
	if work.partial || len(recorded) != 4 || recorded[1].SkipReason != "confirmed_no_series" || recorded[2].SkipReason != "no_series" || recorded[3].Name != "idols" {
		test.Fatalf("unexpected metadata steps: %+v", recorded)
	}
}
