package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"gorm.io/gorm"
	"javboss/internal/models"
)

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
	var rows []models.JavScrapeTask
	for i, dir := range dirs {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: videos[0].ID, RelativePath: "ABC-001.mp4"}
		check(conn.Create(&loc).Error)
		row := models.JavScrapeTask{DirectoryID: dir.ID, ScanID: dir.LastScanID, Sequence: 1, LocationID: loc.ID, VideoID: loc.VideoID, JavID: movie.ID, Status: "success", Finished: int64(i + 1), Steps: []models.JavScrapeStep{{Name: "link", Status: "success"}}}
		check(store.QueueScrape(&row))
		rows = append(rows, row)
	}
	check(conn.Model(&dirs[0]).UpdateColumn("is_delete", nil).Error)
	for _, status := range []string{"partial", "running", "pending", "success"} {
		job := models.JavScrapeJob{JavID: movie.ID, Code: movie.Code, Status: status, Started: 10, Steps: []models.JavScrapeStep{{Name: "series", Status: status}}}
		check(store.SaveJob(&job))
		want := status
		if status == "pending" {
			want = "pending_enrichment"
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
		for _, row := range rows {
			d, err := store.ScrapeDetail(ctx, row.ID)
			check(err)
			if d.Status != want || d.Finished != row.Finished || len(d.Steps) != 2 || d.Steps[1].Status != status || d.FileStepCount != 1 {
				t.Fatalf("detail %+v", d)
			}
			if status == "running" || status == "pending" {
				if _, err := store.ClaimScrape(ctx, row.ID); !errors.Is(err, ErrScrapeBusy) {
					t.Fatalf("duplicate retry %v", err)
				}
			}
		}
	}
	check(store.SaveScan(ScrapeScan{ID: 3, DirectoryID: dirs[0].ID, Status: "running"}))
	page, err := store.ScrapePage(ctx, 0, "", "", 0)
	check(err)
	files, err := store.VideoScrapes(ctx, videos[0].ID)
	check(err)
	if page.Total != 1 || len(files) != 2 {
		t.Fatalf("page %+v files %+v", page, files)
	}
	check(conn.Model(&dirs[1]).UpdateColumn("is_delete", true).Error)
	page, err = store.ScrapePage(ctx, 0, "", "", 0)
	check(err)
	if page.Total != 0 {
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

func TestScrapePaginationUsesCurrentScanSequence(t *testing.T) {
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
		old := models.JavScrapeTask{LocationID: loc.ID, VideoID: video.ID, DirectoryID: dir.ID, ScanID: 1, Sequence: 52 - i, Status: "failed", Finished: 1}
		if err := store.QueueScrape(&old); err != nil {
			t.Fatal(err)
		}
		current := models.JavScrapeTask{LocationID: loc.ID, VideoID: video.ID, DirectoryID: dir.ID, ScanID: 2, Sequence: i, Filename: loc.RelativePath, Status: "pending"}
		if i == 1 {
			current.JavID = 5
		}
		if err := store.QueueScrape(&current); err != nil || current.ID != old.ID {
			t.Fatalf("upsert %v %+v", err, current)
		}
		if err := store.SaveTask(&old); !errors.Is(err, context.Canceled) {
			t.Fatalf("stale update %v", err)
		}
	}
	if err := conn.Model(&models.JavScrapeTask{}).Where("directory_id=? AND sequence=51", dir.ID).Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status, query string
		want          int64
	}{
		{"pending_scrape", "", 49},
		{"pending_enrichment", "", 1},
		{"failed", "", 1},
		{"success", "", 0},
		{"", "51.mp4", 1},
		{"pending_scrape", "51.mp4", 0},
	} {
		page, err := store.ScrapePage(t.Context(), dir.ID, tc.status, tc.query, 0)
		if err != nil || page.Total != tc.want || int64(len(page.Tasks)) != tc.want || page.Counts["pending_scrape"] != 49 || page.Counts["pending_enrichment"] != 1 || page.Counts["failed"] != 1 {
			t.Fatalf("filter %+v: total %d, rows %d, counts %v, err %v", tc, page.Total, len(page.Tasks), page.Counts, err)
		}
	}
	for _, offset := range []int{0, 50} {
		page, err := store.ScrapePage(t.Context(), dir.ID, "", "", offset)
		if err != nil || page.Total != 51 || len(page.Tasks) != min(50, 51-offset) {
			t.Fatalf("page %+v %v", page, err)
		}
		for i, row := range page.Tasks {
			if row.Sequence != int64(offset+i+1) {
				t.Fatalf("sequence %d at %d", row.Sequence, offset+i)
			}
		}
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
	english := models.JavSeries{Name: "English", IsEnglish: true}
	for _, row := range []any{&studio, &other, &series, &english} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		code                     string
		studio, regular, english *int64
		names                    []string
	}{
		{"ABC-001", &studio.ID, nil, nil, nil},
		{"ABC-002", nil, &series.ID, nil, nil},
		{"ABC-003", &studio.ID, &series.ID, &english.ID, []string{english.Name, series.Name}},
		{"ABC-004", &other.ID, &series.ID, &english.ID, nil},
	} {
		m := models.Jav{Code: tc.code, StudioID: tc.studio, SeriesID: tc.regular, SeriesEnID: tc.english}
		if err := conn.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		links, err := store.LinkScanSeries(t.Context(), m.ID)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, link := range links {
			if link.Studio != studio.Name || link.IsEnglish != (link.Name == english.Name) {
				t.Fatalf("%s: linked %+v", tc.code, link)
			}
			names = append(names, link.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, tc.names) {
			t.Fatalf("%s: linked %v, want %v", tc.code, names, tc.names)
		}
	}
	var count int64
	if err := conn.Model(&models.JavSeries{}).Where("studio_id=?", studio.ID).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("existing studio links changed: count %d, err %v", count, err)
	}
}
