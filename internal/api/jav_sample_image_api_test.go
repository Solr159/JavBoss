package api

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	dbpkg "javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
	"javboss/internal/util"

	"github.com/gin-gonic/gin"
)

// A confirmed miss exercises every fallback without reaching external providers.
type sampleImageMissCache struct {
	keys []string
}

func (c *sampleImageMissCache) Get(key string, _ time.Time) ([]byte, bool, error) {
	c.keys = append(c.keys, key)
	return []byte(`{"status":"not_found"}`), true, nil
}

func (*sampleImageMissCache) Set(string, []byte, time.Time) error { return nil }

func TestResolveJavSampleImagesUsesStoredReleaseDate(t *testing.T) {
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "samples.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	deps := newTestDependencies()
	deps.database = database
	deps.bindDatabase(t)
	router := gin.New()
	router.POST("/jav/items/:id/sample-images", resolveJavSampleImages)
	const day = int64(1704067200)
	uncensored, censored := true, false
	for _, tc := range []struct {
		code       string
		release    int64
		uncensored *bool
		providers  []string
	}{
		{"FC2_PPV_0012345", day, &uncensored, []string{"freejavbt", "jphoo"}},
		{"ABC-001", day, &censored, []string{"javmenu", "javbus"}},
		{"FC2-PPV-0012346", 0, nil, []string{"freejavbt", "jphoo"}},
		{"ABC-002", 0, nil, []string{"javmenu", "javbus"}},
		{"ABC-003", day, &uncensored, []string{"javbus", "javmenu"}},
		{"ABC-004", 0, &uncensored, []string{"javbus", "javmenu"}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			cache := &sampleImageMissCache{}
			scrape.SetCache(cache)
			t.Cleanup(func() { scrape.SetCache(nil) })
			item := models.Jav{Code: tc.code, ReleaseUnix: tc.release, IsUncensored: tc.uncensored}
			if err := database.Create(&item).Error; err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/jav/items/%d/sample-images", item.ID), nil))
			if rec.Code != http.StatusOK || len(cache.keys) != len(tc.providers) {
				t.Fatalf("status=%d lookups=%v", rec.Code, cache.keys)
			}
			for i, key := range cache.keys {
				if tc.release > 0 {
					var ok bool
					key, ok = strings.CutPrefix(key, "release:v2:2024-01-01:")
					if !ok {
						t.Fatalf("expected dated lookup, got %s", key)
					}
				}
				if strings.HasPrefix(key, "release:") || !strings.Contains(key, ":jav:"+tc.providers[i]+":lookup_jav:") {
					t.Fatalf("unexpected lookup %s", key)
				}
			}
		})
	}
}

