package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"gorm.io/gorm"
	"javboss/internal/models"
)

func seedFileTask(ctx context.Context, store *Store, file *models.JavScrapeFileTask) error {
	var loc models.VideoLocation
	if err := store.conn.First(&loc, file.LocationID).Error; err != nil {
		return err
	}
	file.VideoID = loc.VideoID
	if err := store.QueueScrape(ctx, file); err != nil {
		return err
	}
	if file.Finished != 0 {
		return store.SaveFileTask(file)
	}
	return nil
}

func TestLatestScrapesShareMovieAcrossDirectories(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	ctx := t.Context()
	dirs := []models.Directory{{Path: "/one", LastScanID: 1, ScrapeStatus: "partial"}, {Path: "/two", LastScanID: 2}}
	movie := models.Jav{Code: "ABC-001"}
	videos := []models.Video{{Fingerprint: "first"}, {Fingerprint: "second"}}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []any{&dirs, &movie, &videos} {
		check(conn.Create(r).Error)
	}
	var rows []models.JavScrapeFileTask
	for i, dir := range dirs {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: videos[0].ID, RelativePath: "ABC-001.mp4"}
		check(conn.Create(&loc).Error)
		row := models.JavScrapeFileTask{DirectoryID: dir.ID, ScanID: dir.LastScanID, LocationID: loc.ID, JavID: movie.ID, Status: "success", Finished: int64(i + 1), Steps: []models.JavScrapeStep{{Name: "link", Status: "success"}}}
		check(seedFileTask(t.Context(), store, &row))
		rows = append(rows, row)
	}
	check(conn.Model(&dirs[0]).UpdateColumn("is_delete", nil).Error)
	for _, status := range []string{"partial", "running", "pending", "success"} {
		job := models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code, Status: status, Started: 10, Steps: []models.JavScrapeStep{{Name: "series", Status: status}}}
		check(store.SaveMovieTask(&job))
		want := status
		visibleSteps := 2
		if status == "running" || status == "pending" {
			// 同一影片重试时，已完成的文件不跟随它重新排队。
			want = "partial"
		}
		page, err := store.ScrapePage(ctx, 0, want, "", 0)
		check(err)
		if page.Total != 2 || page.Counts[want] != 2 {
			t.Fatalf("shared status %+v", page)
		}
		directory, err := store.ScrapePage(ctx, dirs[0].ID, "", "", 0)
		check(err)
		if directory.Scan.Status != "completed" || directory.Counts[want] != 1 {
			t.Fatalf("scan status %q, counts %v", directory.Scan.Status, directory.Counts)
		}
		files, err := store.VideoScrapes(ctx, videos[0].ID)
		check(err)
		wantRetry := status != "running" && status != "pending"
		for _, item := range append(page.Tasks, files...) {
			if item.CanRetry != wantRetry {
				t.Fatalf("movie %s: can_retry=%v", status, item.CanRetry)
			}
		}
		for _, row := range rows {
			d, err := store.ScrapeDetail(ctx, row.ID)
			check(err)
			if d.CanRetry != wantRetry || d.Status != want || d.Finished != row.Finished || len(d.Steps) != visibleSteps || (visibleSteps == 2 && d.Steps[1].Status != want) || d.FileStepCount != 1 {
				t.Fatalf("detail %+v", d)
			}
			if status == "running" || status == "pending" {
				if _, err := store.ClaimScrape(ctx, row.ID, 99); !errors.Is(err, ErrScrapeBusy) {
					t.Fatalf("duplicate retry %v", err)
				}
				if _, err := store.ClaimVideoScrape(ctx, videos[0].ID, row.LocationID, 99); !errors.Is(err, ErrScrapeBusy) {
					t.Fatalf("duplicate video scrape %v", err)
				}
				if files, err := store.ClaimDirectoryRetries(ctx, row.DirectoryID, 99); !errors.Is(err, ErrScrapeBusy) || len(files) != 0 {
					t.Fatalf("only shared movie busy: files=%+v err=%v", files, err)
				}
			}
		}
	}
	check(store.SaveScan(ScrapeScan{ID: 3, DirectoryID: dirs[0].ID, Status: "running"}))
	page, err := store.ScrapePage(ctx, 0, "", "", 0)
	check(err)
	files, err := store.VideoScrapes(ctx, videos[0].ID)
	check(err)
	if page.Total != 2 || len(files) != 2 {
		t.Fatalf("page %+v files %+v", page, files)
	}
	check(conn.Model(&dirs[1]).UpdateColumn("is_delete", true).Error)
	page, err = store.ScrapePage(ctx, 0, "", "", 0)
	check(err)
	if page.Total != 1 || page.Tasks[0].DirectoryID != dirs[0].ID {
		t.Fatalf("deleted directory still visible: %+v", page)
	}
	check(conn.Model(&models.VideoLocation{}).Where("id=?", rows[0].LocationID).Update("video_id", videos[1].ID).Error)
	check(conn.Delete(&models.VideoLocation{}, rows[1].LocationID).Error)
	for _, row := range rows {
		if _, err := store.ScrapeDetail(ctx, row.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("stale file %v", err)
		}
	}
}

