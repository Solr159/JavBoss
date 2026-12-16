package task

import (
	"context"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMoviePreservesExistingMetadata(t *testing.T) {
	for _, field := range []string{"series", "idols"} {
		t.Run(field, func(t *testing.T) {
			b, gdb := movieTestBatch(t)
			series := models.JavSeries{Name: "Original"}
			english := models.JavSeries{Name: "English", IsEnglish: true}
			idol := models.JavIdol{Name: "Existing Idol"}
			for _, record := range []any{&series, &english, &idol} {
				if err := gdb.Create(record).Error; err != nil {
					t.Fatal(err)
				}
			}
			row := models.Jav{Code: "KEEP-001", ReleaseUnix: testReleaseUnix, SeriesID: &series.ID, SeriesEnID: &english.ID}
			if err := gdb.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			if err := gdb.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
				t.Fatal(err)
			}
			data, err := b.fillMovieMetadata(t.Context(), movieItem(row), field, func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
				return &scrape.JavInfo{Series: "Replacement", Actors: []string{"New Idol"}}, nil
			})
			if err != nil || len(data) != 0 {
				t.Fatalf("data=%v err=%v", data, err)
			}
			var got models.Jav
			if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.SeriesID == nil || *got.SeriesID != series.ID || got.SeriesEnID == nil || *got.SeriesEnID != english.ID || len(got.Idols) != 1 || got.Idols[0].ID != idol.ID {
				t.Fatalf("existing metadata changed: %+v", got)
			}
		})
	}
}

func TestFillMovieRejectsUnknownField(t *testing.T) {
	item := movieItem(models.Jav{Code: "TEST-001", ReleaseUnix: testReleaseUnix})
	b := &Batch{}
	data, err := b.fillMovieMetadata(t.Context(), item, "unknown", func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		t.Fatal("unexpected provider lookup")
		return nil, nil
	})
	if err == nil || len(data) != 0 {
		t.Fatalf("data=%v err=%v", data, err)
	}
}
