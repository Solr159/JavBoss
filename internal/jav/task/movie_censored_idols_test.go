package task

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestFillMovieCensoredIdolsFallsBackOnlyForMatchingMovieWithoutActors(test *testing.T) {
	for _, tc := range []struct {
		name     string
		info     *scrape.JavInfo
		err      error
		fallback bool
	}{
		{name: "not found", err: scrape.ErrNotFound},
		{name: "provider unavailable", err: errors.New("avbase: http 503")},
		{name: "nil result"},
		{name: "empty actors", fallback: true, info: &scrape.JavInfo{ReleaseUnix: testReleaseUnix}},
		{name: "blank actors", fallback: true, info: &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"", "  "}}},
	} {
		test.Run(tc.name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			censored := false
			rows := []models.Jav{{ReleaseUnix: testReleaseUnix, Code: "EMPTY-001", IsUncensored: &censored}, {ReleaseUnix: testReleaseUnix, Code: " HIT-001 ", IsUncensored: &censored}}
			if err := gdb.Create(&rows).Error; err != nil {
				test.Fatal(err)
			}
			calls := map[string][]scrape.Provider{}
			lookup := func(_ context.Context, code string, provider scrape.Provider, release int64) (*scrape.JavInfo, error) {
				if release != testReleaseUnix {
					test.Fatalf("unexpected release %d", release)
				}
				calls[code] = append(calls[code], provider)
				if code == "EMPTY-001" && provider == scrape.ProviderAVBase {
					return tc.info, tc.err
				}
				if provider == scrape.ProviderFreeJavBT {
					return &scrape.JavInfo{Actors: []string{"Fallback Idol"}}, nil
				}
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{" 女優 ", "女優", "  "}}, nil
			}
			for index, row := range rows {
				_, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "idols", lookup)
				var wantErr error
				if index == 0 && !errors.Is(tc.err, scrape.ErrNotFound) {
					wantErr = tc.err
				}
				if !errors.Is(err, wantErr) {
					test.Fatalf("err=%v, want %v", err, wantErr)
				}
			}
			wantCalls := []scrape.Provider{scrape.ProviderAVBase}
			if tc.fallback {
				wantCalls = append(wantCalls, scrape.ProviderFreeJavBT)
			}
			if len(calls) != 2 || !slices.Equal(calls["EMPTY-001"], wantCalls) || !slices.Equal(calls["HIT-001"], []scrape.Provider{scrape.ProviderAVBase}) {
				test.Fatalf("calls=%v", calls)
			}
			want := []string{"Fallback Idol", "女優"}
			for index, row := range rows {
				var got models.Jav
				if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
					test.Fatal(err)
				}
				if index == 0 && !tc.fallback {
					if len(got.Idols) != 0 {
						test.Fatalf("unexpected idols: %+v", got.Idols)
					}
					continue
				}
				if len(got.Idols) != 1 || got.Idols[0].Name != want[index] {
					test.Fatalf("code=%s idols=%+v", row.Code, got.Idols)
				}
			}
		})
	}
}

func TestFillMovieCensoredIdolsStopsOnCancellation(test *testing.T) {
	for _, before := range []bool{true, false} {
		name := "during lookup"
		if before {
			name = "before lookup"
		}
		test.Run(name, func(test *testing.T) {
			batch, gdb := movieTestBatch(test)
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "CANCEL-001"}
			if err := gdb.Create(&row).Error; err != nil {
				test.Fatal(err)
			}
			ctx, cancel := context.WithCancel(test.Context())
			defer cancel()
			if before {
				cancel()
			}
			calls := 0
			_, err := batch.fillMovieMetadata(ctx, movieItem(row), "idols", func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
				calls++
				cancel()
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"Canceled Idol"}}, nil
			})
			wantCalls := 1
			if before {
				wantCalls = 0
			}
			if !errors.Is(err, context.Canceled) || calls != wantCalls {
				test.Fatalf("err=%v calls=%d", err, calls)
			}
			var count int64
			if err := gdb.Model(&models.JavIdolMap{}).Count(&count).Error; err != nil || count != 0 {
				test.Fatalf("canceled lookup persisted idols: count=%d err=%v", count, err)
			}
		})
	}
}

func TestFillMovieCensoredIdolsPreservesIdolsAddedDuringLookup(test *testing.T) {
	batch, gdb := movieTestBatch(test)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "RACE-001"}
	idol := models.JavIdol{Name: "User Selected Idol"}
	for _, record := range []any{&row, &idol} {
		if err := gdb.Create(record).Error; err != nil {
			test.Fatal(err)
		}
	}
	_, err := batch.fillMovieMetadata(test.Context(), movieItem(row), "idols", func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		if err := gdb.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
			test.Fatal(err)
		}
		return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"Provider Idol"}}, nil
	})
	if err != nil {
		test.Fatal(err)
	}
	var got models.Jav
	if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
		test.Fatal(err)
	}
	if len(got.Idols) != 1 || got.Idols[0].ID != idol.ID {
		test.Fatalf("existing idols changed: %+v", got.Idols)
	}
}
