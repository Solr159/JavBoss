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

	"gorm.io/gorm"
)

func openTaskDB(test *testing.T) *gorm.DB {
	test.Helper()
	conn, err := db.Open(filepath.Join(test.TempDir(), "tasks.db"))
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { sqlDB, _ := conn.DB(); sqlDB.Close() })
	return conn
}

func taskDB(test *testing.T) *db.Store {
	test.Helper()
	store := db.NewStore(openTaskDB(test))
	prev := db.SetDefault(store)
	test.Cleanup(func() { db.SetDefault(prev) })
	return store
}

func newBatch(test *testing.T) *Batch {
	test.Helper()
	batch, err := Start(test.Context(), 1, "manual", nil)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		if batch.row.Finished == 0 {
			batch.Finish(nil)
		}
	})
	return batch
}

func TestScanFinishDistinguishesCancellationFromFailure(test *testing.T) {
	taskDB(test)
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
		test.Run(tc.name, func(test *testing.T) {
			batch := newBatch(test)
			if tc.cancel {
				Cancel(batch.ID())
			}
			if err := batch.Finish(tc.err); err != nil {
				test.Fatal(err)
			}
			if batch.row.Status != tc.status || batch.row.Error != tc.message {
				test.Fatalf("finished scan %+v", batch.row)
			}
		})
	}
}

func TestCrossBatchCancellation(test *testing.T) {
	taskDB(test)
	for _, last := range []bool{false, true} {
		test.Run(fmt.Sprint("cancelAll=", last), func(test *testing.T) {
			firstBatch, secondBatch := newBatch(test), newBatch(test)

			release := make(chan struct{})
			var calls atomic.Int32
			run := func(ctx context.Context, job *models.JavScrapeMovieTask, _ *flight) error {
				calls.Add(1)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
					return nil
				}
			}
			wait := func(batch *Batch, done chan error) {
				_, err := batch.shared(batch.ctx, "test", models.JavScrapeMovieTask{}, nil, run)
				done <- err
			}
			first, second := make(chan error, 1), make(chan error, 1)
			go wait(firstBatch, first)
			waitSubscribers(test, 1)
			go wait(secondBatch, second)
			waitSubscribers(test, 2)
			Cancel(firstBatch.ID())
			if !errors.Is(<-first, context.Canceled) {
				test.Fatal("first not canceled")
			}
			if last {
				Cancel(secondBatch.ID())
			} else {
				close(release)
			}
			if err := <-second; last != errors.Is(err, context.Canceled) {
				test.Fatalf("second: %v", err)
			}
			if !last {
				wait(secondBatch, second)
				if err := <-second; err != nil {
					test.Fatal(err)
				}
			}
			if calls.Load() != 1 {
				test.Fatalf("calls=%d", calls.Load())
			}
		})
	}
}

type fakeCache struct{ calls atomic.Int32 }

