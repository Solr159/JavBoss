package mpv

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"

	"javboss/internal/common/logging"
)

type screenshotSidebar struct {
	cancel   context.CancelFunc
	done     <-chan struct{}
	requests chan screenshotRange
	deletes  chan screenshotDelete
}

type screenshotDelete struct {
	revision string
	index    int
}

type screenshotRange struct {
	revision             string
	first, last, columns int
}

func (e *playlistEvents) stopScreenshots() {
	if e.screenshots != nil {
		e.screenshots.cancel()
		e.screenshots = nil
	}
}

// Only the playlist event reader produces requests. Keep the latest viewport
// when scrolling faster than the decoder can produce thumbnails.
func (s *screenshotSidebar) request(args []string) {
	first, _ := strconv.Atoi(args[2])
	last, _ := strconv.Atoi(args[3])
	columns, _ := strconv.Atoi(args[4])
	// One of mpv's 64 overlay IDs is reserved for Thumbfast.
	const maxSlots = 63
	if first < 1 || last < first || last-first >= maxSlots || columns < 1 || columns > maxSlots {
		return
	}
	select {
	case <-s.requests:
	default:
	}
	s.requests <- screenshotRange{args[1], first, last, columns}
}

type sidebarShot struct {
	Time     float64 `json:"time"`
	Label    string  `json:"label"`
	path     string
	modified time.Time
	size     int64
}

var screenshotPattern = regexp.MustCompile(`^mpv_([0-9]{2,6})-([0-5][0-9])-([0-5][0-9](?:\.[0-9]+)?)\.(?i:jpe?g|png|webp)$`)

func sidebarShots(dir string) ([]sidebarShot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	shots := make([]sidebarShot, 0, len(entries))
	for _, entry := range entries {
		match := screenshotPattern.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		hours, _ := strconv.Atoi(match[1])
		minutes, _ := strconv.Atoi(match[2])
		seconds, _ := strconv.ParseFloat(match[3], 64)
		shots = append(shots, sidebarShot{
			Time:  float64(hours*3600+minutes*60) + seconds,
			Label: match[1] + ":" + match[2] + ":" + match[3][:2],
			path:  filepath.Join(dir, entry.Name()), modified: info.ModTime(), size: info.Size(),
		})
	}
	slices.SortStableFunc(shots, func(a, b sidebarShot) int {
		return cmp.Compare(a.Time, b.Time)
	})
	return shots, nil
}

const thumbWidth, thumbHeight = 480, 270

var timestampFont = sync.OnceValues(func() (*opentype.Font, error) {
	return opentype.Parse(gobold.TTF)
})

// mpv draws bitmap overlays above ASS text, so put the timestamp in the preview.
func drawTimestamp(dst *image.RGBA, label string) error {
	parsed, err := timestampFont()
	if err != nil {
		return err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 44, DPI: 72})
	if err != nil {
		return err
	}
	defer face.Close()
	text := font.Drawer{Dst: dst, Src: image.White, Face: face}
	text.Dot = fixed.P(thumbWidth-20-text.MeasureString(label).Ceil(), thumbHeight-20)
	badge := image.Rect(text.Dot.X.Floor()-10, thumbHeight-60, thumbWidth-10, thumbHeight-10)
	draw.Draw(dst, badge, image.NewUniform(color.RGBA{A: 170}), image.Point{}, draw.Over)
	text.DrawString(label)
	return nil
}

