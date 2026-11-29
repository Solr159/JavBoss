package screenshot

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"javboss/internal/common"
	"javboss/internal/common/logging"
	"javboss/internal/models"
	"javboss/internal/util"
)

// screenshotTask represents a request to capture a screenshot for a specific video.
type screenshotTask struct {
	VideoID       int64
	LocationID    int64
	CloudScanMode bool
	Second        int
	ModifiedAt    time.Time
	Size          int64
}

// videoFetcher loads a video record by ID.
type videoFetcher func(ctx context.Context, id int64) (*models.Video, error)

const (
	maxScreenshotWorkers          = 8
	defaultCloudScreenshotWorkers = 1
)

var ErrUnavailable = errors.New("screenshot queue is unavailable")
var ErrQueueFull = errors.New("screenshot queue is full")
var ErrNoThumbnail = errors.New("video has no thumbnail timestamp")
var ErrThumbnailPending = errors.New("thumbnail is pending background generation")
var errScreenshotStale = errors.New("screenshot task metadata is stale")

type screenshotKey struct {
	videoID int64
	second  int
}

type screenshotJob struct {
	task screenshotTask
	done chan struct{}
	err  error
}

// queue coordinates asynchronous screenshot generation using the worker.
type queue struct {
	tasks        chan *screenshotJob
	cloudTasks   chan *screenshotJob
	workers      int
	cloudWorkers int
	dataDir      string
	fetchVideo   videoFetcher
	mu           sync.Mutex
	pending      map[screenshotKey]*screenshotJob
	startOnce    sync.Once
	stopped      bool
	stoppedCh    chan struct{}
}

// newQueue creates a queue when dataDir and fetchVideo are provided.
// Returns nil when either is missing, effectively disabling screenshot generation.
func newQueue(dataDir string, fetchVideo videoFetcher) *queue {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" || fetchVideo == nil {
		return nil
	}
	workers := runtime.GOMAXPROCS(0)
	if workers <= 0 {
		workers = 1
	}
	if workers > maxScreenshotWorkers {
		workers = maxScreenshotWorkers
	}
	return &queue{
		tasks:        make(chan *screenshotJob, 5000),
		cloudTasks:   make(chan *screenshotJob, 5000),
		workers:      workers,
		cloudWorkers: defaultCloudScreenshotWorkers,
		dataDir:      dataDir,
		fetchVideo:   fetchVideo,
		pending:      make(map[screenshotKey]*screenshotJob),
		stoppedCh:    make(chan struct{}),
	}
}

// Start launches the background worker. Safe to call with nil queue.
func (m *queue) Start(ctx context.Context) {
	if m == nil {
		return
	}
	if m.workers <= 0 {
		m.workers = runtime.GOMAXPROCS(0)
		if m.workers <= 0 {
			m.workers = 1
		}
		if m.workers > maxScreenshotWorkers {
			m.workers = maxScreenshotWorkers
		}
	}
	if m.cloudWorkers <= 0 {
		m.cloudWorkers = defaultCloudScreenshotWorkers
	}
	m.startOnce.Do(func() {
		logging.Info("screenshot queues started: normal_workers=%d cloud_workers=%d", m.workers, m.cloudWorkers)
		for i := 0; i < m.workers; i++ {
			go m.startWorker(ctx, m.tasks)
		}
		// Cloud concurrency is independent of the normal worker pool.
		for i := 0; i < m.cloudWorkers; i++ {
			go m.startWorker(ctx, m.cloudTasks)
		}
		go func() {
			<-ctx.Done()
			m.mu.Lock()
			defer m.mu.Unlock()
			m.stopped = true
			close(m.stoppedCh)
			for key, job := range m.pending {
				job.err = ErrUnavailable
				close(job.done)
				delete(m.pending, key)
			}
		}()
	})
}

