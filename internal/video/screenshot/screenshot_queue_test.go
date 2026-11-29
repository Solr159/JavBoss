package screenshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"javboss/internal/models"
)

func screenshotTestVideo() *models.Video {
	return &models.Video{ID: 1, DurationSec: 300, ModifiedAt: time.Unix(1710000000, 0), Size: 100}
}

func TestScreenshotQueueAdmissionCancellation(t *testing.T) {
	m := newQueue(t.TempDir(), func(context.Context, int64) (*models.Video, error) { return nil, nil })
	m.tasks = make(chan *screenshotJob, 1)
	task, _ := screenshotTaskForVideo(screenshotTestVideo())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	queued, err := m.scheduleContext(ctx, task, true)
	if err != nil {
		t.Fatal(err)
	}
	other := task
	other.VideoID++
	result := make(chan error, 1)
	go func() { _, err := m.scheduleContext(ctx, other, true); result <- err }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		waiting := m.pending[screenshotKey{other.VideoID, other.Second}]
		m.mu.Unlock()
		if waiting != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("second job did not wait for queue space")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := receiveScreenshot(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("blocked admission returned %v", err)
	}
	select {
	case <-queued.done:
		t.Fatal("canceling admission canceled an already queued screenshot")
	default:
	}
	if got := <-m.tasks; got != queued {
		t.Fatal("queued screenshot changed")
	}
	if duplicate, err := m.schedule(task, false); err != nil || duplicate != queued {
		t.Fatal("queued screenshot lost deduplication")
	}
	if retry, err := m.schedule(other, false); err != nil || retry == nil || len(m.tasks) != 1 {
		t.Fatalf("canceled admission prevented retry: %v", err)
	}
}

func receiveScreenshot[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for screenshot task")
		var zero T
		return zero
	}
}

func TestScreenshotWaitCancellationDoesNotCancelSharedJob(t *testing.T) {
	m := newQueue(t.TempDir(), func(context.Context, int64) (*models.Video, error) { return nil, nil })
	video := screenshotTestVideo()
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { _, err := m.GetThumbnail(ctx, video); result <- err }()
	job := receiveScreenshot(t, m.tasks)
	cancel()
	if err := receiveScreenshot(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait = %v", err)
	}
	// Scan and HTTP requests both reuse the still-running job.
	m.EnqueueThumbnail(video)
	task, _ := screenshotTaskForVideo(video)
	var callers sync.WaitGroup
	for range 20 {
		callers.Add(1)
		go func() {
			defer callers.Done()
			got, err := m.schedule(task, false)
			if got != job || err != nil {
				t.Errorf("duplicate request did not share task: %v", err)
			}
		}()
	}
	callers.Wait()
	if len(m.tasks) != 0 {
		t.Fatal("duplicate tasks were queued")
	}
	path := screenshotPath(m.dataDir, video.ID, task.Second)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	go func() { _, err := m.GetThumbnail(t.Context(), video); result <- err }()
	if err := os.WriteFile(path, []byte("generated image"), 0600); err != nil {
		t.Fatal(err)
	}
	m.finish(job, nil)
	if err := receiveScreenshot(t, result); err != nil {
		t.Fatalf("remaining caller failed: %v", err)
	}
	if got, err := m.GetThumbnail(t.Context(), video); err != nil || got != path || len(m.tasks) != 0 {
		t.Fatalf("existing screenshot = %q, err=%v", got, err)
	}
}

func TestScreenshotQueueFullAndFailureAllowRetry(t *testing.T) {
	m := newQueue(t.TempDir(), func(context.Context, int64) (*models.Video, error) { return nil, nil })
	m.tasks = make(chan *screenshotJob, 1)
	task, _ := screenshotTaskForVideo(screenshotTestVideo())
	first, err := m.schedule(task, false)
	if err != nil {
		t.Fatal(err)
	}
	other := task
	other.VideoID++
	if _, err := m.schedule(other, false); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("full queue error = %v", err)
	}
	if duplicate, err := m.schedule(task, false); err != nil || duplicate != first {
		t.Fatal("full queue rejected a shared request")
	}
	<-m.tasks
	failure := errors.New("capture failed")
	m.finish(first, failure)
	<-first.done
	if !errors.Is(first.err, failure) {
		t.Fatalf("task error = %v", first.err)
	}
	if retry, err := m.schedule(task, false); err != nil || retry == first {
		t.Fatalf("failed task prevented retry: %v", err)
	}
}

