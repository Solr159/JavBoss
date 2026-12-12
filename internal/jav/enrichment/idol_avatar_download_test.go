package enrichment

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func testAvatarImage(t *testing.T, format string) []byte {
	t.Helper()
	if format == "webp" {
		// An 8x12 solid-color WebP fixture.
		data, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoIAAwAAUAmJaQAA3AA/vz0AAA=")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 12))
	var out bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&out, img, nil)
	} else {
		err = png.Encode(&out, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestDownloadIdolAvatarPrefersSquareAndFallsBackInSourceOrder(t *testing.T) {
	encode := func(width, height int) []byte {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	images := map[string][]byte{
		"portrait": encode(60, 100), "landscape": encode(100, 60),
		"square": encode(100, 100), "second-square": encode(120, 120),
		"near-square": encode(90, 100), "wide-square": encode(100, 90),
		"outside-tolerance": encode(89, 100),
	}
	images["corrupt-square"] = images["square"][:len(images["square"])-16]
	for _, tc := range []struct {
		name       string
		candidates []string
		want       string
		requests   []string
	}{
		{"square beats portrait", []string{"portrait", "square", "landscape"}, "square", []string{"portrait", "square"}},
		{"square ties keep source order", []string{"square", "second-square"}, "square", []string{"square"}},
		{"near-square counts", []string{"portrait", "near-square", "square"}, "near-square", []string{"portrait", "near-square"}},
		{"landscape tolerance", []string{"portrait", "wide-square"}, "wide-square", []string{"portrait", "wide-square"}},
		{"outside tolerance", []string{"portrait", "outside-tolerance", "square"}, "square", []string{"portrait", "outside-tolerance", "square"}},
		{"no square keeps first valid source", []string{"portrait", "landscape"}, "portrait", []string{"portrait", "landscape"}},
		{"failed candidate falls back", []string{"missing", "square"}, "square", []string{"missing", "square"}},
		{"invalid square does not win", []string{"portrait", "corrupt-square"}, "portrait", []string{"portrait", "corrupt-square"}},
		{"duplicate URLs only downloaded once", []string{"portrait", "portrait", "square"}, "square", []string{"portrait", "square"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				name := r.URL.Path[1:]
				requests = append(requests, name)
				if body, ok := images[name]; ok {
					w.Write(body)
				} else {
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			urls := make([]string, len(tc.candidates))
			for i, name := range tc.candidates {
				urls[i] = server.URL + "/" + name
			}
			dir := t.TempDir()
			got, err := downloadIdolAvatar(t.Context(), server.Client(), dir, 123, urls...)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(got)
			if err != nil || !bytes.Equal(data, images[tc.want]) {
				t.Fatalf("saved the wrong portrait; want %q, error=%v", tc.want, err)
			}
			if !slices.Equal(requests, tc.requests) {
				t.Fatalf("requests = %v, want %v", requests, tc.requests)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 2 || files[0].Name() != "123.png" || files[1].Name() != "thumbnails" {
				t.Fatalf("unexpected files left after selection: %v, %v", files, err)
			}
		})
	}
}

func TestDownloadIdolAvatarCancellationCleansSavedFallback(t *testing.T) {
	portrait := testAvatarImage(t, "png")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/portrait" {
			w.Write(portrait)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	dir := t.TempDir()
	if _, err := downloadIdolAvatar(ctx, server.Client(), dir, 123, server.URL+"/portrait", server.URL+"/slow"); err == nil {
		t.Fatal("expected cancellation error")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("left fallback or temporary file after cancellation: %v, %v", files, err)
	}
}

func TestDownloadIdolAvatarUsesActualFormatAndKeepsExistingPortrait(t *testing.T) {
	for _, format := range []string{"jpeg", "png", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := testAvatarImage(t, format)
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "text/html")
				w.Write(data)
			}))
			defer server.Close()
			dir := filepath.Join(t.TempDir(), "avatars")
			for attempt := range 2 {
				got, err := downloadIdolAvatar(t.Context(), server.Client(), dir, 123, server.URL+"/wrong.webp")
				want := filepath.Join(dir, "123"+avatarImageExtension(format))
				if err != nil || got != want {
					t.Fatalf("download = %q, %v; want %q", got, err, want)
				}
				if found, ok := FindIdolAvatarPath(dir, 123); !ok || found != want {
					t.Fatalf("find = %q, %v", found, ok)
				}
				stored, err := os.ReadFile(got)
				if err != nil || !bytes.Equal(stored, data) {
					t.Fatal("saved bytes differ from source")
				}
				thumbnail := filepath.Join(dir, "thumbnails", "64-v1", filepath.Base(got)+".png")
				cached, err := os.ReadFile(thumbnail)
				if err != nil {
					t.Fatalf("thumbnail was not prepared: %v", err)
				}
				cfg, format, err := image.DecodeConfig(bytes.NewReader(cached))
				if err != nil || format != "png" || cfg.Width != 64 || cfg.Height != 64 {
					t.Fatalf("invalid prepared thumbnail: %+v, %s, %v", cfg, format, err)
				}
				if attempt == 0 {
					// An existing original must also repair a missing thumbnail.
					if err := os.Remove(thumbnail); err != nil {
						t.Fatal(err)
					}
				}
			}
			files, _ := os.ReadDir(dir)
			if requests != 1 || len(files) != 2 {
				t.Fatalf("requests=%d files=%v", requests, files)
			}
		})
	}
}

func TestDownloadIdolAvatarThumbnailFailurePreservesOriginalForRetry(t *testing.T) {
	data := testAvatarImage(t, "png")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write(data)
	}))
	defer server.Close()
	dir := t.TempDir()
	blocked := filepath.Join(dir, "thumbnails")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := downloadIdolAvatar(t.Context(), server.Client(), dir, 1, server.URL); err == nil {
		t.Fatal("expected thumbnail generation failure")
	}
	if _, ok := FindIdolAvatarPath(dir, 1); !ok {
		t.Fatal("thumbnail failure lost the original")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if _, err := downloadIdolAvatar(t.Context(), server.Client(), dir, 1, server.URL); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("retry downloaded the original again: requests=%d", requests)
	}
}

func TestDownloadIdolAvatarRejectsInvalidResponsesAndCleansTemporaryFiles(t *testing.T) {
	validPNG := testAvatarImage(t, "png")
	for _, tc := range []struct {
		name   string
		status int
		body   []byte
	}{
		{"html", 200, []byte("<html>not an image</html>")},
		{"empty", 200, nil},
		{"truncated", 200, validPNG[:len(validPNG)-16]},
		{"not found", 404, validPNG},
		{"oversized", 200, make([]byte, maxAvatarBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write(tc.body)
			}))
			defer server.Close()
			dir := t.TempDir()
			if _, err := downloadIdolAvatar(t.Context(), server.Client(), dir, 1, server.URL); err == nil {
				t.Fatal("accepted invalid response")
			}
			files, _ := os.ReadDir(dir)
			if len(files) != 0 {
				t.Fatalf("left files after failure: %v", files)
			}
		})
	}
}

func TestDownloadIdolAvatarCancellationAndInvalidIDs(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	defer cancel()
	dir := t.TempDir()
	if _, err := downloadIdolAvatar(ctx, server.Client(), dir, 1, server.URL); err == nil {
		t.Fatal("expected cancellation error")
	}
	for _, id := range []int64{0, -1} {
		if _, err := downloadIdolAvatar(t.Context(), server.Client(), dir, id, server.URL); err == nil {
			t.Fatal("accepted invalid idol ID")
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatalf("left files after cancellation: %v", files)
	}
}
