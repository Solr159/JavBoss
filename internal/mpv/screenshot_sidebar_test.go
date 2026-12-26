package mpv

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSidebarShotOrder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"mpv_00-01-01.1.webp", "mpv_00-01-01.jpg", "mpv_00-00-59.012.PNG", "mpv_01-00-00.jpeg", "mpv_01-60-00.jpg", "other.jpg", "mpv_00-00-00.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	shots, err := sidebarShots(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{59.012, 61, 61.1, 3600}
	if len(shots) != len(want) {
		t.Fatalf("shots=%v", shots)
	}
	for i, sec := range want {
		if shots[i].Time != sec {
			t.Errorf("shot %d time = %f, want %f", i, shots[i].Time, sec)
		}
	}
	if shots[0].Label != "00:00:59" {
		t.Fatal(shots[0].Label)
	}
}

func TestChangedScreenshotIsPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mpv_00-00-01.png")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	shots, err := sidebarShots(dir)
	if err != nil || len(shots) != 1 {
		t.Fatalf("shots=%v err=%v", shots, err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := shots[0].remove(); err == nil {
		t.Fatal("deleted changed screenshot")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "replacement" {
		t.Fatalf("replacement lost: %v", err)
	}
}

func TestScreenshotSidebarUpdates(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := &screenshotSidebar{
		requests: make(chan screenshotRange, 1),
		deletes:  make(chan screenshotDelete, 1),
		done:     ctx.Done(),
	}
	type update struct {
		name, revision string
		data           any
	}
	updates := make(chan update, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.watch(ctx, dir, cache, func(name, revision string, data any) {
			select {
			case updates <- update{name, revision, data}:
				// Deletion and directory refresh must work even while a render is blocked.
				if name == "javboss-thumbs" {
					<-ctx.Done()
				}
			case <-ctx.Done():
			}
		})
	}()
	defer func() { cancel(); <-done }()
	receive := func(name string) update {
		t.Helper()
		select {
		case u := <-updates:
			if u.name != name {
				t.Fatalf("got %s, want %s", u.name, name)
			}
			return u
		case <-time.After(4 * time.Second):
			t.Fatalf("timeout waiting for %s", name)
		}
		return update{}
	}
	empty := receive("javboss-shots")
	if len(empty.data.([]sidebarShot)) != 0 {
		t.Fatal(empty)
	}
	path := filepath.Join(dir, "mpv_00-02-03.456.png")
	f, err := os.Create(path + ".tmp")
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
	added := receive("javboss-shots")
	if len(added.data.([]sidebarShot)) != 1 {
		t.Fatal(added)
	}
	s.request([]string{"javboss-screenshot-range", added.revision, "1", "1", "1"})
	ready := receive("javboss-thumbs")
	if ready.revision != added.revision+":1:1:1" {
		t.Fatal(ready)
	}
	pixels, err := os.ReadFile(ready.data.(map[int]string)[1])
	if err != nil {
		t.Fatal(err)
	}
	center := (thumbWidth*thumbHeight/2 + thumbWidth/2) * 4
	if len(pixels) != thumbWidth*thumbHeight*4 || pixels[center] != 0 || pixels[center+2] != 255 || pixels[center+3] != 255 || pixels[2] != 0 {
		t.Fatal("expected centered opaque red BGRA thumbnail with black side bars")
	}
	// The solid red source has no white pixels except the timestamp.
	white := false
	for y := thumbHeight * 3 / 4; y < thumbHeight && !white; y++ {
		for x := thumbWidth / 2; x < thumbWidth; x++ {
			offset := (y*thumbWidth + x) * 4
			if pixels[offset] == 255 && pixels[offset+1] == 255 && pixels[offset+2] == 255 {
				white = true
				break
			}
		}
	}
	if !white {
		t.Fatal("expected timestamp in lower right of thumbnail")
	}
	// Insert before the displayed screenshot while thumbnail delivery is stalled.
	other := filepath.Join(dir, "mpv_00-01-00.png")
	if err := os.WriteFile(other, nil, 0600); err != nil {
		t.Fatal(err)
	}
	pair := receive("javboss-shots")
	if len(pair.data.([]sidebarShot)) != 2 {
		t.Fatal(pair)
	}
	events := &playlistEvents{screenshots: s}
	remove := func(version, index string) {
		callback := events.handle(playlistEvent{Event: "client-message", Args: []string{"javboss-delete-screenshot", version, index}})
		callback()
	}
	remove(added.revision, "1")
	remove(pair.revision, "3")
	remove(pair.revision, "2")
	remove(pair.revision, "1")
	for range 2 {
		if result := receive("javboss-shot-deleted"); result.data != true || result.revision != pair.revision {
			t.Fatal(result)
		}
	}
	for _, file := range []string{path, other} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("expected deleted screenshot, got %v", err)
		}
	}
	removed := receive("javboss-shots")
	if len(removed.data.([]sidebarShot)) != 0 || removed.revision == pair.revision {
		t.Fatal(removed)
	}
}