func (cache *fakeCache) Set(string, []byte, time.Time) error { return nil }
func (cache *fakeCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	info := scrape.JavInfo{Code: "ABC-001", ReleaseUnix: 1704067200, Title: "Test"}
	switch {
	case strings.HasSuffix(key, ":CEN-001") && strings.Contains(key, ":javdatabase:"):
		info.Code, info.Studio = "CEN-001", "First Studio"
	case strings.HasSuffix(key, ":UNC-001") && strings.Contains(key, ":avsox:"):
		info.Code, info.Studio = "UNC-001", "Second Studio"
	case strings.HasSuffix(key, ":UNC-001"):
		return []byte(`{"status":"not_found"}`), true, nil
	case strings.Contains(key, ":javbus:"):
		cache.calls.Add(1)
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

func TestFilesShareOneMovieAndKeepSeparateLinks(test *testing.T) {
	conn, err := db.Open(filepath.Join(test.TempDir(), "files.db"))
	if err != nil {
		test.Fatal(err)
	}
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := conn.DB(); sqlDB.Close() }()
	cache := &fakeCache{}
	scrape.SetCache(cache)
	defer scrape.SetCache(nil)
	dir := models.Directory{Path: test.TempDir()}
	if err := conn.Create(&dir).Error; err != nil {
		test.Fatal(err)
	}
	batch := newBatch(test)
	// 记录实际落库的阶段变化，包含很快完成的缓存命中。
	if err := conn.Exec(`CREATE TABLE phase_log (file_id INTEGER, phase TEXT);
		CREATE TRIGGER log_phase AFTER UPDATE OF status ON jav_scrape_file_run
		WHEN OLD.status <> NEW.status BEGIN
			INSERT INTO phase_log VALUES (NEW.task_id, NEW.status);
		END;
		CREATE TRIGGER log_result AFTER UPDATE OF status ON jav_scrape_file_task BEGIN
			INSERT INTO phase_log VALUES (NEW.id, NEW.status);
		END`).Error; err != nil {
		test.Fatal(err)
	}
	var rows []*models.JavScrapeFileTask
	for index := range 5 {
		scanVideo := models.Video{Fingerprint: fmt.Sprintf("file-%d", index)}
		if err := conn.Create(&scanVideo).Error; err != nil {
			test.Fatal(err)
		}
		loc, err := store.UpsertVideoLocation(test.Context(), scanVideo.ID, dir.ID, fmt.Sprintf("part-%d/ABC-001.mp4", index), time.Now())
		if err != nil {
			test.Fatal(err)
		}
		row, err := batch.Queue(loc.ID, scanVideo.ID)
		if err != nil {
			test.Fatal(err)
		}
		if row.Status != "pending_scrape" {
			test.Fatalf("initial stage: %s", row.Status)
		}
		rows = append(rows, row)
	}
	var wg sync.WaitGroup
	for _, row := range rows[:4] {
		wg.Go(func() {
			if err := batch.Run(row); err != nil {
				test.Error(err)
			}
		})
	}
	wg.Wait()
	// 最后一个文件命中已完成的共享影片，但还没被元数据 worker 取出。
	queued := rows[4]
	if err := batch.Link(queued); err != nil {
		test.Fatal(err)
	}
	checkQueue := func(status string, coverReady bool) {
		test.Helper()
		detail, err := store.ScrapeDetail(test.Context(), queued.ID)
		if err != nil || detail.Status != status || detail.FileStatus != status || detail.Current != "" || detail.Finished != 0 ||
			detail.JobFinished != 0 || detail.FileStepCount == 0 || len(detail.Steps) < detail.FileStepCount {
			test.Errorf("unexpected %s detail: %+v err=%v", status, detail, err)
			return
		}
		if link := detail.Steps[detail.FileStepCount-1]; link.Name != "link" || link.Status != "success" {
			test.Errorf("unexpected link: %+v", link)
		}
		steps := detail.Steps[detail.FileStepCount:]
		if coverReady {
			if len(steps) != 1 || steps[0].Name != "cover" {
				test.Errorf("expected cover only: %+v", steps)
			}
		} else if len(steps) != 0 || detail.JobStarted != 0 {
			test.Errorf("premature shared steps: %+v", detail)
		}
		waiting, err := store.ScrapePage(test.Context(), dir.ID, status, "", 0)
		if err != nil || len(waiting.Tasks) != 1 || waiting.Tasks[0].ID != queued.ID ||
			waiting.Tasks[0].Current != "" || waiting.Counts["running"] != 0 || waiting.Counts["success"] != 4 {
			test.Errorf("unexpected queue state: %+v err=%v", waiting, err)
		}
	}
	checkQueue("pending_cover", false)
	complete, err := batch.PrepareCover(queued)
	if err != nil {
		test.Fatal(err)
	}
	checkQueue("pending_enrichment", true)
	if err := complete(); err != nil {
		test.Fatal(err)
	}
	if err := batch.Finish(nil); err != nil {
		test.Fatal(err)
	}
	for _, row := range rows {
		var phases []string
		if err := conn.Raw("SELECT phase FROM phase_log WHERE file_id=? ORDER BY rowid", row.ID).Scan(&phases).Error; err != nil {
			test.Fatal(err)
		}
		want := []string{"scraping", "pending_cover", "downloading_cover", "pending_enrichment", "enriching", "success"}
		if !slices.Equal(phases, want) {
			test.Fatalf("file %d stages: %v, want %v", row.ID, phases, want)
		}
	}
	if cache.calls.Load() != 1 {
		test.Fatalf("metadata lookups: %d", cache.calls.Load())
	}
	page, err := store.ScrapePage(test.Context(), dir.ID, "", "", 0)
	if err != nil || page.Total != 5 || page.Counts["success"] != 5 || len(page.Tasks) != 5 {
		detail, _ := store.ScrapeDetail(test.Context(), rows[0].ID)
		for _, step := range detail.Steps {
			if step.Status == "failed" {
				test.Logf("failure: %+v", step)
			}
		}
		test.Fatalf("page=%+v err=%v", page, err)
	}
	for _, row := range rows {
		scanVideo, err := store.GetVideoForJavScan(test.Context(), row.LocationID)
		if err != nil || scanVideo.JavID == nil || *scanVideo.JavID != rows[0].JavID || row.JavID != rows[0].JavID {
			test.Fatalf("unexpected link: %+v %v", scanVideo, err)
		}
		detail, err := store.ScrapeDetail(test.Context(), row.ID)
		if err != nil || !detail.Shared || len(detail.Steps) != 11 {
			test.Fatalf("unexpected steps: %+v %v", detail, err)
		}
		var names []string
		for _, step := range detail.Steps[detail.FileStepCount:] {
			names = append(names, step.Name)
		}
		if !slices.Equal(names, []string{"cover", "studio", "series", "series_studio", "idols"}) {
			test.Fatalf("unexpected shared step order: %v", names)
		}
		shared := detail.Steps[detail.FileStepCount:]
		studios, _ := shared[1].Data["studios"].([]any)
		actors, _ := shared[4].Data["actors"].([]any)
		if len(studios) == 0 || studios[0] != "Studio" || shared[2].Data["series"] != "First" ||
			shared[3].Status != "success" || shared[3].Data["series"] != "First" || shared[3].Data["studio"] != "Studio" ||
			len(actors) != 1 || actors[0] != "Test Actor" {
			test.Fatalf("unexpected shared data: %+v", shared)
		}
		for _, step := range detail.Steps {
			if step.Status == "failed" {
				test.Errorf("step: %+v", step)
			}
		}
	}
	movie, err := store.ScrapeMovie(test.Context(), rows[0].JavID)
	if err != nil || movie.SeriesID == nil || movie.StudioID == nil || !movie.HasIdols {
		test.Fatalf("movie=%+v err=%v", movie, err)
	}
	page, err = store.ScrapePage(test.Context(), dir.ID, "success", "part-2", 0)
	if err != nil || page.Total != 1 || len(page.Tasks) != 1 {
		test.Fatalf("filtered=%+v err=%v", page, err)
	}
	// Simulate a previous incomplete shared result. Only one file is retried.
	ctx := test.Context()
	failed := models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code, Status: "partial", Started: 1, Finished: 2, Steps: []models.JavScrapeStep{{Name: "series", Status: "failed"}}}
	if err := store.SaveMovieTask(&failed); err != nil {
		test.Fatal(err)
	}
	if err := Retry(ctx, rows[0].ID); err != nil {
		test.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); ; {
		page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
		if err != nil {
			test.Fatal(err)
		}
		if page.Counts["success"] == 5 {
			break
		}
		if time.Now().After(end) {
			test.Fatalf("retry did not propagate %+v", page)
		}
		time.Sleep(5 * time.Millisecond)
	}
	for index, row := range rows {
		detail, err := store.ScrapeDetail(ctx, row.ID)
		if err != nil || (detail.ScanID == batch.ID()) != (index > 0) || detail.JobStarted <= 1 || len(detail.Steps) != detail.FileStepCount+5 || detail.Steps[detail.FileStepCount+2].Status != "skipped" {
			test.Fatalf("retry detail %+v err %v", detail, err)
		}
		if step := detail.Steps[detail.FileStepCount+3]; step.Status != "skipped" || step.SkipReason != "series_has_studio" {
			test.Fatalf("unexpected series studio on retry: %+v", step)
		}
		if index > 0 && (detail.Finished != row.Finished || detail.FileStepCount != 6) {
			test.Fatalf("unrelated file overwritten %+v", detail)
		}
	}

}

