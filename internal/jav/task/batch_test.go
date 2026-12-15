package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func taskDB(t *testing.T) *db.Store {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	t.Cleanup(func() { db.SetDefault(prev); sqlDB, _ := conn.DB(); sqlDB.Close() })
	return store
}

func newBatch(t *testing.T) *Batch {
	t.Helper()
	b, err := Start(t.Context(), 1, "manual", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if b.row.Finished == 0 {
			b.Finish(nil)
		}
	})
	return b
}

func TestScanFinishDistinguishesCancellationFromFailure(t *testing.T) {
	taskDB(t)
	for _, tc := range []struct {
		name            string
		cancel          bool
		err             error
		status, message string
	}{
		{"manual cancel", true, context.Canceled, "canceled", ""},
		{"wrapped cancellation", false, fmt.Errorf("walk: %w", context.Canceled), "canceled", ""},
		{"directory failure", false, errors.New("directory read failed"), "failed", "directory read failed"},
		{"timeout", false, context.DeadlineExceeded, "failed", context.DeadlineExceeded.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBatch(t)
			if tc.cancel {
				Cancel(b.ID())
			}
			if err := b.Finish(tc.err); err != nil {
				t.Fatal(err)
			}
			if b.row.Status != tc.status || b.row.Error != tc.message {
				t.Fatalf("finished scan %+v", b.row)
			}
		})
	}
}

func TestCrossBatchCancellation(t *testing.T) {
	taskDB(t)
	for _, last := range []bool{false, true} {
		t.Run(fmt.Sprint("cancelAll=", last), func(t *testing.T) {
			a, b := newBatch(t), newBatch(t)

			release := make(chan struct{})
			var calls atomic.Int32
			run := func(ctx context.Context, j *models.JavScrapeJob, _ *flight) error {
				calls.Add(1)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
					return nil
				}
			}
			wait := func(batch *Batch, done chan error) {
				_, err := batch.shared(batch.ctx, "test", models.JavScrapeJob{}, nil, run)
				done <- err
			}
			first, second := make(chan error, 1), make(chan error, 1)
			go wait(a, first)
			waitSubscribers(t, 1)
			go wait(b, second)
			waitSubscribers(t, 2)
			Cancel(a.ID())
			if !errors.Is(<-first, context.Canceled) {
				t.Fatal("first not canceled")
			}
			if last {
				Cancel(b.ID())
			} else {
				close(release)
			}
			if err := <-second; last != errors.Is(err, context.Canceled) {
				t.Fatalf("second: %v", err)
			}
			if !last {
				wait(b, second)
				if err := <-second; err != nil {
					t.Fatal(err)
				}
			}
			if calls.Load() != 1 {
				t.Fatalf("calls=%d", calls.Load())
			}
		})
	}
}

type fakeCache struct{ calls atomic.Int32 }

func (c *fakeCache) Set(string, []byte, time.Time) error { return nil }
func (c *fakeCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	info := scrape.JavInfo{Code: "ABC-001", ReleaseUnix: 1704067200, Title: "Test"}
	switch {
	case strings.HasSuffix(key, ":CEN-001") && strings.Contains(key, ":javdatabase:"):
		info.Code, info.Studio = "CEN-001", "First Studio"
	case strings.HasSuffix(key, ":UNC-001") && strings.Contains(key, ":avsox:"):
		info.Code, info.Studio = "UNC-001", "Second Studio"
	case strings.HasSuffix(key, ":UNC-001"):
		return []byte(`{"status":"not_found"}`), true, nil
	case strings.Contains(key, ":javbus:"):
		c.calls.Add(1)
		info.Provider = scrape.ProviderJavBus
	case strings.Contains(key, ":javdatabase:"):
		info.Studio = "Studio"
	case strings.Contains(key, ":avbase:"):
		info.Series = "First"
		info.Actors = []string{"Test Actor"}
	default:
		return []byte(`{"status":"not_found"}`), true, nil
	}
	data, err := json.Marshal(map[string]any{"status": "hit", "data": info})
	return data, true, err
}

