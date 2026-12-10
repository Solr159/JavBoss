// Package avatar stores independent actress portraits by database ID.
package avatar

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes  = 20 << 20
	maxImagePixels = 25_000_000
)

// FindPath finds a readable portrait with an extension matching its image format.
func FindPath(dir string, idolID int64) (string, bool) {
	if strings.TrimSpace(dir) == "" || idolID <= 0 {
		return "", false
	}
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		name := filepath.Join(dir, strconv.FormatInt(idolID, 10)+ext)
		file, err := os.Open(name)
		if err != nil {
			continue
		}
		format, err := inspectImage(file)
		file.Close()
		if err == nil && imageExtension(format) == ext {
			return name, true
		}
	}
	return "", false
}

// Download saves a validated image via a temporary file in the same directory.
// Existing portraits are kept. The caller serializes downloads for the same ID.
func Download(ctx context.Context, client *http.Client, dir string, idolID int64, imageURL string) (string, error) {
	if strings.TrimSpace(dir) == "" || idolID <= 0 {
		return "", errors.New("avatar directory and positive idol id are required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if existing, ok := FindPath(dir, idolID); ok {
		return existing, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return "", fmt.Errorf("build avatar request: %w", err)
	}
	if req.URL.Hostname() == "" || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return "", errors.New("avatar url must be http or https")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download avatar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download avatar: status %s", resp.Status)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create avatar directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".avatar-"+strconv.FormatInt(idolID, 10)+"-*")
	if err != nil {
		return "", fmt.Errorf("create avatar temporary file: %w", err)
	}
	defer func() {
		file.Close()
		os.Remove(file.Name())
	}()
	size, err := io.Copy(file, io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("write avatar: %w", err)
	}
	if size > maxImageBytes {
		return "", errors.New("avatar exceeds size limit")
	}
	format, err := inspectImage(file)
	if err != nil {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if _, _, err := image.Decode(file); err != nil {
		return "", fmt.Errorf("decode avatar: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close avatar: %w", err)
	}
	target := filepath.Join(dir, strconv.FormatInt(idolID, 10)+imageExtension(format))
	if err := os.Rename(file.Name(), target); err != nil {
		return "", fmt.Errorf("save avatar: %w", err)
	}
	return target, nil
}

func inspectImage(file *os.File) (string, error) {
	stat, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > maxImageBytes {
		return "", errors.New("invalid avatar file size or type")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	cfg, format, err := image.DecodeConfig(file)
	if err != nil {
		return "", fmt.Errorf("read avatar format: %w", err)
	}
	if imageExtension(format) == "" || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return "", errors.New("unsupported avatar format or dimensions")
	}
	return format, nil
}

func imageExtension(format string) string {
	if format == "jpeg" {
		return ".jpg"
	}
	if format == "png" || format == "webp" {
		return "." + format
	}
	return ""
}
