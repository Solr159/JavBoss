package enrichment

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"javboss/internal/jav/scrape/gfriends"
	"javboss/internal/models"
)

func TestIdolAvatarJobSkipsExistingAndRetriesFailuresSeparatelyFromMisses(t *testing.T) {
	database := openEnrichmentTestDB(t)
	idols := []models.JavIdol{{Name: "existing"}, {Name: "download"}, {Name: "missing"}}
	if err := database.Create(&idols).Error; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "1.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	now := time.Now()
	loads, downloads := 0, 0
	job := &idolAvatarJob{
		dir: dir, now: func() time.Time { return now }, retryAt: make(map[int64]time.Time),
		loadIndex: func(context.Context) (gfriends.Index, error) {
			loads++
			return gfriends.Index{"existing": {"existing"}, "download": {"fallback", "download"}}, nil
		},
		download: func(_ context.Context, id int64, urls ...string) (string, error) {
			downloads++
			if id != 2 || !slices.Equal(urls, []string{"download", "fallback"}) {
				t.Errorf("unexpected download id=%d urls=%v", id, urls)
			}
			return "", errors.New("network failure")
		},
	}
	for range 2 {
		if err := job.run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if loads != 1 || downloads != 1 || !job.retryAt[2].Equal(now.Add(time.Hour)) || !job.retryAt[3].Equal(now.Add(24*time.Hour)) {
		t.Fatalf("unexpected retry state loads=%d downloads=%d retry=%v", loads, downloads, job.retryAt)
	}
	if _, err := os.Stat(filepath.Join(dir, "thumbnails", "64-v1", "1.png.png")); err != nil {
		t.Fatalf("existing portrait thumbnail was not prepared: %v", err)
	}
	now = now.Add(time.Hour)
	if err := job.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if downloads != 2 {
		t.Fatalf("failed download not retried: %d", downloads)
	}
	job.loadIndex = func(context.Context) (gfriends.Index, error) {
		return nil, errors.New("index unavailable")
	}
	now = now.Add(time.Hour)
	if err := job.run(t.Context()); err == nil {
		t.Fatal("expected index failure")
	}
	if err := job.run(t.Context()); err != nil {
		t.Fatalf("should defer failed index refresh: %v", err)
	}
}

func TestIdolAvatarJobIndexRetrySchedule(t *testing.T) {
	database := openEnrichmentTestDB(t)
	if err := database.Create(&models.JavIdol{Name: "pending"}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	unavailable := errors.New("index unavailable")
	job := &idolAvatarJob{
		dir: t.TempDir(), now: func() time.Time { return now }, retryAt: make(map[int64]time.Time),
		loadIndex: func(context.Context) (gfriends.Index, error) {
			return nil, unavailable
		},
	}
	for attempt, minutes := range []time.Duration{1, 1, 1, 2, 5, 10, 10} {
		if err := job.run(t.Context()); !errors.Is(err, unavailable) {
			t.Fatalf("attempt %d: expected index failure, got %v", attempt+1, err)
		}
		now = now.Add(minutes*time.Minute - time.Nanosecond)
		if err := job.run(t.Context()); err != nil {
			t.Fatalf("attempt %d: retried too soon: %v", attempt+1, err)
		}
		now = now.Add(time.Nanosecond)
	}
	job.loadIndex = func(context.Context) (gfriends.Index, error) {
		return gfriends.Index{}, nil
	}
	if err := job.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if job.sourceRetryStep != 0 || !job.sourceRetryAt.IsZero() {
		t.Fatal("successful index load did not reset backoff")
	}
}

func TestIdolAvatarJobRetriesThumbnailsWithoutSourceIndex(t *testing.T) {
	database := openEnrichmentTestDB(t)
	if err := database.Create(&models.JavIdol{Name: "existing"}).Error; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "1.png"), testAvatarImage(t, "png"), 0o644); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "thumbnails")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	job := &idolAvatarJob{
		dir: dir, now: func() time.Time { return now }, retryAt: make(map[int64]time.Time),
		sourceRetryAt: now.Add(24 * time.Hour),
		loadIndex: func(context.Context) (gfriends.Index, error) {
			t.Fatal("local thumbnails should not need the source index")
			return nil, nil
		},
	}
	if err := job.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !job.retryAt[1].Equal(now.Add(idolAvatarRetryDelay)) {
		t.Fatalf("thumbnail failure was not scheduled for retry: %v", job.retryAt)
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := job.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(blocked); !os.IsNotExist(err) {
		t.Fatal("thumbnail generation ignored retry backoff")
	}
	now = now.Add(idolAvatarRetryDelay)
	if err := job.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(blocked, "64-v1", "1.png.png")); err != nil {
		t.Fatalf("thumbnail retry failed: %v", err)
	}
	if !job.retryAt[1].Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("successful thumbnail retry should defer checks for a day: %v", job.retryAt)
	}
}

func TestIdolAvatarJobDefersSuccessWithoutDelayingNewIdols(t *testing.T) {
	database := openEnrichmentTestDB(t)
	existing := models.JavIdol{Name: "existing"}
	if err := database.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "1.png")
	if err := os.WriteFile(path, testAvatarImage(t, "png"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	now := start
	var downloads []int64
	job := &idolAvatarJob{
		dir: dir, now: func() time.Time { return now }, retryAt: make(map[int64]time.Time),
		loadIndex: func(context.Context) (gfriends.Index, error) {
			return gfriends.Index{"existing": {"first"}, "new": {"second"}}, nil
		},
		download: func(_ context.Context, id int64, _ ...string) (string, error) {
			downloads = append(downloads, id)
			return "downloaded", nil
		},
	}
	run := func(elapsed time.Duration, want ...int64) {
		t.Helper()
		now = start.Add(elapsed)
		downloads = nil
		if err := job.run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(downloads, want) {
			t.Fatalf("after %v downloaded %v, want %v", elapsed, downloads, want)
		}
	}
	run(0)
	// Removing the file makes any premature recheck visible as a download.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	added := models.JavIdol{Name: "new"}
	if err := database.Create(&added).Error; err != nil {
		t.Fatal(err)
	}
	run(time.Minute, added.ID)
	run(24*time.Hour - time.Minute)
	run(24*time.Hour, existing.ID)
	run(24*time.Hour+time.Minute, added.ID)
}

func TestIdolAvatarJobBoundsConcurrencyAndCancelsQueuedDownloads(t *testing.T) {
	database := openEnrichmentTestDB(t)
	idols := []models.JavIdol{{Name: "one"}, {Name: "two"}, {Name: "three"}, {Name: "four"}}
	if err := database.Create(&idols).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{}, len(idols))
	var calls atomic.Int32
	job := &idolAvatarJob{
		dir: t.TempDir(), now: time.Now, retryAt: make(map[int64]time.Time),
		loadIndex: func(context.Context) (gfriends.Index, error) {
			return gfriends.Index{"one": {"url"}, "two": {"url"}, "three": {"url"}, "four": {"url"}}, nil
		},
		download: func(ctx context.Context, _ int64, _ ...string) (string, error) {
			calls.Add(1)
			started <- struct{}{}
			<-ctx.Done()
			return "", ctx.Err()
		},
	}
	done := make(chan error, 1)
	go func() { done <- job.run(ctx) }()
	for range idolAvatarWorkers {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("workers did not start")
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancellation error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("workers did not stop")
	}
	if calls.Load() != idolAvatarWorkers || len(job.retryAt) != 0 {
		t.Fatalf("queued work ran after cancellation: calls=%d retry=%v", calls.Load(), job.retryAt)
	}
}