func TestScanLinkProtectsManualEdits(test *testing.T) {
	conn, err := db.Open(filepath.Join(test.TempDir(), "override.db"))
	if err != nil {
		test.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	defer sqlDB.Close()
	store := db.NewStore(conn)
	dir := models.Directory{Path: test.TempDir()}
	movie := models.Jav{Code: "ABC-001", Title: "Manual"}
	video := models.Video{Fingerprint: "override"}
	for _, row := range []any{&dir, &movie, &video} {
		if err := conn.Create(row).Error; err != nil {
			test.Fatal(err)
		}
	}
	ctx := test.Context()
	if _, err := store.UpsertVideoLocation(ctx, video.ID, dir.ID, "ABC-001.mp4", time.Now()); err != nil {
		test.Fatal(err)
	}
	loc, err := store.UpsertVideoLocation(ctx, video.ID, dir.ID, "ABC-001.mp4", time.Now())
	if err != nil {
		test.Fatal(err)
	}
	scanVideo, err := store.GetVideoForJavScan(ctx, loc.ID)
	if err != nil {
		test.Fatal(err)
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", ":skip").Error; err != nil {
		test.Fatal(err)
	}
	if err := store.LinkScanLocation(ctx, scanVideo, movie.ID); err == nil {
		test.Fatal("stale write accepted")
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", "").Error; err != nil {
		test.Fatal(err)
	}
	if err := store.LinkScanLocation(ctx, scanVideo, movie.ID); err != nil {
		test.Fatal(err)
	}
	current, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: movie.Code, Title: "Network"})
	if err != nil || current.Title != "Manual" {
		test.Fatalf("manual edit overwritten: %+v %v", current, err)
	}
}

