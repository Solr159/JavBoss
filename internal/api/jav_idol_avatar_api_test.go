package api

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"javboss/internal/common"
)

func TestGetJavIdolAvatar(t *testing.T) {
	dir := t.TempDir()
	previous := common.SetConfig(&common.Config{DatabasePath: filepath.Join(dir, "javboss.db")})
	t.Cleanup(func() { common.SetConfig(previous) })
	if err := os.Mkdir(filepath.Join(dir, "avatars"), 0o755); err != nil {
		t.Fatal(err)
	}
	var pngImage, jpegImage bytes.Buffer
	portrait := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&pngImage, portrait); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegImage, portrait, nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"1.png": pngImage.Bytes(), "2.jpg": jpegImage.Bytes(), "3.jpg": []byte("invalid image")} {
		if err := os.WriteFile(filepath.Join(dir, "avatars", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav/idols/:id/avatar", getJavIdolAvatar)
	for _, tc := range []struct {
		id          string
		status      int
		body        []byte
		contentType string
	}{
		{"1", http.StatusOK, pngImage.Bytes(), "image/png"},
		{"2", http.StatusOK, jpegImage.Bytes(), "image/jpeg"},
		{"3", http.StatusNotFound, nil, ""},
		{"999", http.StatusNotFound, nil, ""},
		{"0", http.StatusBadRequest, nil, ""},
		{"-1", http.StatusBadRequest, nil, ""},
		{"invalid", http.StatusBadRequest, nil, ""},
	} {
		t.Run(tc.id, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/jav/idols/"+tc.id+"/avatar", nil))
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
			if tc.body != nil && (!bytes.Equal(response.Body.Bytes(), tc.body) || response.Header().Get("Content-Type") != tc.contentType) {
				t.Fatal("avatar response did not preserve image bytes and content type")
			}
		})
	}
	t.Run("thumbnail and conditional request", func(t *testing.T) {
		url := "/jav/idols/1/avatar?thumbnail=1"
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, url, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d", response.Code)
		}
		cfg, format, err := image.DecodeConfig(response.Body)
		if err != nil || cfg.Width != 64 || cfg.Height != 64 || format != "png" {
			t.Fatalf("thumbnail = %+v, %s, %v", cfg, format, err)
		}
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("If-Modified-Since", response.Header().Get("Last-Modified"))
		cached := httptest.NewRecorder()
		router.ServeHTTP(cached, req)
		if cached.Code != http.StatusNotModified {
			t.Fatalf("cached status = %d", cached.Code)
		}
	})
}