// schedule deduplicates queued and running tasks across both queues. Cloud scans
// never wait for queue space; missing images can be retried on a later scan.
func (m *queue) schedule(task screenshotTask, block bool) (*screenshotJob, error) {
	return m.scheduleContext(context.Background(), task, block)
}

// The caller's context only controls admission; queued jobs retain the worker
// context so canceling a scan cannot cancel shared thumbnail generation.
func (m *queue) scheduleContext(ctx context.Context, task screenshotTask, block bool) (*screenshotJob, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, ErrUnavailable
	}
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	key := screenshotKey{task.VideoID, task.Second}
	if job := m.pending[key]; job != nil {
		m.mu.Unlock()
		return job, nil
	}
	job := &screenshotJob{task: task, done: make(chan struct{})}
	m.pending[key] = job
	m.mu.Unlock()
	tasks := m.tasks
	if task.CloudScanMode {
		tasks = m.cloudTasks
		block = false
	}
	if block {
		select {
		case tasks <- job:
			return job, nil
		case <-ctx.Done():
			m.finish(job, ctx.Err())
			return nil, ctx.Err()
		case <-m.stoppedCh:
			return nil, ErrUnavailable
		}
	}
	select {
	case tasks <- job:
		return job, nil
	default:
		m.finish(job, ErrQueueFull)
		return nil, ErrQueueFull
	}
}

func (m *queue) finish(job *screenshotJob, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := screenshotKey{job.task.VideoID, job.task.Second}
	if m.pending[key] != job {
		return // Shutdown already released the waiters.
	}
	job.err = err
	delete(m.pending, key)
	close(job.done)
}

// GetThumbnail returns an existing default thumbnail or generates it through the
// shared worker queue. Cancelling ctx stops only this caller's wait.
func (m *queue) GetThumbnail(ctx context.Context, video *models.Video) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if m == nil {
		return "", ErrUnavailable
	}
	if video == nil || video.ID <= 0 {
		return "", ErrNoThumbnail
	}
	second, ok := pickScreenshotSecond(video.DurationSec)
	if !ok {
		return "", ErrNoThumbnail
	}
	path := screenshotPath(m.dataDir, video.ID, second)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat screenshot: %w", err)
	}
	if usesCloudScanMode(video) {
		return "", ErrThumbnailPending
	}
	task, ok := screenshotTaskForVideo(video)
	if !ok {
		return "", errors.New("video has no valid screenshot task")
	}
	job, err := m.schedule(task, false)
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-job.done:
		if job.err != nil {
			return "", job.err
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("stat generated screenshot: %w", err)
		}
		return path, nil
	}
}

// EnqueueThumbnail schedules default thumbnail generation for a video.
func (m *queue) EnqueueThumbnail(video *models.Video) {
	m.EnqueueThumbnailContext(context.Background(), video)
}

func (m *queue) EnqueueThumbnailContext(ctx context.Context, video *models.Video) {
	if m == nil {
		return
	}
	task, ok := screenshotTaskForVideo(video)
	if !ok {
		return
	}
	if task.CloudScanMode {
		// Repeated scans should not fill the cloud queue with already cached images.
		if _, err := os.Stat(screenshotPath(m.dataDir, task.VideoID, task.Second)); err == nil {
			return
		} else if !errors.Is(err, os.ErrNotExist) {
			logging.Error("stat screenshot (video_id=%d): %v", task.VideoID, err)
			return
		}
	}
	if _, err := m.scheduleContext(ctx, task, true); err != nil {
		if ctx.Err() != nil {
			return
		}
		if task.CloudScanMode && errors.Is(err, ErrQueueFull) {
			return // Deferred to a later scan; avoid flooding logs for large libraries.
		}
		logging.Error("enqueue screenshot (video_id=%d): %v", task.VideoID, err)
	}
}