func TestSeriesStudioStepOutcomes(test *testing.T) {
	conn, err := db.Open(filepath.Join(test.TempDir(), "series.db"))
	if err != nil {
		test.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	defer sqlDB.Close()
	studio := models.JavStudio{Name: "Studio"}
	series := models.JavSeries{Name: "Series"}
	for _, row := range []any{&studio, &series} {
		if err := conn.Create(row).Error; err != nil {
			test.Fatal(err)
		}
	}
	movie := models.Jav{Code: "ABC-001", StudioID: &studio.ID, SeriesID: &series.ID}
	if err := conn.Create(&movie).Error; err != nil {
		test.Fatal(err)
	}
	batch := Batch{store: db.NewStore(conn)}
	check := func(status, detail string) {
		test.Helper()
		job := models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code}
		work, err := batch.fillCover(test.Context(), &job)
		if err != nil {
			test.Fatal(err)
		}
		if err := work.fillMetadata(test.Context(), &job); err != nil {
			test.Fatal(err)
		}
		if len(job.Steps) != 5 || job.Steps[3].Name != "series_studio" || job.Steps[3].Status != status || job.Steps[3].Data != nil {
			test.Fatalf("unexpected movie job %+v", job)
		}
		step := job.Steps[3]
		if status == "failed" && (!strings.Contains(step.Error, detail) || step.SkipReason != "") ||
			status == "skipped" && (step.SkipReason != detail || step.Error != "") {
			test.Fatalf("unexpected step result %+v", step)
		}
		if (status == "failed") != (job.Status == "partial") {
			test.Fatalf("unexpected job status %q", job.Status)
		}
	}
	if err := conn.Model(&movie).Update("series_id", nil).Error; err != nil {
		test.Fatal(err)
	}
	check("skipped", "no_series")
	if err := conn.Model(&movie).Updates(map[string]any{"series_id": series.ID, "studio_id": nil}).Error; err != nil {
		test.Fatal(err)
	}
	check("skipped", "no_studio")
	if err := conn.Model(&movie).Update("studio_id", studio.ID).Error; err != nil {
		test.Fatal(err)
	}
	if err := conn.Exec(`CREATE TRIGGER reject_link BEFORE UPDATE OF studio_id ON jav_series
	BEGIN SELECT RAISE(ABORT, 'link rejected'); END`).Error; err != nil {
		test.Fatal(err)
	}
	check("failed", "link rejected")
}

func TestRescanRestoresResetStudios(test *testing.T) {
	database, err := db.Open(filepath.Join(test.TempDir(), "reset.db"))
	if err != nil {
		test.Fatal(err)
	}
	store := db.NewStore(database)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := database.DB(); sqlDB.Close() }()
	const testReleaseUnix = 1704067200
	original := models.JavStudio{Name: "Merged"}
	if err := database.Create(&original).Error; err != nil {
		test.Fatal(err)
	}
	series := models.JavSeries{Name: "First series", StudioID: &original.ID}
	if err := database.Create(&series).Error; err != nil {
		test.Fatal(err)
	}
	yes := true
	works := []models.Jav{
		{Code: "CEN-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID, SeriesID: &series.ID},
		{Code: "UNC-001", ReleaseUnix: testReleaseUnix, StudioID: &original.ID, IsUncensored: &yes},
	}
	if err := database.Create(&works).Error; err != nil {
		test.Fatal(err)
	}
	scrape.SetCache(&fakeCache{})
	defer scrape.SetCache(nil)
	ctx := test.Context()
	if err := ResetStudios(ctx); err != nil {
		test.Fatal(err)
	}
	dir := models.Directory{Path: test.TempDir()}
	if err := database.Create(&dir).Error; err != nil {
		test.Fatal(err)
	}
	batch := newBatch(test)
	for _, work := range works {
		video := models.Video{Fingerprint: work.Code}
		if err := database.Create(&video).Error; err != nil {
			test.Fatal(err)
		}
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: work.Code + ".mp4", JavID: &work.ID}
		if err := database.Create(&loc).Error; err != nil {
			test.Fatal(err)
		}
		row, err := batch.Queue(loc.ID, video.ID)
		if err != nil {
			test.Fatal(err)
		}
		if err := batch.Run(row); err != nil {
			test.Fatal(err)
		}
	}
	if err := batch.Finish(nil); err != nil {
		test.Fatal(err)
	}
	var names []string
	if err := database.Raw("SELECT s.name FROM jav j JOIN jav_studio s ON s.id=j.studio_id ORDER BY j.code").Scan(&names).Error; err != nil {
		test.Fatal(err)
	}
	var linked int64
	if err := database.Raw("SELECT count(*) FROM jav_series s JOIN jav j ON j.series_id=s.id AND j.studio_id=s.studio_id WHERE s.id=?", series.ID).Scan(&linked).Error; err != nil || linked != 1 {
		test.Fatalf("series studio not restored: %d, %v", linked, err)
	}
	if !slices.Equal(names, []string{"First Studio", "Second Studio"}) {
		test.Fatalf("unexpected studios after rescan: %v", names)
	}
}