func TestFC2SampleImagesRetryAndDisplay(t *testing.T) {
	deps := newTestDependencies()
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	encoded := make([]byte, plain.Len()+1)
	encoded[0] = 0xa8
	for i, b := range plain.Bytes() {
		encoded[i+1] = b ^ encoded[0]
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/encoded.jpg":
			w.Header().Set("Content-Type", "binary/octet-stream")
			_, _ = w.Write(encoded)
		case "/plain.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(plain.Bytes())
		case "/invalid.jpg":
			_, _ = w.Write([]byte("not an image"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	valid, err := validateJavSampleImageDetailURL(context.Background(), upstream.URL+"/encoded.jpg")
	if err != nil || !valid {
		t.Fatalf("encoded sample rejected: valid=%v err=%v", valid, err)
	}

	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}

	deps.database = database
	deps.bindDatabase(t)
	t.Cleanup(func() {

		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	item := models.Jav{Code: "FC2-PPV-1234567", SampleImages: models.NewJavSampleImagesNotFound()}
	if err := database.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	want := models.JavSampleImages{
		{ThumbnailURL: upstream.URL + "/encoded.jpg", DetailURL: upstream.URL + "/plain.jpg"},
		{ThumbnailURL: upstream.URL + "/invalid.jpg", DetailURL: upstream.URL + "/missing.jpg"},
	}
	stored, err := dbpkg.Default().SetJavSampleImagesIfEmpty(context.Background(), item.ID, want)
	if err != nil || !reflect.DeepEqual(stored, want) {
		t.Fatalf("FC2 miss was not replaced: %v, %v", stored, err)
	}
	stored, err = dbpkg.Default().SetJavSampleImagesIfEmpty(context.Background(), item.ID, want[1:])
	if err != nil || !reflect.DeepEqual(stored, want) {
		t.Fatalf("existing images were replaced: %v, %v", stored, err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav/items/:id/sample-images/:index/:variant", getJavSampleImage)
	base := fmt.Sprintf("/jav/items/%d/sample-images/", item.ID)
	t.Run("refresh keeps stored images when both providers have cached misses", func(t *testing.T) {
		cache := &sampleImageMissCache{}
		scrape.SetCache(cache)
		t.Cleanup(func() { scrape.SetCache(nil) })
		router.POST("/jav/items/:id/sample-images", resolveJavSampleImages)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, strings.TrimSuffix(base, "/")+"?refresh=1", nil))
		if rec.Code != http.StatusNotFound || len(cache.keys) != 2 || !strings.Contains(cache.keys[0], ":jav:freejavbt:") || !strings.Contains(cache.keys[1], ":jav:jphoo:") {
			t.Fatalf("status=%d lookups=%v", rec.Code, cache.keys)
		}
		got, err := dbpkg.Default().GetJav(t.Context(), item.ID, nil)
		if err != nil || !reflect.DeepEqual(got.SampleImages, want) {
			t.Fatalf("expected original images, got=%v err=%v", got, err)
		}
	})
	for _, tc := range []struct {
		suffix string
		status int
	}{
		{"0/thumbnail", http.StatusOK},
		{"0/detail", http.StatusOK},
		{"1/thumbnail", http.StatusBadGateway},
		{"1/detail", http.StatusBadGateway},
		{"10/detail", http.StatusNotFound},
		{"-1/detail", http.StatusBadRequest},
		{"0/unknown", http.StatusBadRequest},
	} {
		t.Run(tc.suffix, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, base+tc.suffix, nil))
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.status)
			}
			if tc.status != http.StatusOK {
				return
			}
			if recorder.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(recorder.Body.Bytes(), plain.Bytes()) {
				t.Fatal("response is not the decoded image")
			}
			if recorder.Header().Get("Cache-Control") != "private, max-age=86400" {
				t.Fatal("missing browser cache header")
			}
		})
	}
}

type sampleImageTransportFunc func(*http.Request) (*http.Response, error)

func (f sampleImageTransportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSampleImageProxySetsSourceReferer(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}

	deps.database = database
	deps.bindDatabase(t)
	t.Cleanup(func() {

		if sqlDB, err := database.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	item := models.Jav{Code: "FNS-207", SampleImages: models.JavSampleImages{{
		ThumbnailURL: "https://www.javbus.com/pics/sample/cbmj_1.jpg",
		DetailURL:    "https://awsimgsrc.dmm.co.jp/pics_dig/digital/video/1fns00207/1fns00207jp-1.jpg",
	}}}
	if err := database.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	client := util.DefaultCachedHTTPClient()
	previousTransport := client.Transport
	t.Cleanup(func() { client.Transport = previousTransport })
	var requested []string
	client.Transport = sampleImageTransportFunc(func(req *http.Request) (*http.Response, error) {
		requested = append(requested, req.URL.String())
		wantReferer := "https://www.dmm.co.jp/"
		if req.URL.Hostname() == "www.javbus.com" {
			wantReferer = "https://www.javbus.com/"
		}
		if req.Header.Get("Referer") != wantReferer {
			t.Errorf("Referer = %q, want %q", req.Header.Get("Referer"), wantReferer)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/jpeg"}}, Body: io.NopCloser(bytes.NewReader(plain.Bytes())), Request: req}, nil
	})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav/items/:id/sample-images/:index/:variant", getJavSampleImage)
	for _, variant := range []string{"thumbnail", "detail"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/jav/items/%d/sample-images/0/%s", item.ID, variant), nil))
		if recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), plain.Bytes()) {
			t.Fatalf("%s did not return the image: status=%d", variant, recorder.Code)
		}
	}
	want := []string{item.SampleImages[0].ThumbnailURL, item.SampleImages[0].DetailURL}
	if !reflect.DeepEqual(requested, want) {
		t.Fatalf("requested = %v, want %v", requested, want)
	}
}
