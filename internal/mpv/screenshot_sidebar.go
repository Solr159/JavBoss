package mpv

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"javboss/internal/common/logging"
)

type screenshotSidebar struct {
	cancel   context.CancelFunc
	requests chan screenshotRange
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

// Write a fresh immutable file. mpv can still have the previous file mapped.
func makeSidebarThumb(dir, path string) (string, error) {
	f, err := os.Open(path)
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

var sidebarRevision atomic.Uint64

func startScreenshotSidebar(endpoint string, id int64, dir string) *screenshotSidebar {
	ctx, cancel := context.WithCancel(context.Background())
	s := &screenshotSidebar{cancel: cancel, requests: make(chan screenshotRange, 1)}
	playlistWatchers.Add(1)
	go func() {
		defer playlistWatchers.Done()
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
	refresh := time.NewTimer(0)
	defer refresh.Stop()
	var shots []sidebarShot
	var revision string
	thumbs := map[sidebarShot]string{}
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok || event.Name == dir && event.Has(fsnotify.Remove|fsnotify.Rename) {
				events = nil
				refresh.Reset(time.Second)
				continue
			}
			if screenshotPattern.MatchString(filepath.Base(event.Name)) {
				refresh.Reset(100 * time.Millisecond)
			}
		case _, ok := <-failures:
			if !ok {
				failures = nil
			}
			refresh.Reset(100 * time.Millisecond)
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
			shots = next
			revision = strconv.FormatUint(sidebarRevision.Add(1), 10)
			send("javboss-shots", revision, shots)
		case r := <-s.requests:
			if r.revision != revision || r.last > len(shots) {
				continue
			}
			s.renderRange(ctx, cache, shots, thumbs, r, send)
		}
	}
}

func (s *screenshotSidebar) renderRange(ctx context.Context, cache string, shots []sidebarShot, thumbs map[sidebarShot]string, r screenshotRange, send func(string, string, any)) {
	window := shots[max(0, r.first-1-r.columns):min(len(shots), r.last+r.columns)]
	for shot, path := range thumbs {
		if !slices.Contains(window, shot) {
			os.Remove(path)
			delete(thumbs, shot)
		}
	}
	stale := func() bool { return ctx.Err() != nil || len(s.requests) > 0 }
	ready := map[int]string{}
	for i := r.first; i <= r.last; i++ {
		if stale() {
			return
		}
		shot := shots[i-1]
		if thumbs[shot] == "" {
			path, err := makeSidebarThumb(cache, shot.path)
			if err != nil {
				// mpv may still be writing a newly created screenshot.
				select {
				case <-ctx.Done():
					return
				case <-time.After(120 * time.Millisecond):
				}
				path, err = makeSidebarThumb(cache, shot.path)
				if err != nil {
					continue
				}
			}
			thumbs[shot] = path
		}
		ready[i] = thumbs[shot]
	}
	if stale() {
		return
	}
	send("javboss-thumbs", fmt.Sprintf("%s:%d:%d:%d", r.revision, r.first, r.last, r.columns), ready)
	// Prefetch the adjacent rows after publishing the visible cells.
	for _, shot := range window {
		if stale() {
			return
		}
		if thumbs[shot] == "" {
			thumbs[shot], _ = makeSidebarThumb(cache, shot.path)
		}
	}
}