// Queue a persisted file at the point where its movie has already been identified.
func queueMovieFile(test *testing.T, batch *Batch, movie *models.Jav, path string) *models.JavScrapeFileTask {
	test.Helper()
	video := models.Video{Fingerprint: path}
	if err := batch.store.CreateVideo(test.Context(), &video); err != nil {
		test.Fatal(err)
	}
	loc, err := batch.store.UpsertVideoLocation(test.Context(), video.ID, batch.row.DirectoryID, path, time.Now())
	if err != nil {
		test.Fatal(err)
	}
	row, err := batch.Queue(loc.ID, video.ID)
	if err != nil {
		test.Fatal(err)
	}
	row.Code, row.JavID = movie.Code, movie.ID
	return row
}

func TestRescanImmediatelyRetriesMissingSeries(test *testing.T) {
	store := taskDB(test)
	ctx := test.Context()
	dir, err := store.CreateDirectory(ctx, test.TempDir(), false)
	if err != nil {
		test.Fatal(err)
	}
	scrape.SetCache(&fakeCache{})
	defer scrape.SetCache(nil)
	for index, previous := range []string{"failed", "not_found"} {
		test.Run(previous, func(test *testing.T) {
			movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: fmt.Sprintf("ABC-%03d", index+1), ReleaseUnix: 1704067200, Provider: scrape.ProviderJavBus})
			if err != nil {
				test.Fatal(err)
			}
			job := models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code, Finished: now()}
			if err := store.SaveMovieTask(&job); err != nil {
				test.Fatal(err)
			}
			if err := (steps{list: &job.Steps, flush: func() error { return store.SaveMovieTask(&job) }}).record(models.JavScrapeStep{Name: "series", Status: previous}); err != nil {
				test.Fatal(err)
			}
			for attempt, trigger := range []string{"scan", "manual"} {
				batch, err := Start(ctx, dir.ID, trigger, nil)
				if err != nil {
					test.Fatal(err)
				}
				row := queueMovieFile(test, batch, movie, trigger+"/"+movie.Code+".mp4")
				err = batch.Complete(row)
				if finishErr := batch.Finish(err); finishErr != nil || err != nil {
					test.Fatalf("run %v finish %v", err, finishErr)
				}
				detail, err := store.MovieTask(ctx, row.JavID)
				if err != nil {
					test.Fatal(err)
				}
				index := slices.IndexFunc(detail.Steps, func(step models.JavScrapeStep) bool { return step.Name == "series" })
				if index < 0 {
					test.Fatal("missing series step")
				}
				step := detail.Steps[index]
				if attempt == 0 && (step.Status != "success" || step.Data["series"] != "First" || step.SkipReason != "" || step.Error != "") || attempt == 1 && (step.Status != "skipped" || step.SkipReason != "exists") {
					test.Fatalf("%s series step = %+v", trigger, step)
				}
			}
		})
	}
}

func waitSubscribers(test *testing.T, count int) {
	test.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		coordinator.Lock()
		shared := coordinator.running["test"]
		ok := shared != nil && len(shared.subscribers) == count
		coordinator.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	test.Fatal("subscriber timeout")
}

