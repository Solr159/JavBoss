package enrichment

import (
	"context"
	"errors"
	dbpkg "javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnrichStudiosProviderOrder(t *testing.T) {
	deps := newTestDependencies()
	uncensored, censored := true, false
	for _, tc := range []struct {
		name     string
		state    *bool
		studios  map[scrape.Provider]string
		errors   map[scrape.Provider]error
		want     string
		fallback bool
	}{
		{
			name: "censored prefers javdatabase", state: &censored,
			studios: map[scrape.Provider]string{scrape.ProviderJavDatabase: " First Studio "},
			want:    "First Studio",
		},
		{
			name: "censored prefers English fallback", state: &censored, fallback: true,
			studios: map[scrape.Provider]string{scrape.ProviderJavDatabase: "片商", scrape.ProviderR18Dev: "English Studio"},
			want:    "English Studio",
		},
		{
			name: "censored fallback on failure", state: &censored, fallback: true,
			errors:  map[scrape.Provider]error{scrape.ProviderJavDatabase: errors.New("http 503")},
			studios: map[scrape.Provider]string{scrape.ProviderR18Dev: "English Studio"},
			want:    "English Studio",
		},
		{
			name: "censored whitespace remains missing", fallback: true, state: &censored,
			studios: map[scrape.Provider]string{scrape.ProviderJavDatabase: "  "},
			want:    "",
		},
		{
			name: "censored not found remains missing", fallback: true, state: &censored,
			errors:  map[scrape.Provider]error{scrape.ProviderJavDatabase: scrape.ErrNotFound},
			studios: map[scrape.Provider]string{},
			want:    "",
		},
		{
			name: "censored never falls back to javbus", fallback: true, state: &censored,
			studios: map[scrape.Provider]string{scrape.ProviderJavBus: "Unwanted Studio"},
		},
		{
			name:    "unknown state uses censored order",
			studios: map[scrape.Provider]string{scrape.ProviderJavDatabase: "English Studio"},
			want:    "English Studio",
		},
		{
			name: "censored skips conflicting local names", state: &censored, fallback: true,
			studios: map[scrape.Provider]string{scrape.ProviderJavDatabase: "甲社", scrape.ProviderR18Dev: "乙社"},
		},
		{
			name: "uncensored skips conflicting local names", state: &uncensored,
			studios: map[scrape.Provider]string{scrape.ProviderAvsox: "カリビアンコム", scrape.ProviderJavBus: "一本道"},
		},
		{
			name: "uncensored keeps a sole local name", state: &uncensored,
			studios: map[scrape.Provider]string{scrape.ProviderJavBus: "一本道"}, want: "一本道",
		},
		{
			name: "uncensored skips conflicting English names", state: &uncensored,
			studios: map[scrape.Provider]string{scrape.ProviderAvsox: "AVSOX Studio", scrape.ProviderJavBus: "Third Studio"},
		},
		{
			name: "uncensored falls back on provider failure", state: &uncensored,
			errors:  map[scrape.Provider]error{scrape.ProviderAvsox: errors.New("provider unavailable")},
			studios: map[scrape.Provider]string{scrape.ProviderJavBus: "JavBus Studio"},
			want:    "JavBus Studio",
		},
		{
			name: "uncensored javbus last resort", state: &uncensored,
			studios: map[scrape.Provider]string{scrape.ProviderAvsox: "", scrape.ProviderJavBus: "JavBus Studio"},
			want:    "JavBus Studio",
		},
		{
			name: "uncensored all missing", state: &uncensored,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantCalls := []scrape.Provider{scrape.ProviderJavDatabase}
			if tc.fallback {
				wantCalls = append(wantCalls, scrape.ProviderR18Dev)
			}
			if tc.state != nil && *tc.state {
				wantCalls = []scrape.Provider{scrape.ProviderAvsox, scrape.ProviderJavBus}
			}
			run := enrichCensoredStudios

			if tc.state != nil && *tc.state {
				run = enrichUncensoredStudios

			}
			gdb := openEnrichmentTestDB(deps, t)
			series := models.JavSeries{Name: "Existing Series"}
			if err := gdb.Create(&series).Error; err != nil {
				t.Fatal(err)
			}
			row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "STUDIO-001", Title: "Original title", ZhTitle: "Original Chinese title", SeriesID: &series.ID, IsUncensored: tc.state}
			if err := gdb.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			var calls []scrape.Provider
			var callsMu sync.Mutex
			lookup := func(_ context.Context, code string, provider scrape.Provider, _ int64) (*scrape.JavInfo, error) {
				callsMu.Lock()
				calls = append(calls, provider)
				callsMu.Unlock()
				if code != row.Code {
					t.Errorf("lookup code=%q", code)
				}
				if err := tc.errors[provider]; err != nil {
					return nil, err
				}
				studio, ok := tc.studios[provider]
				if !ok {
					return nil, nil
				}
				return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Studio: studio, Title: "Unwanted title", Series: "Unwanted Series", Actors: []string{"Unwanted Idol"}, IsUncensored: &uncensored}, nil
			}
			if err := run(context.Background(), lookup); err != nil {
				t.Fatal(err)
			}
			slices.Sort(calls)
			slices.Sort(wantCalls)
			if !reflect.DeepEqual(calls, wantCalls) {
				t.Fatalf("calls=%v, want %v", calls, wantCalls)
			}
			var got models.Jav
			if err := gdb.Preload("Studio").Preload("Series").Preload("Idols").First(&got, row.ID).Error; err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if got.StudioID != nil {
					t.Fatalf("unexpected studio: %+v", got.Studio)
				}
			} else if got.Studio == nil || got.Studio.Name != tc.want || got.Series.StudioID == nil || *got.Series.StudioID != *got.StudioID {
				t.Fatalf("studio not filled or series not linked: %+v", got)
			}
			if got.Title != row.Title || got.ZhTitle != row.ZhTitle || !reflect.DeepEqual(got.IsUncensored, row.IsUncensored) || len(got.Idols) != 0 || got.Series.Name != series.Name {
				t.Fatalf("unrelated metadata changed: %+v", got)
			}
			calls = nil
			if err := run(context.Background(), lookup); err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				slices.Sort(calls)
				if !reflect.DeepEqual(calls, wantCalls) {
					t.Fatalf("missing studio not retried: calls=%v", calls)
				}
			} else if len(calls) != 0 {
				t.Fatalf("linked studio scanned again: calls=%v", calls)
			}
		})
	}
}

