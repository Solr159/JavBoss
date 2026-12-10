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
	deps := newTestDependencies()
	database := openEnrichmentTestDB(deps, t)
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

func TestIdolAvatarJobBoundsConcurrencyAndCancelsQueuedDownloads(t *testing.T) {
	deps := newTestDependencies()
	database := openEnrichmentTestDB(deps, t)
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