func TestQueuedMovieAcrossBatches(test *testing.T) {
	for _, outcome := range []string{"continue", "cancel", "changed code"} {
		test.Run(outcome, func(test *testing.T) {
			conn := openTaskDB(test)
			store := db.NewStore(conn)
			previous := db.SetDefault(store)
			defer db.SetDefault(previous)
			movie := models.Jav{Code: "ABC-001"}
			if err := conn.Create(&movie).Error; err != nil {
				test.Fatal(err)
			}
			if _, err := store.CreateDirectory(test.Context(), test.TempDir(), false); err != nil {
				test.Fatal(err)
			}
			first, second := newBatch(test), newBatch(test)
			firstMetadata, err := first.prepareCover(first.ctx, queueMovieFile(test, first, &movie, "one.mp4"))
			if err != nil {
				test.Fatal(err)
			}
			secondMetadata, err := second.prepareCover(second.ctx, queueMovieFile(test, second, &movie, "two.mp4"))
			if err != nil {
				test.Fatal(err)
			}
			if !HasActiveMovieWork() {
				test.Fatal("expected queued movie work to be active")
			}
			first.cancel()
			if err := firstMetadata(); !errors.Is(err, context.Canceled) {
				test.Fatalf("first batch cancellation = %v", err)
			}
			var job models.JavScrapeMovieRun
			err = conn.First(&job, movie.ID).Error
			if err != nil || job.Started == 0 || len(job.Steps) != 1 || job.Steps[0].Name != "cover" {
				test.Fatalf("expected one shared cover step, got %+v, err=%v", job, err)
			}
			want := "success"
			switch outcome {
			case "cancel":
				second.cancel()
				want = "canceled"
			case "changed code":
				if err := conn.Model(&movie).Update("code", "ABC-002").Error; err != nil {
					test.Fatal(err)
				}
				want = "failed"
			}
			err = secondMetadata()
			if HasActiveMovieWork() {
				test.Fatal("movie work still active after both subscribers finished")
			}
			if (err == nil) != (want == "success") || errors.Is(err, context.Canceled) != (want == "canceled") {
				test.Fatalf("second batch error = %v, want %s", err, want)
			}
			result, err := store.MovieTask(test.Context(), movie.ID)
			if want == "canceled" {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					test.Fatalf("unexpected result: %+v err=%v", result, err)
				}
				return
			}
			if err != nil || result.Status != want || result.Finished == 0 {
				test.Fatalf("final job = %+v, err=%v, want %s", result, err, want)
			}
			if want != "success" && len(result.Steps) != 1 {
				test.Fatalf("unexpected metadata steps: %+v", result.Steps)
			}
		})
	}
}

func TestRescanAfterSupplyingReleaseDate(t *testing.T) {
	store := taskDB(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir, err := store.CreateDirectory(ctx, t.TempDir(), false)
	check(err)
	movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: "ABC-001", Provider: scrape.ProviderJavBus})
	check(err)
	scrape.SetCache(&fakeCache{})
	defer scrape.SetCache(nil)
	first, err := Start(ctx, dir.ID, "manual", nil)
	check(err)
	file := queueMovieFile(t, first, movie, "ABC-001.mp4")
	check(first.Complete(file))
	check(first.Finish(nil))

	rescan := func() models.JavScrapeMovieTask {
		t.Helper()
		batch, err := Start(ctx, dir.ID, "manual", nil)
		check(err)
		batch.SkipExistingEnrichment = true
		row, err := batch.Queue(file.LocationID, file.VideoID)
		check(err)
		row.Code, row.JavID = movie.Code, movie.ID
		check(batch.Complete(row))
		check(batch.Finish(nil))
		job, err := store.MovieTask(ctx, movie.ID)
		check(err)
		return job
	}
	undated := rescan()
	if len(undated.Steps) < 2 || !undated.Steps[1].Reused || undated.Steps[1].SkipReason != "undated" {
		t.Fatalf("missing date: %+v", undated)
	}
	date := int64(testReleaseUnix)
	_, err = store.UpdateJav(ctx, movie.ID, db.JavUpdateInput{ReleaseUnix: &date}, nil)
	check(err)
	dated := rescan()
	updated, err := store.ScrapeMovie(ctx, movie.ID)
	check(err)
	if updated.StudioID == nil || updated.SeriesID == nil || !updated.HasIdols {
		t.Fatalf("missing metadata after date edit: %+v", updated)
	}
	for _, step := range dated.Steps {
		if step.Reused || step.SkipReason == "undated" {
			t.Fatalf("stale metadata step: %+v", step)
		}
	}
	if next := rescan(); len(next.Steps) < 2 || !next.Steps[1].Reused {
		t.Fatalf("expected reuse after dated lookup: %+v", next)
	}
}