func TestEnrichStudiosPreservesConcurrentManualEdit(t *testing.T) {
	deps := newTestDependencies()
	gdb := openEnrichmentTestDB(deps, t)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "STUDIO-001"}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	err := enrichCensoredStudios(context.Background(), func(ctx context.Context, _ string, provider scrape.Provider, _ int64) (*scrape.JavInfo, error) {
		if provider == scrape.ProviderJavDatabase {
			if err := dbpkg.Default().UpdateJavStudio(ctx, row.ID, "Manual Studio"); err != nil {
				t.Error(err)
				return nil, err
			}
		}
		return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Studio: "Automatic Studio"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Preload("Studio").First(&row, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Studio == nil || row.Studio.Name != "Manual Studio" {
		t.Fatalf("manual studio overwritten: %+v", row)
	}
}

func TestEnrichStudiosStopsOnCancellation(t *testing.T) {
	deps := newTestDependencies()
	gdb := openEnrichmentTestDB(deps, t)
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "STUDIO-001"}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	err := enrichCensoredStudios(ctx, func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error) {
		calls.Add(1)
		cancel()
		return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Studio: "Canceled Studio"}, nil
	})
	if !errors.Is(err, context.Canceled) || calls.Load() != 1 {
		t.Fatalf("cancellation: err=%v calls=%d", err, calls.Load())
	}
	if err := gdb.First(&row, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.StudioID != nil {
		t.Fatal("canceled lookup filled studio")
	}
}

func TestEnrichStudiosQueriesProvidersConcurrentlyWithoutCreatingAliases(t *testing.T) {
	deps := newTestDependencies()
	gdb := openEnrichmentTestDB(deps, t)
	studio := models.JavStudio{Name: "元の片商"}
	if err := gdb.Create(&studio).Error; err != nil {
		t.Fatal(err)
	}
	uncensored := true
	row := models.Jav{ReleaseUnix: testReleaseUnix, Code: "STUDIO-001", IsUncensored: &uncensored}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var started atomic.Int32
	ready := make(chan struct{})
	names := map[scrape.Provider]string{
		scrape.ProviderAvsox:  "元の片商",
		scrape.ProviderJavBus: "English Studio",
	}
	err := enrichUncensoredStudios(ctx, func(ctx context.Context, _ string, provider scrape.Provider, _ int64) (*scrape.JavInfo, error) {
		if started.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
			return &scrape.JavInfo{ReleaseUnix: testReleaseUnix, Studio: names[provider]}, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Preload("Studio").First(&row, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Studio.Name != "English Studio" || *row.StudioID == studio.ID {
		t.Fatalf("unexpected canonical studio: %+v", row.Studio)
	}
	var aliases []string
	if err := gdb.Model(&models.JavStudioAlias{}).Pluck("alias", &aliases).Error; err != nil {
		t.Fatal(err)
	}
	if len(aliases) != 0 {
		t.Fatalf("aliases=%v", aliases)
	}
}

func TestRebuildRestartsStudioWorkers(t *testing.T) {
	database := openEnrichmentTestDB(newTestDependencies(), t)
	original := models.JavStudio{Name: "Merged"}
	if err := database.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	yes := true
	works := []models.Jav{
		{Code: "CEN-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID},
		{Code: "UNC-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID, IsUncensored: &yes},
	}
	if err := database.Create(&works).Error; err != nil {
		t.Fatal(err)
	}
	scrape.SetCache(&metadataLookupCache{values: map[string]scrape.JavInfo{
		testReleaseKey + "v4:jav:javdatabase:lookup_jav:CEN-001": {ReleaseUnix: testReleaseUnix, Studio: "First Studio"},
		testReleaseKey + "v4:jav:avsox:lookup_jav:UNC-001":       {ReleaseUnix: testReleaseUnix, Studio: "Second Studio"},
	}})
	defer scrape.SetCache(nil)
	StartStudioEnrichment(t.Context(), time.Hour)
	defer func() {
		studios.mu.Lock()
		defer studios.mu.Unlock()
		studios.stopLocked()
		studios.start = nil
	}()
	if err := RebuildStudios(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var names []string
		if err := database.Raw("SELECT s.name FROM jav j JOIN jav_studio s ON s.id=j.studio_id ORDER BY j.code").Scan(&names).Error; err != nil {
			t.Fatal(err)
		}
		if slices.Equal(names, []string{"First Studio", "Second Studio"}) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected both studio workers to refill links, got %v", names)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