func TestFilesShareOneMovieAndKeepSeparateLinks(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "files.db"))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := conn.DB(); sqlDB.Close() }()
	cache := &fakeCache{}
	scrape.SetCache(cache)
	defer scrape.SetCache(nil)
	dir := models.Directory{Path: t.TempDir()}
	if err := conn.Create(&dir).Error; err != nil {
		t.Fatal(err)
	}
	b := newBatch(t)
	var rows []*models.JavScrapeTask
	for i := range 5 {
		v := models.Video{Fingerprint: fmt.Sprintf("file-%d", i)}
		if err := conn.Create(&v).Error; err != nil {
			t.Fatal(err)
		}
		loc, err := store.UpsertVideoLocation(t.Context(), v.ID, dir.ID, fmt.Sprintf("part-%d/ABC-001.mp4", i), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		row, err := b.Queue(loc.ID, v.ID, loc.RelativePath)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	var wg sync.WaitGroup
	for _, row := range rows[:4] {
		wg.Go(func() {
			if err := b.Run(row); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := b.Run(rows[4]); err != nil {
		t.Fatal(err)
	}
	if err := b.Finish(nil); err != nil {
		t.Fatal(err)
	}
	if cache.calls.Load() != 1 {
		t.Fatalf("metadata lookups: %d", cache.calls.Load())
	}
	page, err := store.ScrapePage(t.Context(), dir.ID, "", "", 0)
	if err != nil || page.Total != 5 || page.Counts["success"] != 5 || len(page.Tasks) != 5 {
		d, _ := store.ScrapeDetail(t.Context(), rows[0].ID)
		for _, s := range d.Steps {
			if s.Status == "failed" {
				t.Logf("failure: %+v", s)
			}
		}
		t.Fatalf("page=%+v err=%v", page, err)
	}
	for _, row := range rows {
		v, err := store.GetVideoForJavScan(t.Context(), row.LocationID)
		if err != nil || v.JavID == nil || *v.JavID != rows[0].JavID || row.JavID != rows[0].JavID {
			t.Fatalf("unexpected link: %+v %v", v, err)
		}
		d, err := store.ScrapeDetail(t.Context(), row.ID)
		if err != nil || !d.Shared || len(d.Steps) != 11 {
			t.Fatalf("unexpected steps: %+v %v", d, err)
		}
		var names []string
		for _, step := range d.Steps[d.FileStepCount:] {
			names = append(names, step.Name)
		}
		if !slices.Equal(names, []string{"cover", "studio", "series", "series_studio", "idols"}) {
			t.Fatalf("unexpected shared step order: %v", names)
		}
		shared := d.Steps[d.FileStepCount:]
		studios, _ := shared[1].Data["studios"].([]any)
		actors, _ := shared[4].Data["actors"].([]any)
		if len(studios) == 0 || studios[0] != "Studio" || shared[2].Data["series"] != "First" ||
			shared[3].Status != "success" || shared[3].Data["series"] != "First" || shared[3].Data["studio"] != "Studio" ||
			len(actors) != 1 || actors[0] != "Test Actor" {
			t.Fatalf("unexpected shared data: %+v", shared)
		}
		for _, step := range d.Steps {
			if step.Status == "failed" {
				t.Errorf("step: %+v", step)
			}
		}
	}
	movie, err := store.ScrapeMovie(t.Context(), rows[0].JavID)
	if err != nil || movie.SeriesID == nil || movie.StudioID == nil || !movie.HasIdols {
		t.Fatalf("movie=%+v err=%v", movie, err)
	}
	page, err = store.ScrapePage(t.Context(), dir.ID, "success", "part-2", 0)
	if err != nil || page.Total != 1 || len(page.Tasks) != 1 {
		t.Fatalf("filtered=%+v err=%v", page, err)
	}
	// Simulate a previous incomplete shared result. Only one file is retried.
	ctx := t.Context()
	failed := models.JavScrapeJob{JavID: movie.ID, Code: movie.Code, Status: "partial", Started: 1, Finished: 2, Steps: []models.JavScrapeStep{{Name: "series", Status: "failed"}}}
	if err := store.SaveJob(&failed); err != nil {
		t.Fatal(err)
	}
	if err := Retry(ctx, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); ; {
		page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
		if err != nil {
			t.Fatal(err)
		}
		if page.Counts["success"] == 5 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("retry did not propagate %+v", page)
		}
		time.Sleep(5 * time.Millisecond)
	}
	for index, row := range rows {
		detail, err := store.ScrapeDetail(ctx, row.ID)
		if err != nil || detail.ScanID != b.ID() || detail.Sequence != int64(index+1) || detail.JobStarted <= 1 || len(detail.Steps) != detail.FileStepCount+5 || detail.Steps[detail.FileStepCount+2].Status != "skipped" {
			t.Fatalf("retry detail %+v err %v", detail, err)
		}
		if step := detail.Steps[detail.FileStepCount+3]; step.Status != "skipped" || step.SkipReason != "series_has_studio" {
			t.Fatalf("unexpected series studio on retry: %+v", step)
		}
		if index > 0 && (detail.Finished != row.Finished || detail.FileStepCount != 6) {
			t.Fatalf("unrelated file overwritten %+v", detail)
		}
	}

}

func TestScanLinkProtectsManualEdits(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "override.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	defer sqlDB.Close()
	store := db.NewStore(conn)
	dir := models.Directory{Path: t.TempDir()}
	movie := models.Jav{Code: "ABC-001", Title: "Manual"}
	video := models.Video{Fingerprint: "override"}
	for _, row := range []any{&dir, &movie, &video} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	if _, err := store.UpsertVideoLocation(ctx, video.ID, dir.ID, "ABC-001.mp4", time.Now()); err != nil {
		t.Fatal(err)
	}
	loc, err := store.UpsertVideoLocation(ctx, video.ID, dir.ID, "ABC-001.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := store.GetVideoForJavScan(ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", ":skip").Error; err != nil {
		t.Fatal(err)
	}
	if err := store.LinkScanLocation(ctx, v, movie.ID); err == nil {
		t.Fatal("stale write accepted")
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", "").Error; err != nil {
		t.Fatal(err)
	}
	if err := store.LinkScanLocation(ctx, v, movie.ID); err != nil {
		t.Fatal(err)
	}
	current, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: movie.Code, Title: "Network"})
	if err != nil || current.Title != "Manual" {
		t.Fatalf("manual edit overwritten: %+v %v", current, err)
	}
}

func TestSeriesStudioStepOutcomes(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "series.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	defer sqlDB.Close()
	studio := models.JavStudio{Name: "Studio"}
	series := models.JavSeries{Name: "Series"}
	for _, row := range []any{&studio, &series} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	movie := models.Jav{Code: "ABC-001", StudioID: &studio.ID, SeriesID: &series.ID}
	if err := conn.Create(&movie).Error; err != nil {
		t.Fatal(err)
	}
	b := Batch{store: db.NewStore(conn), row: db.ScrapeScan{Trigger: "rebuild"}}
	check := func(status, detail string) {
		t.Helper()
		job := models.JavScrapeJob{JavID: movie.ID, Code: movie.Code}
		if err := b.fill(t.Context(), &job); err != nil {
			t.Fatal(err)
		}
		if len(job.Steps) != 2 || job.Steps[1].Name != "series_studio" || job.Steps[1].Status != status || job.Steps[1].Data != nil {
			t.Fatalf("unexpected movie job %+v", job)
		}
		step := job.Steps[1]
		if status == "failed" && (!strings.Contains(step.Error, detail) || step.SkipReason != "") ||
			status == "skipped" && (step.SkipReason != detail || step.Error != "") {
			t.Fatalf("unexpected step result %+v", step)
		}
		if (status == "failed") != (job.Status == "partial") {
			t.Fatalf("unexpected job status %q", job.Status)
		}
	}
	if err := conn.Model(&movie).Update("series_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	check("skipped", "no_series")
	if err := conn.Model(&movie).Updates(map[string]any{"series_id": series.ID, "studio_id": nil}).Error; err != nil {
		t.Fatal(err)
	}
	check("skipped", "no_studio")
	if err := conn.Model(&movie).Update("studio_id", studio.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(`CREATE TRIGGER reject_link BEFORE UPDATE OF studio_id ON jav_series
	BEGIN SELECT RAISE(ABORT, 'link rejected'); END`).Error; err != nil {
		t.Fatal(err)
	}
	check("failed", "link rejected")
}

func TestRebuildTracksStudioProgress(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "rebuild.db"))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(database)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := database.DB(); sqlDB.Close() }()
	const testReleaseUnix = 1704067200
	original := models.JavStudio{Name: "Merged"}
	if err := database.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	series := models.JavSeries{Name: "First series", StudioID: &original.ID}
	if err := database.Create(&series).Error; err != nil {
		t.Fatal(err)
	}
	yes := true
	works := []models.Jav{
		{Code: "CEN-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID, SeriesID: &series.ID},
		{Code: "UNC-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID, IsUncensored: &yes},
	}
	if err := database.Create(&works).Error; err != nil {
		t.Fatal(err)
	}
	scrape.SetCache(&fakeCache{})
	defer scrape.SetCache(nil)
	id, err := Library(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var current Maintenance
		for _, m := range LibraryProgress() {
			if m.ID == id {
				current = m
			}
		}
		if current.Status == "running" && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if current.Status != "success" || current.Trigger != "rebuild" || current.Done != 2 || current.Total != 2 {
			t.Fatalf("maintenance %+v", current)
		}
		var names []string
		if err := database.Raw("SELECT s.name FROM jav j JOIN jav_studio s ON s.id=j.studio_id ORDER BY j.code").Scan(&names).Error; err != nil {
			t.Fatal(err)
		}
		var linked int64
		if err := database.Raw("SELECT count(*) FROM jav_series s JOIN jav j ON j.series_id=s.id AND j.studio_id=s.studio_id WHERE s.id=?", series.ID).Scan(&linked).Error; err != nil || linked != 1 {
			t.Fatalf("series studio not restored: %d, %v", linked, err)
		}
		job, err := store.MovieJob(t.Context(), works[0].ID)
		if err != nil || len(job.Steps) != 2 || job.Steps[1].Status != "success" {
			t.Fatalf("rebuild job %+v, err %v", job, err)
		}
		link := job.Steps[1].Data
		if link["studio"] != "First Studio" || link["series"] != series.Name {
			t.Fatalf("series studio detail %+v", link)
		}
		if slices.Equal(names, []string{"First Studio", "Second Studio"}) {
			return
		}
		t.Fatalf("expected one batch to refill both studio links, got %v", names)
	}
}

func TestRescanImmediatelyRetriesMissingSeries(t *testing.T) {
	store := taskDB(t)
	ctx := t.Context()
	scrape.SetCache(&fakeCache{})
	defer scrape.SetCache(nil)
	for i, previous := range []string{"failed", "not_found"} {
		t.Run(previous, func(t *testing.T) {
			movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: fmt.Sprintf("ABC-%03d", i+1), ReleaseUnix: 1704067200, Provider: scrape.ProviderJavBus})
			if err != nil {
				t.Fatal(err)
			}
			job := models.JavScrapeJob{JavID: movie.ID, Code: movie.Code, Finished: now()}
			if err := store.SaveJob(&job); err != nil {
				t.Fatal(err)
			}
			if err := (steps{list: &job.Steps, flush: func() error { return store.SaveJob(&job) }}).record(models.JavScrapeStep{Name: "series", Status: previous}); err != nil {
				t.Fatal(err)
			}
			triggers := []string{"manual", "automatic"}
			if previous == "not_found" {
				triggers[0], triggers[1] = triggers[1], triggers[0]
			}
			for n, trigger := range triggers {
				b, err := Start(ctx, 1, trigger, nil)
				if err != nil {
					t.Fatal(err)
				}
				row := models.JavScrapeTask{Code: movie.Code, JavID: movie.ID}
				_, err = b.enrich(ctx, &row)
				if finishErr := b.Finish(err); finishErr != nil || err != nil {
					t.Fatalf("run %v finish %v", err, finishErr)
				}
				detail, err := store.MovieJob(ctx, row.JavID)
				if err != nil {
					t.Fatal(err)
				}
				index := slices.IndexFunc(detail.Steps, func(s models.JavScrapeStep) bool { return s.Name == "series" })
				if index < 0 {
					t.Fatal("missing series step")
				}
				step := detail.Steps[index]
				if n == 0 && (step.Status != "success" || step.Data["series"] != "First" || step.SkipReason != "" || step.Error != "") || n == 1 && (step.Status != "skipped" || step.SkipReason != "exists") {
					t.Fatalf("%s series step = %+v", trigger, step)
				}
			}
		})
	}
}

func waitSubscribers(t *testing.T, n int) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		coordinator.Lock()
		f := coordinator.running["test"]
		ok := f != nil && f.subscribers == n
		coordinator.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("subscriber timeout")
}