// EnqueueCloudThumbnail pins the scanned location and selects the dedicated cloud
// queue. It also handles unchanged files whose thumbnails need to be retried.
func (m *queue) EnqueueCloudThumbnail(video *models.Video, loc *models.VideoLocation) {
	if m == nil || video == nil || loc == nil {
		return
	}
	selected := *video
	location := *loc
	location.DirectoryRef.CloudScanMode = true
	selected.Locations = []models.VideoLocation{location}
	m.EnqueueThumbnail(&selected)
}

func usesCloudScanMode(video *models.Video) bool {
	if video == nil {
		return false
	}
	if len(video.Locations) > 0 {
		return video.Locations[0].DirectoryRef.CloudScanMode
	}
	return video.DirectoryRef.CloudScanMode
}

// screenshotPath builds the on-disk screenshot path for a video ID and second.
func screenshotPath(dataDir string, videoID int64, second int) string {
	if dataDir == "" || videoID <= 0 || second <= 0 {
		return ""
	}
	fileName := fmt.Sprintf("%d.jpg", second)
	return filepath.Join(dataDir, "video", strconv.FormatInt(videoID, 10), "screenshot", fileName)
}

var screenshotSeconds = []int{128, 63, 32, 16, 8, 4, 2, 1}

// pickScreenshotSecond picks the closest configured second that does not exceed durationSec.
func pickScreenshotSecond(durationSec int64) (int, bool) {
	if durationSec <= 0 {
		return 0, false
	}
	for _, candidate := range screenshotSeconds {
		if durationSec >= int64(candidate) {
			return candidate, true
		}
	}
	return 0, false
}

// screenshotTaskForVideo builds a screenshot task for the given video using standard selection logic.
func screenshotTaskForVideo(video *models.Video) (screenshotTask, bool) {
	if video == nil {
		return screenshotTask{}, false
	}
	modifiedAt, size, ok := videoTaskMeta(video)
	if video.ID <= 0 || !ok || modifiedAt.IsZero() {
		return screenshotTask{}, false
	}
	second, ok := pickScreenshotSecond(video.DurationSec)
	if !ok {
		return screenshotTask{}, false
	}
	task := screenshotTask{
		VideoID:       video.ID,
		CloudScanMode: usesCloudScanMode(video),
		Second:        second,
		ModifiedAt:    modifiedAt,
		Size:          size,
	}
	if len(video.Locations) > 0 {
		task.LocationID = video.Locations[0].ID
	}
	return task, true
}

func videoTaskMeta(video *models.Video) (time.Time, int64, bool) {
	if video == nil {
		return time.Time{}, 0, false
	}
	if len(video.Locations) > 0 {
		loc := video.Locations[0]
		return loc.ModifiedAt, video.Size, !loc.ModifiedAt.IsZero()
	}
	return video.ModifiedAt, video.Size, !video.ModifiedAt.IsZero()
}

// startWorker launches a background loop that consumes screenshot generation
// tasks. The worker stops when the context is done or the channel is closed.
func (m *queue) startWorker(ctx context.Context, tasks <-chan *screenshotJob) {
	if m == nil || m.dataDir == "" || m.fetchVideo == nil {
		logging.Info("screenshot worker disabled: data directory or fetcher missing")
		return
	}

	for {
		select {
		case <-ctx.Done():
			logging.Info("screenshot worker exiting: context cancelled")
			return
		case job, ok := <-tasks:
			if !ok {
				logging.Info("screenshot worker exiting: task channel closed")
				return
			}
			err := processTask(ctx, m.dataDir, m.fetchVideo, job.task)
			m.finish(job, err)
			if err != nil {
				logging.Error("screenshot task failed (video_id=%d, second=%d): %v", job.task.VideoID, job.task.Second, err)
			}
		}
	}
}