func TestScrapeFileQueueAndSharedMovieProgress(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	dir := models.Directory{Path: "/queue", LastScanID: 1}
	video := models.Video{Fingerprint: "queue"}
	movie := models.Jav{Code: "TEST-001"}
	for _, record := range []any{&dir, &video, &movie} {
		if err := conn.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: "TEST-001.mp4"}
	if err := conn.Create(&loc).Error; err != nil {
		t.Fatal(err)
	}
	file := models.JavScrapeFileTask{LocationID: loc.ID, DirectoryID: dir.ID, ScanID: dir.LastScanID, JavID: movie.ID,
		Steps: []models.JavScrapeStep{{Name: "link", Status: "success"}}}
	cover := models.JavScrapeStep{Name: "cover", Status: "success"}
	activeCover := []models.JavScrapeStep{{Name: "cover", Status: "running"}}
	activeSeries := []models.JavScrapeStep{cover, {Name: "series", Status: "running"}}
	for _, tc := range []struct {
		name, fileStatus, movieStatus string
		steps                         []models.JavScrapeStep
		wantStatus, current           string
		visible                       int
	}{
		{"cover queued", "pending_cover", "running", activeSeries, "pending_cover", "", 1},
		{"scrape queued", "pending_scrape", "running", activeSeries, "pending_scrape", "", 1},
		{"link active", "scraping", "running", activeSeries, "running", "link", 1},
		{"cover started", "downloading_cover", "running", activeCover, "running", "cover", 2},
		{"metadata queued", "pending_enrichment", "running", activeSeries, "pending_enrichment", "", 2},
		{"cover reused", "downloading_cover", "running", activeSeries, "running", "cover", 2},
		{"metadata started", "enriching", "running", activeSeries, "running", "series", 3},
		{"metadata reused", "enriching", "success", []models.JavScrapeStep{cover, {Name: "series", Status: "success"}}, "running", "", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file.Status = tc.fileStatus
			if err := seedFileTask(t.Context(), store, &file); err != nil {
				t.Fatal(err)
			}
			job := models.JavScrapeMovieTask{JavID: movie.ID, Status: tc.movieStatus, Steps: tc.steps}
			if err := store.SaveMovieTask(&job); err != nil {
				t.Fatal(err)
			}
			detail, err := store.ScrapeDetail(t.Context(), file.ID)
			if err != nil || detail.CanRetry || detail.FileStatus != tc.fileStatus || detail.Status != tc.wantStatus || detail.Current != tc.current || len(detail.Steps) != tc.visible {
				t.Fatalf("detail=%+v err=%v", detail, err)
			}
			files, err := store.VideoScrapes(t.Context(), video.ID)
			if err != nil || len(files) != 1 || files[0].Status != tc.wantStatus || files[0].Current != tc.current {
				t.Fatalf("files=%+v err=%v", files, err)
			}
			page, err := store.ScrapePage(t.Context(), dir.ID, "processing", "", 0)
			if err != nil || page.Total != 1 || len(page.Tasks) != 1 || page.Tasks[0].Status != tc.wantStatus || page.Tasks[0].Current != tc.current {
				t.Fatalf("processing page=%+v err=%v", page, err)
			}
		})
	}
	// 中断时移除运行进度，已结束的结果保持可读。
	ctx := t.Context()
	file.Status, file.Finished = "failed", 10
	file.Error = "previous failure"
	if err := seedFileTask(t.Context(), store, &file); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Started: 1, Status: "running", Steps: activeSeries}); err != nil {
		t.Fatal(err)
	}
	file.Status, file.Finished, file.ScanID = models.ScrapeEnriching, 0, 2
	if err := seedFileTask(t.Context(), store, &file); err != nil {
		t.Fatal(err)
	}
	if err := store.RecoverScrapes(ctx); err != nil {
		t.Fatal(err)
	}
	detail, err := store.ScrapeDetail(ctx, file.ID)
	if err != nil || detail.Status != "failed" || detail.Error != "previous failure" || detail.ScanID != 1 || !detail.CanRetry || len(detail.Steps) != 1 {
		t.Fatalf("previous detail: %+v err=%v", detail, err)
	}
	retry, err := store.ClaimScrape(ctx, file.ID, 99)
	if err != nil || retry.MovieStage() != "" || len(retry.Steps) != 0 {
		t.Fatalf("retry=%+v err=%v", retry, err)
	}
}

