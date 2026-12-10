package avatar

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
	"testing"
)

func testImage(t *testing.T, format string) []byte {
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

func TestDownloadUsesActualFormatAndKeepsExistingPortrait(t *testing.T) {
	for _, format := range []string{"jpeg", "png", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := testImage(t, format)
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "text/html")
				w.Write(data)
			}))
			defer server.Close()
			dir := filepath.Join(t.TempDir(), "avatars")
			for range 2 {
				got, err := Download(t.Context(), server.Client(), dir, 123, server.URL+"/wrong.webp")
				want := filepath.Join(dir, "123"+imageExtension(format))
				if err != nil || got != want {
					t.Fatalf("download = %q, %v; want %q", got, err, want)
				}
				if found, ok := FindPath(dir, 123); !ok || found != want {
					t.Fatalf("find = %q, %v", found, ok)
				}
				stored, err := os.ReadFile(got)
				if err != nil || !bytes.Equal(stored, data) {
					t.Fatal("saved bytes differ from source")
				}
			}
			files, _ := os.ReadDir(dir)
			if requests != 1 || len(files) != 1 {
				t.Fatalf("requests=%d files=%v", requests, files)
			}
		})
	}
}

func TestDownloadRejectsInvalidResponsesAndCleansTemporaryFiles(t *testing.T) {
	validPNG := testImage(t, "png")
	for _, tc := range []struct {
		name   string
		status int
		body   []byte
	}{
		{"html", 200, []byte("<html>not an image</html>")},
		{"empty", 200, nil},
		{"truncated", 200, validPNG[:len(validPNG)-16]},
		{"not found", 404, validPNG},
		{"oversized", 200, make([]byte, maxImageBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write(tc.body)
			}))
			defer server.Close()
			dir := t.TempDir()
			if _, err := Download(t.Context(), server.Client(), dir, 1, server.URL); err == nil {
				t.Fatal("accepted invalid response")
			}
			files, _ := os.ReadDir(dir)
			if len(files) != 0 {
				t.Fatalf("left files after failure: %v", files)
			}
		})
	}
}

func TestDownloadCancellationAndInvalidIDs(t *testing.T) {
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
	if _, err := Download(ctx, server.Client(), dir, 1, server.URL); err == nil {
		t.Fatal("expected cancellation error")
	}
	for _, id := range []int64{0, -1} {
		if _, err := Download(t.Context(), server.Client(), dir, id, server.URL); err == nil {
			t.Fatal("accepted invalid idol ID")
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatalf("left files after cancellation: %v", files)
	}
}
