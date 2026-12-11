package enrichment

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

func TestIdolAvatarThumbnail(t *testing.T) {
	source := filepath.Join(t.TempDir(), "1.png")
	writePortrait := func(center color.NRGBA) {
		t.Helper()
		img := image.NewNRGBA(image.Rect(0, 0, 320, 160))
		for y := 0; y < 160; y++ {
			for x := 0; x < 320; x++ {
				pixel := color.NRGBA{R: 255, A: 255}
				if x >= 80 && x < 240 {
					pixel = center
				}
				img.SetNRGBA(x, y, pixel)
			}
		}
		file, err := os.Create(source)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, img); err != nil {
			t.Fatal(err)
		}
	}
	blue := color.NRGBA{B: 255, A: 255}
	writePortrait(blue)
	original, _ := os.ReadFile(source)
	path, err := IdolAvatarThumbnail(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	checkImage := func(want color.NRGBA) {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		img, err := png.Decode(file)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("thumbnail bounds = %v", img.Bounds())
		}
		for _, p := range []image.Point{{0, 0}, {32, 32}, {63, 63}} {
			if got := color.NRGBAModel.Convert(img.At(p.X, p.Y)); got != want {
				t.Fatalf("pixel at %v = %v, want centered crop %v", p, got, want)
			}
		}
	}
	checkImage(blue)
	unchanged, _ := os.ReadFile(source)
	if string(unchanged) != string(original) {
		t.Fatal("original portrait changed")
	}
	before, _ := os.Stat(path)
	if _, err := IdolAvatarThumbnail(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) {
		t.Fatal("cached thumbnail was regenerated")
	}
	green := color.NRGBA{G: 255, A: 255}
	writePortrait(green)
	updated := before.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(source, updated, updated); err != nil {
		t.Fatal(err)
	}
	if _, err := IdolAvatarThumbnail(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	checkImage(green)
}

func TestIdolAvatarThumbnailInvalidAndCancelled(t *testing.T) {
	source := filepath.Join(t.TempDir(), "1.png")
	if err := os.WriteFile(source, []byte("invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := IdolAvatarThumbnail(context.Background(), source); err == nil {
		t.Fatal("accepted corrupt image")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := IdolAvatarThumbnail(ctx, source); err != context.Canceled {
		t.Fatalf("error = %v", err)
	}
}