func TestScrapePaginationKeepsLocationOrderAcrossScans(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	dir := models.Directory{Path: "/one", LastScanID: 2}
	video := models.Video{Fingerprint: "one"}
	for _, r := range []any{&dir, &video} {
		if err := conn.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := int64(51); i > 0; i-- {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: fmt.Sprintf("%d.mp4", i)}
		if err := conn.Create(&loc).Error; err != nil {
			t.Fatal(err)
		}
		old := models.JavScrapeFileTask{LocationID: loc.ID, DirectoryID: dir.ID, ScanID: 1, Status: "failed", Finished: 1}
		if err := seedFileTask(t.Context(), store, &old); err != nil {
			t.Fatal(err)
		}
		current := models.JavScrapeFileTask{LocationID: loc.ID, DirectoryID: dir.ID, ScanID: 2, Status: "pending_scrape"}
		if i == 1 {
			current.JavID = 5
			current.Status = "pending_cover"
		} else if i == 2 {
			current.JavID = 6
			current.Status = "pending_enrichment"
		}
		if err := seedFileTask(t.Context(), store, &current); err != nil || current.ID != old.ID {
			t.Fatalf("upsert %v %+v", err, current)
		}
		if err := store.SaveFileTask(&old); !errors.Is(err, context.Canceled) {
			t.Fatalf("stale update %v", err)
		}
		if i == 51 {
			current.Status, current.Finished = "canceled", 2
			if err := store.SaveFileTask(&current); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		status, query string
		want          int64
	}{
		{"processing", "", 50},
		{"processing", "51.mp4", 0},
		{"processing", "50.mp4", 1},
		{"pending_scrape", "", 48},
		{"pending_cover", "", 1},
		{"pending_enrichment", "", 1},
		{"failed", "", 1},
		{"success", "", 0},
		{"", "51.mp4", 1},
		{"pending_scrape", "51.mp4", 0},
	} {
		page, err := store.ScrapePage(t.Context(), dir.ID, tc.status, tc.query, 0)
		if err != nil || page.Total != tc.want || int64(len(page.Tasks)) != tc.want || page.Counts["pending_scrape"] != 48 || page.Counts["pending_cover"] != 1 || page.Counts["pending_enrichment"] != 1 || page.Counts["failed"] != 1 {
			t.Fatalf("filter %+v: total %d, rows %d, counts %v, err %v", tc, page.Total, len(page.Tasks), page.Counts, err)
		}
	}
	for _, offset := range []int{0, 50} {
		page, err := store.ScrapePage(t.Context(), dir.ID, "", "", offset)
		if err != nil || page.Total != 51 || len(page.Tasks) != min(50, 51-offset) {
			t.Fatalf("page %+v %v", page, err)
		}
		for i, row := range page.Tasks {
			if row.Filename != fmt.Sprintf("%d.mp4", 51-offset-i) {
				t.Fatalf("file %s at %d", row.Filename, offset+i)
			}
		}
	}
}

func TestScrapePageScopesDirectoryToRunningScan(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	ctx := t.Context()
	dir := models.Directory{Path: "/scan", LastScanID: 2, ScrapeStatus: "running"}
	video := models.Video{Fingerprint: "scan"}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(conn.Create(&dir).Error)
	check(conn.Create(&video).Error)
	for _, file := range []struct {
		name, status     string
		scanID, finished int64
	}{
		{"previous.mp4", "failed", 1, 1},
		{"new.mp4", "", 0, 0},
		{"done.mp4", "skipped", 2, 2},
		{"queued.mp4", "pending_scrape", 2, 0},
	} {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: file.name}
		check(conn.Create(&loc).Error)
		if file.status != "" {
			check(seedFileTask(ctx, store, &models.JavScrapeFileTask{
				LocationID: loc.ID, DirectoryID: dir.ID, ScanID: file.scanID, Status: file.status, Finished: file.finished,
			}))
		}
	}
	for _, tc := range []struct {
		status, query string
		want          int64
	}{
		{"", "", 2},
		{"processing", "", 1},
		{"processed", "", 1},
		{"processed", "queued", 0},
		{"processed", "done", 1},
		{"processed", "previous", 0},
		{"skipped", "done", 1},
		{"failed", "", 0},
		{"", "previous", 0},
	} {
		page, err := store.ScrapePage(ctx, dir.ID, tc.status, tc.query, 0)
		check(err)
		if page.Total != tc.want || int64(len(page.Tasks)) != tc.want || len(page.Counts) != 2 || page.Counts["skipped"] != 1 || page.Counts["pending_scrape"] != 1 {
			t.Fatalf("filter %+v: %+v", tc, page)
		}
	}
	check(store.RecoverScrapes(ctx))
	page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
	check(err)
	if page.Total != 4 || page.Counts["failed"] != 1 || page.Counts["skipped"] != 1 || page.Counts["unprocessed"] != 2 {
		t.Fatalf("after cancellation: %+v", page)
	}
	page, err = store.ScrapePage(ctx, dir.ID, "processed", "", 0)
	check(err)
	if page.Total != 2 || len(page.Tasks) != 2 || page.Tasks[0].Status != "failed" || page.Tasks[1].Status != "skipped" {
		t.Fatalf("processed after cancellation: %+v", page)
	}
}