func processTask(parent context.Context, dataDir string, fetchVideo videoFetcher, task screenshotTask) error {
	if err := parent.Err(); err != nil {
		return err
	}
	video, err := fetchVideo(parent, task.VideoID)
	if err != nil {
		return err
	}
	if video == nil {
		return os.ErrNotExist
	}
	if task.LocationID != 0 {
		// Keep the scanned source pinned while reloading its current directory and
		// file metadata. Never silently switch to another copy of the same video.
		selected := *video
		selected.Locations = nil
		for _, loc := range video.Locations {
			if loc.ID == task.LocationID {
				selected.Locations = []models.VideoLocation{loc}
				break
			}
		}
		if len(selected.Locations) == 0 {
			return errScreenshotStale
		}
		video = &selected
	}
	// Recheck queued jobs too: the directory setting may have changed since admission.
	if usesCloudScanMode(video) && !task.CloudScanMode {
		return ErrThumbnailPending
	}
	return processVideoTask(parent, dataDir, video, task)
}

func processVideoTask(parent context.Context, dataDir string, video *models.Video, task screenshotTask) error {
	if err := parent.Err(); err != nil {
		return err
	}
	if task.VideoID <= 0 || task.Second <= 0 || task.ModifiedAt.IsZero() {
		return errors.New("invalid screenshot task: missing video id, second, or modified_at")
	}
	screenshotPath := screenshotPath(dataDir, task.VideoID, task.Second)
	if screenshotPath == "" {
		return errors.New("invalid screenshot task: missing screenshot path")
	}
	if _, err := os.Stat(screenshotPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat screenshot: %w", err)
	}

	modifiedAt, size, ok := videoTaskMeta(video)
	if !ok || !sameVideoMeta(modifiedAt, size, task) {
		return errScreenshotStale
	}

	videoPath, err := resolveVideoPath(video)
	if err != nil {
		return err
	}

	info, err := os.Stat(videoPath)
	if err != nil {
		return err
	}
	if !sameVideoMeta(info.ModTime(), info.Size(), task) {
		return errScreenshotStale
	}

	// Bound screenshot execution time and propagate application shutdown.
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()

	return CaptureFile(ctx, videoPath, float64(task.Second), screenshotPath)
}

// CaptureFile captures a frame without requiring the thumbnail queue to be started.
func CaptureFile(ctx context.Context, videoPath string, second float64, outputPath string) error {
	return captureFile(ctx, videoPath, second, outputPath, false)
}

// CapturePreviewFile precisely captures the requested time, fitted inside 320x180.
func CapturePreviewFile(ctx context.Context, videoPath string, second float64, outputPath string) error {
	return captureFile(ctx, videoPath, second, outputPath, true)
}

