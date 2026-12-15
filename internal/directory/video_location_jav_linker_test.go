package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

// The initial response includes a series, but the scan must still use AVBASE.
type delayedSeriesCache struct {
	blocked chan struct{}
	release chan struct{}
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
			const count = javMovieWorkerCount + 4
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
			cache := &delayedSeriesCache{make(chan struct{}, count), make(chan struct{})}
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
			defer batch.Finish(nil)
			links := &javLinkBatch{ctx: ctx, batch: batch, tasks: make(chan *models.JavScrapeTask, count), seen: make(map[int64]struct{})}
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
			deadline := time.After(5 * time.Second)
			for range javMovieWorkerCount {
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
			page, err := store.ScrapePage(ctx, dir.ID, "", "", 0)
			if err != nil || page.Total != count || page.Counts["pending"] != count-javMovieWorkerCount || page.Counts["running"] != javMovieWorkerCount {
				t.Fatalf("in progress counts=%v total=%d err=%v", page.Counts, page.Total, err)
			}
			want := "success"
			if stop {
				cancel()
				want = "canceled"
			}
			release()
			<-done
			page, err = store.ScrapePage(t.Context(), dir.ID, "", "", 0)
			if err != nil || page.Counts[want] != count {
				t.Fatalf("finished counts=%v err=%v", page.Counts, err)
			}
			if stop {
				for _, row := range page.Tasks {
					if row.Error != "" {
						t.Fatalf("canceled file error: %q", row.Error)
					}
					if row.JobStarted == 0 {
						continue // Canceled before a movie worker picked it up.
					}
					job, err := store.MovieJob(t.Context(), row.JavID)
					if err != nil || job.Error != "" {
						t.Fatalf("movie job error %q, read error %v", job.Error, err)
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
