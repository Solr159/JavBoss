package enrichment

import (
	"context"
	"errors"
	"slices"
	"testing"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestEnrichCensoredIdolsFallsBackOnlyForMatchingMovieWithoutActors(t *testing.T) {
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
		t.Run(tc.name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(newTestDependencies(), t)
			censored := false
			rows := []models.Jav{{ReleaseUnix: testReleaseUnix, Code: "EMPTY-001", IsUncensored: &censored}, {ReleaseUnix: testReleaseUnix, Code: " HIT-001 ", IsUncensored: &censored}}
			if err := gdb.Create(&rows).Error; err != nil {
				t.Fatal(err)
			}
			calls := map[string][]scrape.Provider{}
			err := enrichCensoredIdols(t.Context(), func(_ context.Context, code string, provider scrape.Provider, release int64) (*scrape.JavInfo, error) {
				if release != testReleaseUnix {
					t.Fatalf("unexpected release %d", release)
				}
				calls[code] = append(calls[code], provider)
				if code == "EMPTY-001" && provider == scrape.ProviderAVBase {
					return tc.info, tc.err
				}
				if provider == scrape.ProviderFreeJavBT {
					return &scrape.JavInfo{Actors: []string{"Fallback Idol"}}, nil
				}
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{" 女優 ", "女優", "  "}}, nil
			})
			wantCalls := []scrape.Provider{scrape.ProviderAVBase}
			if tc.fallback {
				wantCalls = append(wantCalls, scrape.ProviderFreeJavBT)
			}
			if err != nil || len(calls) != 2 || !slices.Equal(calls["EMPTY-001"], wantCalls) || !slices.Equal(calls["HIT-001"], []scrape.Provider{scrape.ProviderAVBase}) {
				t.Fatalf("err=%v calls=%v", err, calls)
			}
			want := []string{"Fallback Idol", "女優"}
			for i, row := range rows {
				var got models.Jav
				if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
					t.Fatal(err)
				}
				if i == 0 && !tc.fallback {
					if len(got.Idols) != 0 {
						t.Fatalf("unexpected idols: %+v", got.Idols)
					}
					continue
				}
				if len(got.Idols) != 1 || got.Idols[0].Name != want[i] {
					t.Fatalf("code=%s idols=%+v", row.Code, got.Idols)
				}
			}
		})
	}
}

func TestEnrichCensoredIdolsStopsOnCancellation(t *testing.T) {
	for _, before := range []bool{true, false} {
		name := "during lookup"
		if before {
			name = "before lookup"
		}
		t.Run(name, func(t *testing.T) {
			gdb := openEnrichmentTestDB(newTestDependencies(), t)
			if err := gdb.Create(&[]models.Jav{{ReleaseUnix: testReleaseUnix, Code: "CANCEL-001"}, {ReleaseUnix: testReleaseUnix, Code: "CANCEL-002"}}).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if before {
				cancel()
			}
			calls := 0
			err := enrichCensoredIdols(ctx, func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
				calls++
				cancel()
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"Canceled Idol"}}, nil
			})
			wantCalls := 1
			if before {
				wantCalls = 0
			}
			if !errors.Is(err, context.Canceled) || calls != wantCalls {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
			var count int64
			if err := gdb.Model(&models.JavIdolMap{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("canceled lookup persisted idols: count=%d err=%v", count, err)
			}
		})
	}
}

func TestEnrichCensoredIdolsPreservesIdolsAddedDuringLookup(t *testing.T) {
	gdb := openEnrichmentTestDB(newTestDependencies(), t)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "RACE-001"}
	idol := models.JavIdol{Name: "User Selected Idol"}
	for _, record := range []any{&row, &idol} {
		if err := gdb.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	err := enrichCensoredIdols(t.Context(), func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		if err := gdb.Create(&models.JavIdolMap{JavID: row.ID, JavIdolID: idol.ID}).Error; err != nil {
			t.Fatal(err)
		}
		return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Actors: []string{"Provider Idol"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var got models.Jav
	if err := gdb.Preload("Idols").First(&got, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(got.Idols) != 1 || got.Idols[0].ID != idol.ID {
		t.Fatalf("existing idols changed: %+v", got.Idols)
	}
}
