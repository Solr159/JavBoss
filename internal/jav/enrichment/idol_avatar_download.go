package enrichment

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
	"time"

	_ "golang.org/x/image/webp"
)

const (
	maxAvatarBytes  = 20 << 20
	maxAvatarPixels = 25_000_000
)

// FindIdolAvatarPath finds a readable portrait with an extension matching its image format.
func FindIdolAvatarPath(dir string, idolID int64) (string, bool) {
	if strings.TrimSpace(dir) == "" || idolID <= 0 {
		return "", false
	}
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		name := filepath.Join(dir, strconv.FormatInt(idolID, 10)+ext)
		file, err := os.Open(name)
		if err != nil {
			continue
		}
		format, err := inspectAvatarImage(file)
		file.Close()
		if err == nil && avatarImageExtension(format) == ext {
			return name, true
		}
	}
	return "", false
}

// downloadIdolAvatar prefers the first near-square portrait (short/long side >= 90%),
// falling back to the first valid image in source priority order. Existing
// portraits are kept. A successful return also guarantees a cached thumbnail.
// The caller serializes downloads for the same ID.
func downloadIdolAvatar(ctx context.Context, client *http.Client, dir string, idolID int64, imageURLs ...string) (string, error) {
	if strings.TrimSpace(dir) == "" || idolID <= 0 {
		return "", errors.New("avatar directory and positive idol id are required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if existing, ok := FindIdolAvatarPath(dir, idolID); ok {
		if _, err := IdolAvatarThumbnail(ctx, existing); err != nil {
			return existing, fmt.Errorf("prepare avatar thumbnail: %w", err)
		}
		return existing, nil
	}
	var selected *downloadedAvatar
	defer func() {
		if selected != nil {
			os.Remove(selected.path)
		}
	}()
	lastErr := errors.New("no avatar candidates")
	seen := make(map[string]bool)
	for _, imageURL := range imageURLs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if seen[imageURL] {
			continue
		}
		seen[imageURL] = true
		candidateCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		candidate, err := downloadAvatarCandidate(candidateCtx, client, dir, idolID, imageURL)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		if selected == nil || candidate.square {
			if selected != nil {
				os.Remove(selected.path)
			}
			selected = candidate
		} else {
			os.Remove(candidate.path)
		}
		if selected.square {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if selected == nil {
		return "", lastErr
	}
	target := filepath.Join(dir, strconv.FormatInt(idolID, 10)+selected.ext)
	if err := os.Rename(selected.path, target); err != nil {
		return "", fmt.Errorf("save avatar: %w", err)
	}
	if _, err := IdolAvatarThumbnail(ctx, target); err != nil {
		return target, fmt.Errorf("prepare avatar thumbnail: %w", err)
	}
	return target, nil
}

type downloadedAvatar struct {
	path   string
	ext    string
	square bool
}

func downloadAvatarCandidate(ctx context.Context, client *http.Client, dir string, idolID int64, imageURL string) (*downloadedAvatar, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build avatar request: %w", err)
	}
	if req.URL.Hostname() == "" || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return nil, errors.New("avatar url must be http or https")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download avatar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download avatar: status %s", resp.Status)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create avatar directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".avatar-"+strconv.FormatInt(idolID, 10)+"-*")
	if err != nil {
		return nil, fmt.Errorf("create avatar temporary file: %w", err)
	}
	keep := false
	defer func() {
		file.Close()
		if !keep {
			os.Remove(file.Name())
		}
	}()
	size, err := io.Copy(file, io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil {
		return nil, fmt.Errorf("write avatar: %w", err)
	}
	if size > maxAvatarBytes {
		return nil, errors.New("avatar exceeds size limit")
	}
	format, err := inspectAvatarImage(file)
	if err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("decode avatar: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close avatar: %w", err)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	keep = true
	return &downloadedAvatar{
		path: file.Name(), ext: avatarImageExtension(format),
		square: int64(min(w, h))*10 >= int64(max(w, h))*9,
	}, nil
}

func inspectAvatarImage(file *os.File) (string, error) {
	stat, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > maxAvatarBytes {
		return "", errors.New("invalid avatar file size or type")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	cfg, format, err := image.DecodeConfig(file)
	if err != nil {
		return "", fmt.Errorf("read avatar format: %w", err)
	}
	if avatarImageExtension(format) == "" || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxAvatarPixels {
		return "", errors.New("unsupported avatar format or dimensions")
	}
	return format, nil
}

func avatarImageExtension(format string) string {
	if format == "jpeg" {
		return ".jpg"
	}
	if format == "png" || format == "webp" {
		return "." + format
	}
	return ""
}
