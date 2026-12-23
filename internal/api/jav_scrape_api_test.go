package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"javboss/internal/db"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

func TestScrapeSnapshotsRetryAndRecovery(t *testing.T) {
	conn := javEditTestDB(t)
	router := gin.New()
	scrapeRoutes(router)
	request := func(method, path string, status int, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/jav/scrape/"+path, nil))
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	request("GET", "tasks/0", 400, nil)
	request("GET", "tasks/99", 404, nil)

	dir := models.Directory{Path: t.TempDir()}
	v := models.Video{Fingerprint: "test", JavScrapeOverride: ":skip"}
	for _, r := range []any{&dir, &v} {
		if err := conn.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := db.Default()
	ctx := t.Context()
	loc, err := store.UpsertVideoLocation(ctx, v.ID, dir.ID, "test.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err := task.Start(ctx, dir.ID, "manual", nil)
	if err != nil {
		t.Fatal(err)
	}
	row, err := b.Queue(loc.ID, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("tasks/%d", row.ID)
	request("POST", path+"/cancel", http.StatusNotFound, nil)
	request("POST", path+"/retry", 409, nil)
	if err := b.Run(row); err != nil {
		t.Fatal(err)
	}
	var current db.ScrapeListItem
	request("GET", path, 200, &current)
	if current.CanRetry || current.Status != "skipped" {
		t.Fatalf("completed file during scan: %+v", current)
	}
	request("POST", path+"/retry", http.StatusConflict, nil)
	var active db.ScrapePage
	request("GET", fmt.Sprintf("tasks?directory_id=%d", dir.ID), 200, &active)
	if active.Total != 1 || active.Counts["skipped"] != 1 || active.Scan.Done != 1 || active.Scan.Total != 1 {
		t.Fatalf("current scan after rejected retry: %+v", active)
	}
	if err := b.Finish(nil); err != nil {
		t.Fatal(err)
	}
	request("POST", path+"/retry", 200, nil)
	for end := time.Now().Add(5 * time.Second); ; {
		var d db.ScrapeListItem
		request("GET", path, 200, &d)
		if d.Status == "skipped" && len(d.Steps) == 1 && d.ID == row.ID {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("retry %+v", d)
		}
		time.Sleep(10 * time.Millisecond)
	}
	next, err := task.Start(ctx, dir.ID, "manual", nil)
	if err != nil {
		t.Fatal(err)
	}
	var page db.ScrapePage
	request("GET", fmt.Sprintf("tasks?directory_id=%d", dir.ID), 200, &page)
	if page.Total != 0 || len(page.Tasks) != 0 || len(page.Counts) != 0 || page.Scan.ID != next.ID() || page.Scan.Total != 0 {
		t.Fatalf("page %+v", page)
	}
	var files []db.ScrapeListItem
	request("GET", fmt.Sprintf("videos/%d/tasks", v.ID), 200, &files)
	if len(files) != 1 || files[0].ID != row.ID {
		t.Fatalf("files %+v", files)
	}
	again, err := next.Queue(loc.ID, v.ID)
	if err != nil || again.ID != row.ID {
		t.Fatalf("requeue %+v %v", again, err)
	}
	if err := store.RecoverScrapes(ctx); err != nil {
		t.Fatal(err)
	}
	var d db.ScrapeListItem
	request("GET", path, 200, &d)
	if d.Status != "skipped" || len(d.Steps) != 1 {
		t.Fatalf("recovery %+v", d)
	}
	next.Finish(ctx.Err())
}

func TestScrapeEventStream(t *testing.T) {
	javEditTestDB(t)
	router := gin.New()
	scrapeRoutes(router)
	srv := httptest.NewServer(router)
	defer srv.Close()
	client := &http.Client{Timeout: 4 * time.Second}
	res, err := client.Get(srv.URL + "/jav/scrape/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	reader := bufio.NewReader(res.Body)
	read := func() string {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "data: ") {
			t.Fatalf("invalid SSE %q %v", line, err)
		}
		reader.ReadString('\n')
		return line
	}
	first := read()
	b, err := task.Start(t.Context(), 0, "manual", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Finish(nil)
	if read() == first {
		t.Fatal("revision did not change")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", fmt.Sprintf("/jav/scrape/scans/%d/cancel", b.ID()), nil))
	if w.Code != 204 {
		t.Fatalf("cancel: %d", w.Code)
	}
}

func TestScrapeVideoByLocation(t *testing.T) {
	conn := javEditTestDB(t)
	router := gin.New()
	scrapeRoutes(router)
	dir := models.Directory{Path: t.TempDir()}
	video := models.Video{Fingerprint: "single-scrape", JavScrapeOverride: ":skip"}
	movie := models.Jav{Code: "ABC-123"}
	for _, record := range []any{&dir, &video, &movie} {
		if err := conn.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := db.Default()
	location, err := store.UpsertVideoLocation(t.Context(), video.ID, dir.ID, "unknown.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.UpsertVideoLocation(t.Context(), video.ID, dir.ID, "folder/ABC-123.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	router.GET("/videos/:id/jav-scrape/possible-codes", getVideoJavScrapePossibleCodes)
	rec := httptest.NewRecorder()
	path := fmt.Sprintf("/videos/%d/jav-scrape/possible-codes?location_id=%d", video.ID, other.ID)
	router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ABC-123.mp4") {
		t.Fatalf("selected filename: %d %s", rec.Code, rec.Body)
	}
	post := func(id, locationID int64, status int) int64 {
		t.Helper()
		body := fmt.Sprintf(`{"location_id":%d}`, locationID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", fmt.Sprintf("/videos/%d/scrape", id), strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s: got %d %s, want %d", body, rec.Code, rec.Body, status)
		}
		var result struct{ ID int64 }
		if status == http.StatusAccepted {
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.ID == 0 {
				t.Fatalf("invalid response: %s", rec.Body)
			}
		}
		return result.ID
	}
	post(video.ID, 0, 400)
	post(video.ID+1, location.ID, 404)
	router.PATCH("/videos/:id/jav-scrape", updateVideoJavScrapeSettings)
	var previous int64
	for _, tc := range []struct{ mode, code, want, override string }{
		{"auto", "", "unmatched", ""},
		{"code", "abc-123", "success", movie.Code},
	} {
		body := fmt.Sprintf(`{"mode":%q,"code":%q}`, tc.mode, tc.code)
		saved := httptest.NewRecorder()
		router.ServeHTTP(saved, httptest.NewRequest("PATCH", fmt.Sprintf("/videos/%d/jav-scrape", video.ID), strings.NewReader(body)))
		if saved.Code != http.StatusOK {
			t.Fatal(saved.Body.String())
		}
		rows, err := store.VideoScrapes(t.Context(), video.ID)
		if err != nil || (previous == 0 && len(rows) != 0) || (previous != 0 && (len(rows) != 1 || rows[0].Status != "unmatched")) {
			t.Fatalf("saving changed task history: %+v err=%v", rows, err)
		}
		id := post(video.ID, location.ID, 202)
		if previous != 0 && previous != id {
			t.Fatal("did not reuse location task")
		}
		previous = id
		for deadline := time.Now().Add(5 * time.Second); ; {
			detail, err := store.ScrapeDetail(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			if detail.Finished > 0 || time.Now().After(deadline) {
				if detail.Status != tc.want || detail.LocationID != location.ID || detail.Finished == 0 {
					t.Fatalf("unexpected result: %+v", detail)
				}
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		current, err := store.GetVideoForJavScan(t.Context(), location.ID)
		if err != nil || current.JavScrapeOverride != tc.override || current.JavCode != tc.override {
			t.Fatalf("video=%+v err=%v", current, err)
		}
	}
	if _, err := store.ClaimScrape(t.Context(), previous, 99); err != nil {
		t.Fatal(err)
	}
	post(video.ID, location.ID, 409)
	current, err := store.GetVideoForJavScan(t.Context(), location.ID)
	if err != nil || current.JavScrapeOverride != movie.Code || current.JavCode != movie.Code {
		t.Fatalf("busy request changed video: %+v err=%v", current, err)
	}
}

func TestUpdateVideoJavScrapeSettingsBatch(t *testing.T) {
	router := gin.New()
	router.PATCH("/videos/jav-scrape", updateVideoJavScrapeSettingsBatch)
	const original = ":manual:ABC-123"
	for _, tc := range []struct {
		name, body string
		status     int
		override   string
	}{
		{"filename keeps links", `{"ids":[1,2,1],"mode":"auto"}`, 200, ""},
		{"skip clears all copies", `{"ids":[1,2,1],"mode":"skip"}`, 200, models.JavScrapeOverrideSkip},
		{"missing video rolls back", `{"ids":[1,2,99],"mode":"skip"}`, 404, original},
		{"missing mode", `{"ids":[1]}`, 400, original},
		{"invalid id", `{"ids":[1,0],"mode":"skip"}`, 400, original},
		{"empty selection", `{"ids":[],"mode":"auto"}`, 400, original},
		{"forced code unsupported", `{"ids":[1],"mode":"code","code":"ABC-123"}`, 400, original},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := javEditTestDB(t)
			dir := models.Directory{Path: t.TempDir()}
			movie := models.Jav{Code: "ABC-123"}
			for _, row := range []any{&dir, &movie} {
				if err := conn.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			for id := int64(1); id <= 3; id++ {
				video := models.Video{ID: id, Fingerprint: fmt.Sprint(id), JavScrapeOverride: original}
				if err := conn.Create(&video).Error; err != nil {
					t.Fatal(err)
				}
				for copyIndex := range 2 {
					location := models.VideoLocation{VideoID: id, DirectoryID: dir.ID, RelativePath: fmt.Sprintf("%d-%d.mp4", id, copyIndex), JavID: &movie.ID}
					if err := conn.Create(&location).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest("PATCH", "/videos/jav-scrape", strings.NewReader(tc.body)))
			if rec.Code != tc.status || (tc.status == 200 && rec.Body.String() != `{"updated":2}`) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			var videos []models.Video
			if err := conn.Preload("Locations").Find(&videos).Error; err != nil {
				t.Fatal(err)
			}
			if len(videos) != 3 {
				t.Fatal("unexpected video count")
			}
			for _, video := range videos {
				want := tc.override
				if video.ID == 3 {
					want = original
				}
				if video.JavScrapeOverride != want || len(video.Locations) != 2 {
					t.Fatalf("unexpected video %d: %q, %d locations", video.ID, video.JavScrapeOverride, len(video.Locations))
				}
				for _, location := range video.Locations {
					if (location.JavID == nil) != (want == models.JavScrapeOverrideSkip) {
						t.Fatalf("unexpected link for location %d", location.ID)
					}
				}
			}
		})
	}
}

func TestScrapeTasksReportsDirectoryRetryWithEmptyQueue(t *testing.T) {
	conn := javEditTestDB(t)
	router := gin.New()
	scrapeRoutes(router)
	dirs := []models.Directory{
		{Path: t.TempDir(), LastScanID: 17, ScrapeStatus: "completed"},
		{Path: t.TempDir()},
	}
	if err := conn.Create(&dirs).Error; err != nil {
		t.Fatal(err)
	}
	check := func(dir models.Directory, retrying bool) {
		t.Helper()
		response := httptest.NewRecorder()
		path := fmt.Sprintf("/jav/scrape/tasks?directory_id=%d", dir.ID)
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		var page struct {
			db.ScrapePage
			Retrying bool `json:"retrying"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &page) != nil ||
			page.Retrying != retrying || page.Total != 0 || page.Scan == nil || page.Scan.ID != dir.LastScanID || page.Scan.Status != dir.ScrapeStatus {
			t.Fatalf("expected retrying=%t for directory %d, got %s", retrying, dir.ID, response.Body)
		}
	}
	batch, err := task.Start(t.Context(), dirs[0].ID, "retry", nil)
	if err != nil {
		t.Fatal(err)
	}
	check(dirs[0], true)
	check(dirs[1], false)
	if err := batch.Finish(nil); err != nil {
		t.Fatal(err)
	}
	check(dirs[0], false)
}

func TestDirectoryRetryReprocessesSharedEnrichmentAndFileFailures(t *testing.T) {
	conn := javEditTestDB(t)
	router := gin.New()
	scrapeRoutes(router)
	dir := models.Directory{Path: t.TempDir(), LastScanID: 17, ScrapeStatus: "canceled", ScrapeTotal: 5, ScrapeDone: 2}
	movie := models.Jav{Code: "ABC-001"}
	video := models.Video{Fingerprint: "shared"}
	skipped := models.Video{Fingerprint: "skip", JavScrapeOverride: models.JavScrapeOverrideSkip}
	for _, row := range []any{&dir, &movie, &video, &skipped} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := db.Default()
	if err := store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "partial", Finished: 1, Steps: []models.JavScrapeStep{{Name: "series", Status: "failed", Reused: true}}}); err != nil {
		t.Fatal(err)
	}
	for index := range 3 {
		loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: fmt.Sprintf("ABC-001-CD%d.mp4", index+1), JavID: &movie.ID}
		file := models.JavScrapeFileTask{DirectoryID: dir.ID, ScanID: 17, JavID: movie.ID, Status: "success", Finished: 1}
		if index == 2 {
			loc.VideoID, loc.JavID = skipped.ID, nil
			file.JavID, file.Status = 0, "failed"
		}
		if err := conn.Create(&loc).Error; err != nil {
			t.Fatal(err)
		}
		file.LocationID, file.VideoID = loc.ID, loc.VideoID
		if index == 2 {
			file.ScanID = 16
		}
		if err := store.QueueScrape(t.Context(), &file); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveFileTask(&file); err != nil {
			t.Fatal(err)
		}
	}
	retry := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/jav/scrape/directories/%d/retry", dir.ID), nil))
		return response
	}
	// A shared movie running elsewhere must also prevent claiming the unrelated failure.
	if err := store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if response := retry(); response.Code != http.StatusConflict {
		t.Fatalf("busy retry: %d %s", response.Code, response.Body)
	}
	page, err := store.ScrapePage(t.Context(), dir.ID, "", "", 0)
	if err != nil || page.Counts["partial"] != 2 || page.Counts["failed"] != 1 {
		t.Fatalf("rejected retry changed results: %+v err=%v", page, err)
	}
	if err := store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "canceled"}); err != nil {
		t.Fatal(err)
	}
	response := retry()
	var result struct {
		Count int `json:"count"`
	}
	if response.Code != http.StatusAccepted || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Count != 3 {
		t.Fatalf("retry: %d %s", response.Code, response.Body)
	}
	for end := time.Now().Add(5 * time.Second); ; {
		page, err := store.ScrapePage(t.Context(), dir.ID, "", "", 0)
		if err != nil {
			t.Fatal(err)
		}
		if page.Scan.Total != 5 || page.Scan.Done != 2 || page.Scan.Status != "canceled" || page.Scan.ID != 17 {
			t.Fatalf("directory retry changed scan: %+v", page.Scan)
		}
		if page.Counts["success"] == 2 && page.Counts["skipped"] == 1 {
			job, err := store.MovieTask(t.Context(), movie.ID)
			if err != nil || job.Status != "success" || len(job.Steps) != 5 || job.Steps[2].Reused || job.Steps[2].SkipReason != "undated" {
				t.Fatalf("movie result: %+v %v", job, err)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatalf("retry did not finish: %+v", page)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
