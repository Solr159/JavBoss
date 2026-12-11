package enrichment

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

// Bound full-size image decoding memory, including requests for different idols.
var idolThumbnailSlot = make(chan struct{}, 1)

// IdolAvatarThumbnail creates a centered 64px crop, preserving the original.
// The disk cache is refreshed when the source modification time changes.
func IdolAvatarThumbnail(ctx context.Context, source string) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", fmt.Errorf("stat avatar: %w", err)
	}
	dir := filepath.Join(filepath.Dir(source), "thumbnails", "64-v1")
	target := filepath.Join(dir, filepath.Base(source)+".png")
	cached := func() bool {
		stat, err := os.Stat(target)
		return err == nil && stat.Mode().IsRegular() && stat.Size() > 0 && stat.ModTime().Equal(info.ModTime())
	}
	if cached() {
		return target, nil
	}
	select {
	case idolThumbnailSlot <- struct{}{}:
		defer func() { <-idolThumbnailSlot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if cached() {
		return target, nil
	}
	file, err := os.Open(source)
	if err != nil {
		return "", fmt.Errorf("open avatar: %w", err)
	}
	defer file.Close()
	if _, err := inspectAvatarImage(file); err != nil {
		return "", err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return "", err
	}
	portrait, _, err := image.Decode(file)
	if err != nil {
		return "", fmt.Errorf("decode avatar: %w", err)
	}
	bounds := portrait.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	x, y := bounds.Min.X+(bounds.Dx()-side)/2, bounds.Min.Y+(bounds.Dy()-side)/2
	thumbnail := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	draw.CatmullRom.Scale(thumbnail, thumbnail.Bounds(), portrait, image.Rect(x, y, x+side, y+side), draw.Src, nil)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create avatar thumbnail directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".thumbnail-*")
	if err != nil {
		return "", fmt.Errorf("create avatar thumbnail: %w", err)
	}
	defer os.Remove(temp.Name())
	if err := png.Encode(temp, thumbnail); err != nil {
		temp.Close()
		return "", fmt.Errorf("encode avatar thumbnail: %w", err)
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	if err := os.Chtimes(temp.Name(), info.ModTime(), info.ModTime()); err != nil {
		return "", err
	}
	if err := os.Rename(temp.Name(), target); err != nil {
		return "", fmt.Errorf("save avatar thumbnail: %w", err)
	}
	return target, nil
}