func TestSkipExistingEnrichment(t *testing.T) {
	store := taskDB(t)
	ctx := t.Context()
	dir, err := store.CreateDirectory(ctx, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	cache := &metadataLookupCache{}
	scrape.SetCache(cache)
	defer scrape.SetCache(nil)
	for index, tc := range []struct {
		status, stepStatus, want string
		reuse                    bool
	}{
		{"success", "not_found", "success", true},
		{"partial", "failed", "partial", true},
		{"failed", "failed", "failed", true},
		{"partial", "not_found", "success", true}, // Only the previous cover failed.
		{"canceled", "canceled", "success", false},
		{"failed", "", "success", false},
		{"", "", "success", false},
	} {
		t.Run(tc.status+"/"+tc.stepStatus, func(t *testing.T) {
			movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: fmt.Sprintf("ABC-%03d", index+1), ReleaseUnix: testReleaseUnix, Provider: scrape.ProviderJavBus})
			if err != nil {
				t.Fatal(err)
			}
			previous := models.JavScrapeMovieTask{JavID: movie.ID, Status: tc.status, Finished: 20, Steps: []models.JavScrapeStep{{Name: "cover", Status: "failed"}}}
			if tc.status == "failed" {
				previous.Error = "previous failure"
			}
			if tc.stepStatus != "" {
				previous.Steps = append(previous.Steps, models.JavScrapeStep{Name: "series", Status: tc.stepStatus, Started: 10, Finished: 15, Attempts: []models.ScrapeAttempt{{Provider: "previous"}}})
			}
			if tc.status != "" {
				if err := store.SaveMovieTask(&previous); err != nil {
					t.Fatal(err)
				}
			}
			before := len(cache.keys)
			batch, err := Start(ctx, dir.ID, "manual", nil)
			if err != nil {
				t.Fatal(err)
			}
			batch.SkipExistingEnrichment = true
			file := queueMovieFile(t, batch, movie, movie.Code+".mp4")
			err = batch.Complete(file)
			if finishErr := batch.Finish(err); err != nil || finishErr != nil {
				t.Fatalf("complete %v finish %v", err, finishErr)
			}
			detail, err := store.ScrapeDetail(ctx, file.ID)
			if err != nil || detail.Status != tc.want || len(detail.Steps) < 2 || detail.Steps[0].Name != "cover" || detail.Steps[0].Reused || detail.Steps[0].Status == "failed" {
				t.Fatalf("detail %+v, %v", detail, err)
			}
			if tc.reuse {
				step := detail.Steps[1]
				if len(cache.keys) != before || len(detail.Steps) != 2 || !step.Reused || step.Started != 10 || step.Status != tc.stepStatus || len(step.Attempts) != 1 || step.Attempts[0].Provider != "previous" || detail.Error != previous.Error {
					t.Fatalf("expected previous metadata: %+v", detail)
				}
			} else if detail.Steps[1].Reused || len(cache.keys) == before {
				t.Fatalf("expected fresh metadata: %+v", detail)
			}
		})
	}
}

func TestInterruptedRescanKeepsFileAndEnrichmentResults(t *testing.T) {
	for _, interruption := range []string{"stop", "restart"} {
		t.Run(interruption, func(t *testing.T) {
			store := taskDB(t)
			ctx := t.Context()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			dir, err := store.CreateDirectory(ctx, t.TempDir(), false)
			check(err)
			cache := &metadataLookupCache{}
			scrape.SetCache(cache)
			defer scrape.SetCache(nil)
			movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: "ABC-001", ReleaseUnix: testReleaseUnix, Provider: scrape.ProviderJavBus})
			check(err)
			first, err := Start(ctx, dir.ID, "manual", nil)
			check(err)
			file := queueMovieFile(t, first, movie, "ABC-001.mp4")
			check(first.Complete(file))
			check(first.Finish(nil))
			firstLookups := len(cache.keys)
			if firstLookups == 0 {
				t.Fatal("missing first lookup")
			}
			start := func() (*Batch, *models.JavScrapeFileTask) {
				t.Helper()
				batch, err := Start(ctx, dir.ID, "manual", nil)
				check(err)
				batch.SkipExistingEnrichment = true
				row, err := batch.Queue(file.LocationID, file.VideoID)
				check(err)
				row.Code, row.JavID = movie.Code, movie.ID
				return batch, row
			}
			second, row := start()
			complete, err := second.PrepareCover(row)
			check(err)
			checkPage := func(status string, done int64) {
				t.Helper()
				page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
				check(err)
				if page.Total != 1 || page.Counts[status] != 1 || page.Scan.Total != 1 || page.Scan.Done != done {
					t.Fatalf("counts=%+v scan=%+v", page.Counts, page.Scan)
				}
				rows, err := store.VideoScrapes(ctx, file.VideoID)
				check(err)
				if len(rows) != 1 || rows[0].Status != status || rows[0].ID != file.ID {
					t.Fatalf("video rows: %+v", rows)
				}
			}
			checkPage("pending_enrichment", 0)
			if interruption == "restart" {
				check(store.RecoverScrapes(ctx))
			}
			second.cancel()
			err = complete()
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("stopping: %v", err)
			}
			check(second.Finish(err))
			checkPage("success", 0)
			detail, err := store.ScrapeDetail(ctx, file.ID)
			check(err)
			if detail.ScanID != first.ID() || detail.Finished != file.Finished || len(detail.Steps) != 5 {
				t.Fatalf("previous result lost: %+v", detail)
			}
			third, row := start()
			check(third.Complete(row))
			check(third.Finish(nil))
			checkPage("success", 1)
			detail, err = store.ScrapeDetail(ctx, file.ID)
			check(err)
			if len(cache.keys) != firstLookups || len(detail.Steps) != 5 || !detail.Steps[1].Reused || detail.Steps[0].Reused {
				t.Fatalf("expected fresh cover and reused metadata: %+v", detail)
			}
		})
	}
}