func TestScreenshotGridPrefetch(t *testing.T) {
	cache := t.TempDir()
	shots := make([]sidebarShot, 12)
	for i := range shots {
		shots[i] = sidebarShot{Time: float64(i), path: "../../web/public/icon-192.png"}
	}
	s := &screenshotSidebar{requests: make(chan screenshotRange, 1)}
	s.request([]string{"javboss-screenshot-range", "rev", "5", "8", "2"})
	thumbs := map[sidebarShot]string{}
	var updates []map[int]string
	s.renderRange(t.Context(), cache, shots, thumbs, <-s.requests, func(name, version string, data any) {
		if name != "javboss-thumbs" || version != "rev:5:8:2" {
			t.Fatalf("unexpected update: %s %s", name, version)
		}
		updates = append(updates, maps.Clone(data.(map[int]string)))
		if len(thumbs) != len(updates)*2 {
			t.Fatalf("expected one more row before prefetch, got %d thumbnails", len(thumbs))
		}
	})
	if len(updates) != 2 || len(updates[0]) != 2 || len(updates[1]) != 4 {
		t.Fatalf("expected cumulative row updates, got %v", updates)
	}
	for i := 5; i <= 8; i++ {
		if updates[1][i] == "" || (i <= 6 && updates[0][i] != updates[1][i]) {
			t.Fatalf("missing or changed thumbnail %d", i)
		}
	}
	for i, shot := range shots {
		if (thumbs[shot] != "") != (i >= 2 && i < 10) {
			t.Errorf("unexpected cache state for shot %d", i+1)
		}
	}
}

func TestScreenshotGridSupersededRange(t *testing.T) {
	cache := t.TempDir()
	shots := make([]sidebarShot, 9)
	for i := range shots {
		shots[i] = sidebarShot{Time: float64(i), path: "../../web/public/icon-192.png"}
	}
	s := &screenshotSidebar{requests: make(chan screenshotRange, 1)}
	thumbs := map[sidebarShot]string{}
	s.renderRange(t.Context(), cache, shots, thumbs, screenshotRange{"rev", 1, 9, 4}, func(_, _ string, data any) {
		if len(data.(map[int]string)) != 4 {
			t.Fatal("expected only the first row before scrolling")
		}
		s.request([]string{"javboss-screenshot-range", "rev", "1", "5", "4"})
	})
	if len(thumbs) != 4 || len(s.requests) != 1 {
		t.Fatal("superseded range continued decoding or prefetching")
	}
	var counts []int
	s.renderRange(t.Context(), cache, shots, thumbs, <-s.requests, func(_, _ string, data any) {
		counts = append(counts, len(data.(map[int]string)))
	})
	if len(counts) != 2 || counts[0] != 4 || counts[1] != 5 {
		t.Fatalf("expected cached row followed by partial row, got %v", counts)
	}
}