func TestDirectoryScanLifecycle(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	dir := models.Directory{Path: "/test"}
	if err := conn.Create(&dir).Error; err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	read := func() *ScrapeScan {
		t.Helper()
		p, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
		if err != nil {
			t.Fatal(err)
		}
		return p.Scan
	}
	if got := read(); got != nil && got.ID != 0 {
		t.Fatal("unscanned directory has a scan")
	}
	for i, tc := range []struct {
		status, message string
		recover         bool
	}{
		{"failed", "read failure", false},
		{"canceled", "", false},
		{"canceled", "", true},
		{"completed", "", false},
	} {
		scan := ScrapeScan{ID: int64(i + 1), DirectoryID: dir.ID, Started: 10, Status: "running"}
		if err := store.SaveScan(scan); err != nil {
			t.Fatal(err)
		}
		if got := read(); got.Status != "running" || got.Error != "" {
			t.Fatalf("start: %+v", got)
		}
		if tc.recover {
			if err := store.RecoverScrapes(ctx); err != nil {
				t.Fatal(err)
			}
		} else {
			scan.Status, scan.Error, scan.Finished = tc.status, tc.message, 20
			if err := store.SaveScan(scan); err != nil {
				t.Fatal(err)
			}
		}
		if got := read(); got.Status != tc.status || got.Error != tc.message || got.Finished == 0 {
			t.Fatalf("want %+v, got %+v", tc, got)
		}
	}
}

func TestLinkScanSeries(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	studio := models.JavStudio{Name: "Studio"}
	other := models.JavStudio{Name: "Other"}
	series := models.JavSeries{Name: "Regular"}
	for _, row := range []any{&studio, &other, &series} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		code             string
		studio, seriesID *int64
		wantLink         bool
	}{
		{"ABC-001", &studio.ID, nil, false},
		{"ABC-002", nil, &series.ID, false},
		{"ABC-003", &studio.ID, &series.ID, true},
		{"ABC-004", &other.ID, &series.ID, false},
	} {
		movie := models.Jav{Code: tc.code, StudioID: tc.studio, SeriesID: tc.seriesID}
		if err := conn.Create(&movie).Error; err != nil {
			t.Fatal(err)
		}
		link, err := store.LinkScanSeries(t.Context(), movie.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (link != nil) != tc.wantLink || link != nil && (link.Studio != studio.Name || link.Name != series.Name) {
			t.Fatalf("%s: linked %+v, want link %t", tc.code, link, tc.wantLink)
		}
	}
	var count int64
	if err := conn.Model(&models.JavSeries{}).Where("studio_id=?", studio.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("existing studio links changed: count %d, err %v", count, err)
	}
}

