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
	row, err := b.Queue(loc.ID, v.ID, loc.RelativePath)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("tasks/%d", row.ID)
	request("POST", path+"/cancel", http.StatusNotFound, nil)
	request("POST", path+"/retry", 409, nil)
	if err := b.Run(row); err != nil {
		t.Fatal(err)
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
	if page.Total != 0 || page.Scan.ID != next.ID() {
		t.Fatalf("page %+v", page)
	}
	var files []db.ScrapeListItem
	request("GET", fmt.Sprintf("videos/%d/tasks", v.ID), 200, &files)
	if len(files) != 1 || files[0].ID != row.ID {
		t.Fatalf("files %+v", files)
	}
	again, err := next.Queue(loc.ID, v.ID, loc.RelativePath)
	if err != nil || again.ID != row.ID {
		t.Fatalf("requeue %+v %v", again, err)
	}
	if err := store.RecoverScrapes(ctx); err != nil {
		t.Fatal(err)
	}
	var d db.ScrapeListItem
	request("GET", path, 200, &d)
	if d.Status != "canceled" {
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
