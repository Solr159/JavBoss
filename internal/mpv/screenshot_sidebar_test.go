package mpv

import (
	"context"
	"image"
	"image/color"
	"image/png"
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

func TestScreenshotSidebarUpdates(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := &screenshotSidebar{requests: make(chan screenshotRange, 1)}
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
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	removed := receive("javboss-shots")
	if len(removed.data.([]sidebarShot)) != 0 || removed.revision == added.revision {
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
	s.renderRange(t.Context(), cache, shots, thumbs, <-s.requests, func(name, version string, data any) {
		if name != "javboss-thumbs" || version != "rev:5:8:2" || len(data.(map[int]string)) != 4 || len(thumbs) != 4 {
			t.Fatalf("expected only visible cells before prefetch: %s %s %v", name, version, data)
		}
	})
	for i, shot := range shots {
		if (thumbs[shot] != "") != (i >= 2 && i < 10) {
			t.Errorf("unexpected cache state for shot %d", i+1)
		}
	}
}
