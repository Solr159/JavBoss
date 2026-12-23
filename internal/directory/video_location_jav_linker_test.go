package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

// The initial response includes a series, but the scan must still use AVBASE.
type delayedSeriesCache struct {
	coverURL string
	blocked  chan struct{}
	release  chan struct{}
}

func (*delayedSeriesCache) Set(string, []byte, time.Time) error { return nil }
func (c *delayedSeriesCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	_, tail, _ := strings.Cut(key, ":lookup_jav:")
	code, _, _ := strings.Cut(tail, ":")
	info := scrape.JavInfo{Code: code, Title: "Test", ReleaseUnix: 1704067200, Actors: []string{"Actor"}}
	switch {
	case strings.Contains(key, ":javbus:"):
		info.Provider = scrape.ProviderJavBus
		info.Series = "Initial"
		info.CoverURL = c.coverURL
	case strings.Contains(key, ":javdatabase:"):
		info.Studio = "Studio"
	case strings.Contains(key, ":avbase:"):
		c.blocked <- struct{}{}
		<-c.release
		info.Series = "Preferred"
	default:
		return []byte(`{"status":"not_found"}`), true, nil
	}
	data, err := json.Marshal(map[string]any{"status": "hit", "data": info})
	return data, true, err
}

func TestLinkProgressDoesNotWaitForMovieEnrichment(t *testing.T) {
	for _, stop := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%t", stop), func(t *testing.T) {
			// 超过旧的 256 个文件窗口，元数据全部阻塞时仍应下载最后一张封面。
			const count = 260
			conn, err := db.Open(filepath.Join(t.TempDir(), "links.db"))
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := conn.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			store := db.NewStore(conn)
			previous := db.SetDefault(store)
			defer db.SetDefault(previous)
			dir := models.Directory{Path: t.TempDir()}
			if err := conn.Create(&dir).Error; err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/jpeg")
				_, _ = w.Write([]byte(strings.Repeat("x", 8192)))
			}))
			defer server.Close()
			cover.Init(t.TempDir(), nil)
			defer cover.Init("", nil)
			cache := &delayedSeriesCache{server.URL + "/cover.jpg", make(chan struct{}, count), make(chan struct{})}
			scrape.SetCache(cache)
			defer scrape.SetCache(nil)
			release := sync.OnceFunc(func() { close(cache.release) })
			p := &directoryScanProgress{}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), directoryScanProgressKey{}, p))
			defer cancel()
			batch, err := task.Start(ctx, dir.ID, "test", nil)
			if err != nil {
				t.Fatal(err)
			}
			finish := sync.OnceValue(func() error { return batch.Finish(nil) })
			defer finish()
			links := &javLinkBatch{ctx: ctx, batch: batch, tasks: make(chan *models.JavScrapeFileTask, count), seen: make(map[int64]struct{})}
			for i := range count {
				code := fmt.Sprintf("ABC-%03d", i+101)
				v := models.Video{Fingerprint: code, DurationSec: 1800}
				if err := conn.Create(&v).Error; err != nil {
					t.Fatal(err)
				}
				loc, err := store.UpsertVideoLocation(ctx, v.ID, dir.ID, code+".mp4", time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if err := links.Enqueue(loc); err != nil {
					t.Fatal(err)
				}
			}
			links.start()
			done := make(chan struct{})
			go func() { links.Wait(); close(done) }()
			defer func() { release(); <-done }()
			deadline := time.After(45 * time.Second)
			for range task.MetadataConcurrency {
				select {
				case <-cache.blocked:
				case <-deadline:
					t.Fatal("movie workers did not reach series lookup")
				}
			}
			linked := make(chan struct{})
			go func() { links.workers.Wait(); close(linked) }()
			select {
			case <-linked:
			case <-deadline:
				t.Fatal("file workers stalled behind movie enrichment")
			}
			p.mu.Lock()
			actual := p.ScrapedVideoCount
			p.mu.Unlock()
			if actual != count {
				t.Fatalf("linked %d/%d while enrichment was blocked", actual, count)
			}
			select {
			case <-done:
				t.Fatal("scan finished before enrichment")
			default:
			}
			allTasks := func(ctx context.Context) (db.ScrapePage, error) {
				page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
				for err == nil && int64(len(page.Tasks)) < page.Total {
					var more db.ScrapePage
					more, err = store.ScrapePage(ctx, dir.ID, "", "", len(page.Tasks))
					if len(more.Tasks) == 0 {
						break
					}
					page.Tasks = append(page.Tasks, more.Tasks...)
				}
				return page, err
			}
			// All covers must finish even while all metadata slots are blocked.
			for {
				page, err := allTasks(ctx)
				if err != nil {
					t.Fatal(err)
				}
				ready := 0
				for _, row := range page.Tasks {
					if cover.Exists(row.Code) {
						ready++
					}
				}
				if ready == count && page.Counts["pending_enrichment"] == count-task.MetadataConcurrency && page.Counts["running"] == task.MetadataConcurrency {
					queued := 0
					for _, row := range page.Tasks {
						if row.Status != "pending_enrichment" {
							continue
						}
						d, err := store.ScrapeDetail(ctx, row.ID)
						// The cover file can appear before the movie step is saved.
						if err == nil && len(d.Steps) == d.FileStepCount {
							continue
						}
						if err != nil || d.Current != "" || len(d.Steps) != d.FileStepCount+1 || d.Steps[d.FileStepCount].Name != "cover" || d.Steps[d.FileStepCount].Status != "success" {
							t.Fatalf("queued metadata detail=%+v err=%v", d, err)
						}
						queued++
					}
					if queued == count-task.MetadataConcurrency {
						break
					}
				}
				select {
				case <-deadline:
					t.Fatalf("covers=%d/%d counts=%v", ready, count, page.Counts)
				case <-time.After(10 * time.Millisecond):
				}
			}
			want := "success"
			if stop {
				cancel()
				want = "unprocessed"
			}
			release()
			<-done
			if err := finish(); err != nil {
				t.Fatal(err)
			}
			page, err := allTasks(t.Context())
			if err != nil || page.Counts[want] != count {
				t.Fatalf("finished counts=%v err=%v", page.Counts, err)
			}
			if page.Scan.Total != int64(count) {
				t.Fatalf("registered files: %+v", page.Scan)
			}
			if stop {
				if page.Scan.Done != 0 {
					t.Fatalf("stopped scan progress: %+v", page.Scan)
				}
				for _, row := range page.Tasks {
					detail, err := store.ScrapeDetail(t.Context(), row.ID)
					if err != nil || !detail.CanRetry || len(detail.Steps) != 0 || detail.JobStarted != 0 || detail.Error != "" {
						t.Fatalf("unexpected result after cancellation: %+v err=%v", detail, err)
					}
				}
				for _, model := range []any{&models.JavScrapeMovieRun{}, &models.JavScrapeFileRun{}, &models.JavScrapeMovieTask{}} {
					var remaining int64
					if err := conn.Model(model).Count(&remaining).Error; err != nil || remaining != 0 {
						t.Fatalf("remaining %T: %d err=%v", model, remaining, err)
					}
				}
			} else {
				var n int64
				if err := conn.Table("jav").Joins("JOIN jav_series ON jav_series.id=jav.series_id").Where("jav_series.name=?", "Preferred").Count(&n).Error; err != nil || n != count {
					t.Fatalf("preferred series count=%d err=%v", n, err)
				}
			}
		})
	}
}
