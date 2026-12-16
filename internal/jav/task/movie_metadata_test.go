package task

import (
	"context"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMoviePreservesExistingMetadata(test *testing.T) {
	for _, field := range []string{"series", "idols"} {
		test.Run(field, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			series := models.JavSeries{Name: "Original"}
			english := models.JavSeries{Name: "English", IsEnglish: true}
			idol := models.JavIdol{Name: "Existing Idol"}
			for _, record := range []any{&series, &english, &idol} {
				if err := gdb.Create(record).Error; err != nil {
					test.Fatal(err)
				}
			}
			row := models.Jav{Code: "KEEP-001", ReleaseUnix: testReleaseUnix, SeriesID: &series.ID, SeriesEnID: &english.ID}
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
			if got.SeriesID == nil || *got.SeriesID != series.ID || got.SeriesEnID == nil || *got.SeriesEnID != english.ID || len(got.Idols) != 1 || got.Idols[0].ID != idol.ID {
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

func TestUndatedMovieLinksExistingEnglishSeries(test *testing.T) {
	batch, conn := movieTestBatch(test)
	studio := models.JavStudio{Name: "Studio"}
	series := models.JavSeries{Name: "English Series", IsEnglish: true}
	for _, record := range []any{&studio, &series} {
		if err := conn.Create(record).Error; err != nil {
			test.Fatal(err)
		}
	}
	row := models.Jav{Code: "TEST-001", StudioID: &studio.ID, SeriesEnID: &series.ID}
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
		{"series", "skipped", "undated"},
		{"series_studio", "success", ""},
		{"idols", "skipped", "undated"},
	} {
		got := recorded[index]
		if got.Name != want.name || got.Status != want.status || got.SkipReason != want.reason {
			test.Fatalf("step %d: got %+v, want %+v", index, got, want)
		}
	}
}