func captureFile(ctx context.Context, videoPath string, second float64, outputPath string, preview bool) error {
	if videoPath == "" {
		return errors.New("video path is required")
	}
	if second < 0 || math.IsNaN(second) || math.IsInf(second, 0) {
		return errors.New("valid second is required")
	}
	if outputPath == "" {
		return errors.New("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("ensure screenshot dir: %w", err)
	}
	tempDir, err := os.MkdirTemp(filepath.Dir(outputPath), ".screenshot-*")
	if err != nil {
		return fmt.Errorf("create screenshot temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempDir) }()
	shotPath := filepath.Join(tempDir, "00000001.jpg")
	requireFFmpeg := runtime.GOOS == "darwin" || common.ContainerMode()
	var usedFFmpeg bool
	if requireFFmpeg || preview {
		ffmpegPath, pathErr := util.ResolveFFmpegPath()
		if pathErr != nil && requireFFmpeg {
			return fmt.Errorf("resolve ffmpeg path: %w", pathErr)
		}
		// Prefer FFmpeg for previews; desktop installations with only bundled MPV
		// use the same fallback as manual screenshots.
		if pathErr == nil {
			usedFFmpeg = true
			args := buildFFmpegScreenshotArgs(second, shotPath, videoPath, preview)
			err = runFFmpegScreenshotArgs(ctx, ffmpegPath, args, shotPath)
			if err != nil {
				return err
			}
		}
	}
	if !usedFFmpeg {
		mpvPath, pathErr := util.ResolveMPVPath()
		if pathErr != nil {
			return fmt.Errorf("resolve mpv path: %w", pathErr)
		}
		args := buildMPVScreenshotArgs(second, tempDir, videoPath, preview)
		// Avoid Windows' startup busy cursor for background screenshot processes.
		out, err := util.BackgroundCombinedOutput(ctx, mpvPath, args...)
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return errors.New("mpv not found")
			}
			return fmt.Errorf("mpv screenshot failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
		info, err := os.Stat(shotPath)
		if err != nil || info.Size() == 0 {
			return errors.New("mpv produced no screenshot image")
		}
	}
	return moveScreenshot(shotPath, outputPath)
}

func runFFmpegScreenshotArgs(ctx context.Context, ffmpegPath string, args []string, outputPath string) error {
	cmd := util.BackgroundCommandContext(ctx, ffmpegPath, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(outputPath)
		return fmt.Errorf("ffmpeg screenshot failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	info, err := os.Stat(outputPath)
	if err != nil || info.Size() == 0 {
		return errors.New("ffmpeg produced no screenshot image")
	}
	return nil
}

func moveScreenshot(shotPath string, outputPath string) error {
	if err := os.Rename(shotPath, outputPath); err != nil {
		return fmt.Errorf("rename screenshot: %w", err)
	}
	return nil
}

func buildFFmpegScreenshotArgs(second float64, outputPath string, videoPath string, preview bool) []string {
	args := []string{
		"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-ss", formatScreenshotSecond(second), "-i", videoPath,
		"-map", "0:v:0", "-frames:v", "1", "-q:v", "2",
	}
	if preview {
		args = append([]string{"-threads", previewDecodeThreads(), "-filter_threads", "1"}, args...)
		args = append(args, "-vf", "scale=320:180:force_original_aspect_ratio=decrease", "-threads", "1", "-vsync", "0")
	} else {
		// Bake the display aspect ratio into the JPEG's pixel dimensions for browsers.
		args = append(args, "-vf", "scale=round(iw*sar):ih,setsar=1")
	}
	return append(args, outputPath)
}

func buildMPVScreenshotArgs(second float64, tempDir string, videoPath string, preview bool) []string {
	args := []string{
		"--no-config", "--really-quiet", "--msg-level=all=error", "--ao=null",
		"--hr-seek=yes", "--start=" + formatScreenshotSecond(second),
		"--frames=1", "--vo=image", "--vo-image-format=jpg", "--vo-image-outdir=" + tempDir,
	}
	if preview {
		args = append(args, "--vd-lavc-threads="+previewDecodeThreads(), "--vf=lavfi=[scale=320:180:force_original_aspect_ratio=decrease]")
	}
	return append(args, videoPath)
}

func previewDecodeThreads() string {
	// Share the CPU budget between the two possible preview jobs.
	return strconv.Itoa(max(1, min(4, runtime.GOMAXPROCS(0)/2)))
}

func formatScreenshotSecond(second float64) string {
	if second == float64(int64(second)) {
		return strconv.FormatInt(int64(second), 10)
	}
	return strconv.FormatFloat(second, 'f', 3, 64)
}

func resolveVideoPath(video *models.Video) (string, error) {
	if video == nil {
		return "", errors.New("video is nil")
	}
	if len(video.Locations) > 0 {
		loc := video.Locations[0]
		dirPath := strings.TrimSpace(loc.DirectoryRef.Path)
		relPath := strings.TrimSpace(loc.RelativePath)
		if dirPath != "" && relPath != "" {
			return filepath.Join(dirPath, filepath.FromSlash(relPath)), nil
		}
	}
	return "", errors.New("video location missing")
}

func sameVideoMeta(modifiedAt time.Time, size int64, task screenshotTask) bool {
	if task.ModifiedAt.IsZero() {
		return false
	}
	if size != task.Size {
		return false
	}
	return modifiedAt.Equal(task.ModifiedAt)
}