func TestMovieResultBeforeCanceledSubscribersLeave(t *testing.T) {
	for _, cancelAll := range []bool{true, false} {
		t.Run(fmt.Sprintf("cancelAll=%t", cancelAll), func(t *testing.T) {
			store, movie := setupCoverMovie(t)
			first, second := newBatch(t), newBatch(t)
			job := models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code}
			const key = "shared-movie"
			shared := first.subscribe(first.ctx, key, &job, nil)
			defer first.unsubscribe(first.ctx, key, shared)
			other := second.subscribe(second.ctx, key, &job, nil)
			defer second.unsubscribe(second.ctx, key, other)
			select {
			case <-shared.metadataReady:
			case <-shared.done:
				t.Fatalf("cover failed: %v", shared.err)
			}
			// The worker can finish after cancellation but before either file unsubscribes.
			first.cancel()
			if cancelAll {
				second.cancel()
			}
			shared.startMetadata()
			<-shared.done
			result, err := store.MovieTask(t.Context(), movie.ID)
			if cancelAll {
				if !errors.Is(err, gorm.ErrRecordNotFound) || !errors.Is(shared.err, context.Canceled) {
					t.Fatalf("canceled movie: status=%q read=%v work=%v", result.Status, err, shared.err)
				}
			} else if err != nil || result.Status != "success" || shared.err != nil {
				t.Fatalf("active movie: status=%q read=%v work=%v", result.Status, err, shared.err)
			}
		})
	}
}

func TestCanceledEnrichmentKeepsWrittenFieldsAndPriorResult(t *testing.T) {
	store := taskDB(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: "ABC-001", ReleaseUnix: testReleaseUnix, Provider: scrape.ProviderJavBus})
	if err != nil {
		t.Fatal(err)
	}
	previous := models.JavScrapeMovieTask{JavID: movie.ID, Status: "partial", Finished: 10,
		Steps: []models.JavScrapeStep{{Name: "series", Status: "failed", Error: "previous failure"}}}
	if err := store.SaveMovieTask(&previous); err != nil {
		t.Fatal(err)
	}
	// 厂商已写入，系列查询开始时取消影片任务。
	scrape.SetCache(&metadataLookupCache{
		values: map[string]scrape.JavInfo{
			testReleaseKey + "v4:jav:javdatabase:lookup_jav:ABC-001": {ReleaseUnix: testReleaseUnix, Studio: "New Studio"},
		},
		beforeGet: func(key string) {
			if strings.Contains(key, ":avbase:") {
				cancel()
			}
		},
	})
	defer scrape.SetCache(nil)
	batch := newBatch(t)
	shared := &flight{cancel: cancel, done: make(chan struct{}), coverStarted: make(chan struct{}),
		metadataReady: make(chan struct{}), metadataStarted: make(chan struct{})}
	batch.prepareMovie(ctx, "interrupted", models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code}, shared)
	if shared.startMetadata == nil {
		t.Fatalf("cover failed: %v", shared.err)
	}
	shared.startMetadata()
	<-shared.done
	if !errors.Is(shared.err, context.Canceled) {
		t.Fatalf("enrichment error: %v", shared.err)
	}
	updated, err := store.ScrapeMovie(t.Context(), movie.ID)
	if err != nil || updated.StudioID == nil || updated.SeriesID != nil {
		t.Fatalf("committed fields: %+v err=%v", updated, err)
	}
	result, err := store.MovieTask(t.Context(), movie.ID)
	if err != nil || result.Status != "partial" || result.Finished != previous.Finished || len(result.Steps) != 1 || result.Steps[0].Error != "previous failure" {
		t.Fatalf("previous result: %+v err=%v", result, err)
	}
}