func TestScreenshotWorkersBoundConcurrencyAndReleaseFailures(t *testing.T) {
	started := make(chan int64, 3)
	release := make(chan struct{})
	failure := errors.New("fetch failed")
	m := newQueue(t.TempDir(), func(ctx context.Context, id int64) (*models.Video, error) {
		started <- id
		select {
		case <-release:
			return nil, failure
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	m.workers = 2
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.Start(ctx)
	m.Start(ctx) // Repeated starts must not add workers.
	var jobs []*screenshotJob
	for id := int64(1); id <= 3; id++ {
		task, _ := screenshotTaskForVideo(screenshotTestVideo())
		task.VideoID = id
		job, err := m.schedule(task, false)
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, job)
	}
	receiveScreenshot(t, started)
	receiveScreenshot(t, started)
	if len(m.tasks) != 1 {
		t.Fatal("more jobs started than the worker limit")
	}
	close(release)
	receiveScreenshot(t, started)
	for _, job := range jobs {
		receiveScreenshot(t, job.done)
		if !errors.Is(job.err, failure) {
			t.Fatalf("worker failure not delivered: %v", job.err)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.pending) != 0 {
		t.Fatal("failed tasks were not released")
	}
}

func TestScreenshotShutdownReleasesQueuedWaiters(t *testing.T) {
	m := newQueue(t.TempDir(), func(ctx context.Context, _ int64) (*models.Video, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	m.workers = 1
	ctx, cancel := context.WithCancel(t.Context())
	m.Start(ctx)
	task, _ := screenshotTaskForVideo(screenshotTestVideo())
	first, _ := m.schedule(task, false)
	task.VideoID++
	second, _ := m.schedule(task, false)
	task.VideoID++
	task.CloudScanMode = true
	cloudFirst, _ := m.schedule(task, false)
	task.VideoID++
	cloudSecond, _ := m.schedule(task, false)
	cancel()
	for _, job := range []*screenshotJob{first, second, cloudFirst, cloudSecond} {
		receiveScreenshot(t, job.done)
		if job.err == nil {
			t.Fatal("shutdown reported success without a screenshot")
		}
	}
}

func TestCloudThumbnailsUseBoundedNonblockingQueue(t *testing.T) {
	video := screenshotTestVideo()
	video.Locations = []models.VideoLocation{{ID: 17, ModifiedAt: video.ModifiedAt, RelativePath: "offline.mp4", DirectoryRef: models.Directory{Path: t.TempDir(), CloudScanMode: true}}}
	m := newQueue(t.TempDir(), func(context.Context, int64) (*models.Video, error) { return video, nil })
	m.cloudTasks = make(chan *screenshotJob, 1)
	if _, err := m.GetThumbnail(t.Context(), video); !errors.Is(err, ErrThumbnailPending) {
		t.Fatalf("cloud request = %v", err)
	}
	if len(m.cloudTasks) != 0 {
		t.Fatal("page request started cloud work")
	}
	m.EnqueueThumbnail(video)
	m.EnqueueThumbnail(video)
	if len(m.cloudTasks) != 1 || len(m.tasks) != 0 {
		t.Fatal("cloud tasks were duplicated or used normal workers")
	}
	task, _ := screenshotTaskForVideo(video)
	other := task
	other.VideoID++
	result := make(chan error, 1)
	go func() { _, err := m.schedule(other, true); result <- err }()
	if err := receiveScreenshot(t, result); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("full cloud queue = %v", err)
	}
	job := <-m.cloudTasks
	if job.task.LocationID != 17 {
		t.Fatal("scan location was lost")
	}
	if err := processTask(t.Context(), m.dataDir, m.fetchVideo, job.task); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cloud worker did not attempt source: %v", err)
	}
	m.finish(job, errors.New("capture failed"))
	retry, err := m.schedule(task, true)
	if err != nil || retry == job {
		t.Fatalf("retry = %v", err)
	}
	<-m.cloudTasks
	m.finish(retry, nil)
	task.CloudScanMode = false
	if err := processTask(t.Context(), m.dataDir, m.fetchVideo, task); !errors.Is(err, ErrThumbnailPending) {
		t.Fatalf("normal worker ignored updated cloud mode: %v", err)
	}
	path := screenshotPath(m.dataDir, video.ID, task.Second)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("cached image"), 0600); err != nil {
		t.Fatal(err)
	}
	m.EnqueueThumbnail(video)
	if len(m.cloudTasks) != 0 {
		t.Fatal("cached image entered cloud queue")
	}
	if got, err := m.GetThumbnail(t.Context(), video); err != nil || got != path {
		t.Fatalf("cached thumbnail = %q, %v", got, err)
	}
}

func TestCloudWorkerCountIsIndependentOfNormalWorkers(t *testing.T) {
	for _, tc := range []struct {
		name          string
		workers, want int
	}{
		{"default", 0, 1},
		{"two cloud workers", 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan int64, 4)
			release := make(chan struct{})
			failure := errors.New("capture unavailable")
			m := newQueue(t.TempDir(), func(ctx context.Context, id int64) (*models.Video, error) {
				started <- id
				if id != 100 {
					select {
					case <-release:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				return nil, failure
			})
			m.workers = 1
			m.cloudWorkers = tc.workers
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			m.Start(ctx)
			m.Start(ctx)
			var jobs []*screenshotJob
			for _, id := range []int64{1, 2, 3, 100} {
				task, _ := screenshotTaskForVideo(screenshotTestVideo())
				task.VideoID = id
				task.CloudScanMode = id != 100
				job, err := m.schedule(task, false)
				if err != nil {
					t.Fatal(err)
				}
				jobs = append(jobs, job)
			}
			running := make(map[int64]bool)
			for i := 0; i < tc.want+1; i++ {
				running[receiveScreenshot(t, started)] = true
			}
			if !running[100] || len(running) != tc.want+1 {
				t.Fatalf("started = %v", running)
			}
			if len(m.cloudTasks) != 3-tc.want {
				t.Fatal("cloud worker count exceeded its limit")
			}
			receiveScreenshot(t, jobs[3].done)
			close(release)
			for _, job := range jobs {
				receiveScreenshot(t, job.done)
				if !errors.Is(job.err, failure) {
					t.Fatalf("job error = %v", job.err)
				}
			}
		})
	}
}