func TestMissingDirectoryPreservesScrapeResults(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := models.Directory{Path: "/missing", LastScanID: 20, ScrapeStatus: "completed", Missing: true}
	video := models.Video{Fingerprint: "missing"}
	check(conn.Create(&dir).Error)
	check(conn.Create(&video).Error)
	loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: "ABC-001.mp4"}
	check(conn.Create(&loc).Error)
	file := models.JavScrapeFileTask{
		DirectoryID: dir.ID, LocationID: loc.ID, ScanID: dir.LastScanID, Code: "ABC-001",
		Status: "failed", Finished: 2, Error: "lookup failed",
		Steps: []models.JavScrapeStep{{Name: "metadata", Status: "failed", Error: "timeout"}},
	}
	check(seedFileTask(t.Context(), store, &file))
	if _, err := store.ClaimDirectoryRetries(ctx, dir.ID, 100); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("bulk retry: %v", err)
	}
	if _, err := store.ClaimScrape(ctx, file.ID, 99); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("individual retry: %v", err)
	}
	detail, err := store.ScrapeDetail(ctx, file.ID)
	check(err)
	if detail.CanRetry || detail.Status != file.Status || detail.Finished != file.Finished || detail.Error != file.Error ||
		detail.Code != file.Code || len(detail.Steps) != 1 || detail.Steps[0].Error != "timeout" {
		t.Fatalf("missing directory task: %+v", detail)
	}
	check(store.SetDirectoryMissing(ctx, dir.ID, false))
	files, err := store.ClaimDirectoryRetries(ctx, dir.ID, 100)
	check(err)
	if len(files) != 1 || files[0].ID != file.ID {
		t.Fatalf("retry after directory restored: %+v", files)
	}
}

func TestClaimDirectoryRetriesIncludesOlderScans(t *testing.T) {
	conn := openTestDB(newTestDependencies(), t)
	store := NewStore(conn)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := models.Directory{Path: "/retry", LastScanID: 20, ScrapeStatus: "running"}
	video := models.Video{Fingerprint: "retry"}
	movie := models.Jav{Code: "ABC-001"}
	check(conn.Create(&dir).Error)
	check(conn.Create(&video).Error)
	check(conn.Create(&movie).Error)
	check(store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "partial", Finished: 2}))
	statuses := []string{"success", "skipped", "unprocessed", "unmatched"}
	var retryLocations []int64
	for seq := int64(1); seq <= 58; seq++ {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: fmt.Sprintf("%d.mp4", seq)}
		check(conn.Create(&loc).Error)
		row := models.JavScrapeFileTask{DirectoryID: dir.ID, LocationID: loc.ID, ScanID: 20, Status: "failed", Finished: 2, Error: "previous"}
		switch {
		case seq == 58:
			row.ScanID = 19
		case seq > 53:
			row.Status = statuses[seq-54]
		case seq > 51:
			row.Status, row.JavID = "success", movie.ID
		}
		check(seedFileTask(t.Context(), store, &row))
		if seq <= 53 || seq == 58 {
			retryLocations = append(retryLocations, loc.ID)
		}
	}
	if _, err := store.ClaimDirectoryRetries(ctx, dir.ID+1, 100); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown directory: %v", err)
	}
	if _, err := store.ClaimDirectoryRetries(ctx, dir.ID, 100); !errors.Is(err, ErrScrapeBusy) {
		t.Fatalf("running scan: %v", err)
	}
	check(store.SaveScan(ScrapeScan{ID: 20, DirectoryID: dir.ID, Status: "completed", Finished: 3}))
	page, err := store.ScrapePage(ctx, dir.ID, "processed", "", 50)
	check(err)
	if page.Total != 57 || len(page.Tasks) != 7 || page.Counts["partial"] != 2 || page.Counts["unprocessed"] != 1 {
		t.Fatalf("processed before retry: %+v", page)
	}
	files, err := store.ClaimDirectoryRetries(ctx, dir.ID, 100)
	check(err)
	if len(files) != 54 {
		t.Fatalf("claimed %d files", len(files))
	}
	page, err = store.ScrapePage(ctx, dir.ID, "processed", "", 0)
	check(err)
	if page.Total != 3 || len(page.Tasks) != 3 {
		t.Fatalf("processed during retry: %+v", page)
	}
	for index, file := range files {
		if file.LocationID != retryLocations[index] || file.ScanID != 100 || file.VideoID != video.ID || file.Status != models.ScrapePendingScrape || file.Finished != 0 || file.Error != "" || file.JavID != 0 {
			t.Fatalf("claimed file %d: %+v", index, file)
		}
	}
	if _, err := store.ClaimDirectoryRetries(ctx, dir.ID, 100); !errors.Is(err, ErrScrapeBusy) {
		t.Fatalf("duplicate retry: %v", err)
	}
	var untouched int64
	check(conn.Model(&models.JavScrapeFileTask{}).Where("finished=2").Count(&untouched).Error)
	if untouched != 58 {
		t.Fatalf("untouched files: %d", untouched)
	}

}