// Write a fresh immutable file. mpv can still have the previous file mapped.
func makeSidebarThumb(dir string, shot sidebarShot) (string, error) {
	f, err := os.Open(shot.path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return "", err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 40000000/cfg.Height {
		return "", fmt.Errorf("invalid screenshot size %dx%d", cfg.Width, cfg.Height)
	}
	if _, err = f.Seek(0, 0); err != nil {
		return "", err
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	dst := image.NewRGBA(image.Rect(0, 0, thumbWidth, thumbHeight))
	scale := min(float64(thumbWidth)/float64(cfg.Width), float64(thumbHeight)/float64(cfg.Height))
	w, h := max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))
	rect := image.Rect(0, 0, w, h).Add(image.Pt((thumbWidth-w)/2, (thumbHeight-h)/2))
	draw.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Src, nil)
	if err := drawTimestamp(dst, shot.Label); err != nil {
		return "", err
	}
	pixels := dst.Pix
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+2], pixels[i+3] = pixels[i+2], pixels[i], 255
	}
	out, err := os.CreateTemp(dir, "*.bgra")
	if err != nil {
		return "", err
	}
	_, err = out.Write(pixels)
	closeErr := out.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

func (shot sidebarShot) remove() error {
	info, err := os.Lstat(shot.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != shot.size || !info.ModTime().Equal(shot.modified) {
		return fmt.Errorf("screenshot changed: %s", shot.path)
	}
	return os.Remove(shot.path)
}

var sidebarRevision atomic.Uint64

func startScreenshotSidebar(endpoint string, id int64, dir string) *screenshotSidebar {
	ctx, cancel := context.WithCancel(context.Background())
	s := &screenshotSidebar{
		cancel: cancel, done: ctx.Done(),
		requests: make(chan screenshotRange, 1),
		deletes:  make(chan screenshotDelete, 1),
	}
	playlistWatchers.Add(1)
	go func() {
		defer playlistWatchers.Done()
		defer cancel()
		root, err := sessionDir()
		if err != nil {
			return
		}
		cache, err := os.MkdirTemp(root, "shots-")
		if err != nil {
			logging.Error("create screenshot cache: %v", err)
			return
		}
		defer os.RemoveAll(cache)
		send := func(name, revision string, data any) {
			payload, err := json.Marshal(data)
			if err == nil && ctx.Err() == nil {
				err = runIPCCommand(endpoint, []any{"script-message-to", "playlist_sidebar", name, strconv.FormatInt(id, 10), revision, string(payload)})
			}
			if err != nil && ctx.Err() == nil {
				logging.Error("update mpv screenshots: %v", err)
			}
		}
		s.watch(ctx, dir, cache, send)
	}()
	return s
}

func (s *screenshotSidebar) watch(ctx context.Context, dir, cache string, send func(string, string, any)) {
	var events <-chan fsnotify.Event
	var failures <-chan error
	watcher, err := fsnotify.NewWatcher()
	if err == nil {
		defer watcher.Close()
		err = watcher.Add(dir)
		if err == nil {
			events, failures = watcher.Events, watcher.Errors
		}
	}
	if err != nil {
		logging.Error("watch screenshots, falling back to polling: %v", err)
	}
	const refreshDelay = 100 * time.Millisecond
	refresh := time.NewTimer(0)
	defer refresh.Stop()
	var shots []sidebarShot
	var revision string
	thumbs := map[sidebarShot]string{}
	// Only one render owns the cache. While busy, leave the latest viewport queued.
	requests := s.requests
	var rendered chan struct{}
	var cancelRender context.CancelFunc
	for {
		select {
		case <-ctx.Done():
			if rendered != nil {
				<-rendered
			}
			return
		case event, ok := <-events:
			if !ok || event.Name == dir && event.Has(fsnotify.Remove|fsnotify.Rename) {
				events = nil
				refresh.Reset(time.Second)
				continue
			}
			if screenshotPattern.MatchString(filepath.Base(event.Name)) {
				refresh.Reset(refreshDelay)
			}
		case _, ok := <-failures:
			if !ok {
				failures = nil
			}
			refresh.Reset(refreshDelay)
		case <-refresh.C:
			if events == nil {
				refresh.Reset(time.Second)
			}
			next, err := sidebarShots(dir)
			if err != nil {
				refresh.Reset(time.Second)
				next = []sidebarShot{}
			}
			if revision != "" && slices.Equal(shots, next) {
				continue
			}
			if rendered != nil {
				cancelRender()
			}
			shots = next
			revision = strconv.FormatUint(sidebarRevision.Add(1), 10)
			send("javboss-shots", revision, shots)
		case deletion := <-s.deletes:
			// Resolve only against the exact list displayed by this player entry.
			if ctx.Err() != nil || deletion.revision != revision || deletion.index < 1 || deletion.index > len(shots) {
				continue
			}
			err := shots[deletion.index-1].remove()
			if err != nil {
				logging.Error("delete screenshot: %v", err)
			}
			send("javboss-shot-deleted", revision, err == nil)
			refresh.Reset(refreshDelay)
		case <-rendered:
			cancelRender()
			rendered = nil
			requests = s.requests
		case r := <-requests:
			if r.revision != revision || r.last > len(shots) {
				continue
			}
			renderCtx, cancel := context.WithCancel(ctx)
			cancelRender = cancel
			requests = nil
			rendered = make(chan struct{})
			go func(snapshot []sidebarShot) {
				defer close(rendered)
				s.renderRange(renderCtx, cache, snapshot, thumbs, r, send)
			}(shots)
		}
	}
}

func (s *screenshotSidebar) renderRange(ctx context.Context, cache string, shots []sidebarShot, thumbs map[sidebarShot]string, r screenshotRange, send func(string, string, any)) {
	start, end := max(0, r.first-1-r.columns), min(len(shots), r.last+r.columns)
	window := shots[start:end]
	for shot, path := range thumbs {
		if !slices.Contains(window, shot) {
			os.Remove(path)
			delete(thumbs, shot)
		}
	}
	stale := func() bool { return ctx.Err() != nil || len(s.requests) > 0 }
	version := fmt.Sprintf("%s:%d:%d:%d", r.revision, r.first, r.last, r.columns)
	ready := map[int]string{}
	for i := r.first; i <= r.last; i++ {
		if path := thumbs[shots[i-1]]; path != "" {
			ready[i] = path
		}
	}
	// Lua replaces the displayed paths on each update. Include all cache hits
	// from the start so scrolling never blanks an already decoded row.
	if len(ready) > 0 && !stale() {
		send("javboss-thumbs", version, ready)
	}
	for first := r.first; first <= r.last; first += r.columns {
		if stale() {
			return
		}
		last := min(first+r.columns-1, r.last)
		before := len(ready)
		// Bound the number of full-resolution images in memory during playback.
		const parallel = 3
		for start := first; start <= last && !stale(); start += parallel {
			var paths [parallel]string
			var workers sync.WaitGroup
			for i := start; i <= min(start+parallel-1, last); i++ {
				if ready[i] != "" {
					continue
				}
				workers.Go(func() {
					paths[i-start] = visibleThumbnail(ctx, cache, shots[i-1], stale)
				})
			}
			workers.Wait()
			for offset, path := range paths {
				if path != "" {
					i := start + offset
					thumbs[shots[i-1]] = path
					ready[i] = path
				}
			}
		}
		if !stale() && (len(ready) > before || last == r.last && len(ready) == 0) {
			send("javboss-thumbs", version, ready)
		}
	}
	// Prefetch the adjacent rows after publishing the visible cells.
	for _, row := range [][]sidebarShot{shots[start : r.first-1], shots[r.last:end]} {
		for _, shot := range row {
			if stale() {
				return
			}
			if thumbs[shot] == "" {
				if path, err := makeSidebarThumb(cache, shot); err == nil {
					thumbs[shot] = path
				}
			}
		}
	}
}

// mpv may still be writing a newly created screenshot. Only retry visible cells.
func visibleThumbnail(ctx context.Context, cache string, shot sidebarShot, stale func() bool) string {
	path, err := makeSidebarThumb(cache, shot)
	if err == nil || stale() {
		return path
	}
	select {
	case <-ctx.Done():
		return ""
	case <-time.After(120 * time.Millisecond):
	}
	if stale() {
		return ""
	}
	path, _ = makeSidebarThumb(cache, shot)
	return path
}
