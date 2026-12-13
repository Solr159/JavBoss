package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	dbpkg "javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
)

func TestCreateJavEditOptionsReturnsPersistentIDs(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	deps.database = database
	deps.bindDatabase(t)
	t.Cleanup(func() {

		if sqlDB, dbErr := database.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/jav/idols", createJavIdol)
	router.POST("/jav/tags/scraped", createJavScrapedTag)
	router.GET("/jav/tags", listJavTags)
	requestJSON := func(method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, request)
		return recorder
	}

	idolResponse := requestJSON(http.MethodPost, "/jav/idols", `{"name":"即時建立女优"}`)
	if idolResponse.Code != http.StatusCreated {
		t.Fatalf("create idol status = %d body=%s", idolResponse.Code, idolResponse.Body.String())
	}
	var idol dbpkg.JavIdolSummary
	if err := json.Unmarshal(idolResponse.Body.Bytes(), &idol); err != nil {
		t.Fatalf("decode idol response: %v", err)
	}
	if idol.ID <= 0 || idol.Name != "即時建立女优" {
		t.Fatalf("created idol = %#v", idol)
	}

	duplicateResponse := requestJSON(http.MethodPost, "/jav/idols", `{"name":"即時建立女优"}`)
	var duplicate dbpkg.JavIdolSummary
	if err := json.Unmarshal(duplicateResponse.Body.Bytes(), &duplicate); err != nil {
		t.Fatalf("decode duplicate idol response: %v", err)
	}
	if duplicateResponse.Code != http.StatusCreated || duplicate.ID != idol.ID {
		t.Fatalf("duplicate idol = %#v status=%d, want id %d", duplicate, duplicateResponse.Code, idol.ID)
	}

	tagResponse := requestJSON(http.MethodPost, "/jav/tags/scraped", `{"name":"无码"}`)
	if tagResponse.Code != http.StatusCreated {
		t.Fatalf("create scraped tag status = %d body=%s", tagResponse.Code, tagResponse.Body.String())
	}
	var tag dbpkg.JavTagCount
	if err := json.Unmarshal(tagResponse.Body.Bytes(), &tag); err != nil {
		t.Fatalf("decode scraped tag response: %v", err)
	}
	if tag.ID <= 0 || tag.Name != "無碼" || tag.Provider != int(scrape.ProviderManualScrape) {
		t.Fatalf("created scraped tag = %#v", tag)
	}

	listResponse := requestJSON(http.MethodGet, "/jav/tags", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list tags status = %d body=%s", listResponse.Code, listResponse.Body.String())
	}
	var tags []dbpkg.JavTagCount
	if err := json.Unmarshal(listResponse.Body.Bytes(), &tags); err != nil {
		t.Fatalf("decode tags response: %v", err)
	}
	if len(tags) != 1 || tags[0].ID != tag.ID || tags[0].Count != 0 {
		t.Fatalf("listed tags = %#v, want zero-count created tag %#v", tags, tag)
	}
}

func acceptJavSampleImageURL(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestLookupJavSampleImagesByProviderFallsBackFromJavMenuToJavBus(t *testing.T) {
	var calls []scrape.Provider
	images, err := lookupJavSampleImagesByProvider(context.Background(), &models.Jav{Code: "IPX-228"}, false, func(_ context.Context, code string, provider scrape.Provider) (*scrape.JavInfo, error) {
		if code != "IPX-228" {
			t.Fatalf("unexpected code: %q", code)
		}
		calls = append(calls, provider)
		switch provider {
		case scrape.ProviderJavMenu:
			return &scrape.JavInfo{Code: code, Provider: provider}, nil
		case scrape.ProviderJavBus:
			return &scrape.JavInfo{
				Code:     code,
				Provider: provider,
				SampleImages: []scrape.SampleImage{
					{
						ThumbnailURL: "https://example.com/thumb.jpg",
						DetailURL:    "https://example.com/detail.jpg",
					},
				},
			}, nil
		default:
			t.Fatalf("unexpected provider: %s", provider.String())
			return nil, nil
		}
	}, acceptJavSampleImageURL)
	if err != nil {
		t.Fatalf("lookup sample images: %v", err)
	}
	if !reflect.DeepEqual(calls, []scrape.Provider{scrape.ProviderJavMenu, scrape.ProviderJavBus}) {
		t.Fatalf("provider calls = %#v", calls)
	}
	want := models.JavSampleImages{
		{
			ThumbnailURL: "https://example.com/thumb.jpg",
			DetailURL:    "https://example.com/detail.jpg",
		},
	}
	if !reflect.DeepEqual(images, want) {
		t.Fatalf("sample images = %#v, want %#v", images, want)
	}
}

func TestLookupJavSampleImagesByProviderStopsAfterJavMenuSuccess(t *testing.T) {
	var calls []scrape.Provider
	images, err := lookupJavSampleImagesByProvider(context.Background(), &models.Jav{Code: "IPX-228"}, false, func(_ context.Context, _ string, provider scrape.Provider) (*scrape.JavInfo, error) {
		calls = append(calls, provider)
		if provider != scrape.ProviderJavMenu {
			return nil, errors.New("JavBus must not be called after JavMenu succeeds")
		}
		return &scrape.JavInfo{
			SampleImages: []scrape.SampleImage{
				{ThumbnailURL: "thumbnail", DetailURL: "detail"},
			},
		}, nil
	}, acceptJavSampleImageURL)
	if err != nil {
		t.Fatalf("lookup sample images: %v", err)
	}
	if len(images) != 1 {
		t.Fatalf("sample image count = %d, want 1", len(images))
	}
	if !reflect.DeepEqual(calls, []scrape.Provider{scrape.ProviderJavMenu}) {
		t.Fatalf("provider calls = %#v", calls)
	}
}

func TestRefreshJavSampleImagesSkipsCurrentList(t *testing.T) {
	const oldURL = "https://example.org/old.jpg"
	const newURL = "https://example.org/new.jpg"
	item := &models.Jav{Code: "IPX-228", SampleImages: models.JavSampleImages{{ThumbnailURL: oldURL, DetailURL: oldURL}}}
	for _, alternate := range []scrape.Provider{scrape.ProviderJavMenu, scrape.ProviderJavBus, scrape.ProviderUnknown} {
		t.Run(alternate.String(), func(t *testing.T) {
			lookup := func(_ context.Context, _ string, provider scrape.Provider) (*scrape.JavInfo, error) {
				url := oldURL
				if provider == alternate {
					url = newURL
				}
				return &scrape.JavInfo{SampleImages: []scrape.SampleImage{{DetailURL: url}}}, nil
			}
			images, err := lookupJavSampleImagesByProvider(t.Context(), item, true, lookup, acceptJavSampleImageURL)
			if err != nil {
				t.Fatal(err)
			}
			if alternate == scrape.ProviderUnknown {
				if len(images) != 0 {
					t.Fatalf("returned current images: %v", images)
				}
			} else if len(images) != 1 || images[0].DetailURL != newURL {
				t.Fatalf("expected alternate images, got %v", images)
			}
		})
	}
}

func TestLookupFC2SampleImagesPrefersFreeJavBT(t *testing.T) {
	timeout := errors.New("timeout")
	for _, tc := range []struct {
		name, code               string
		lookupErr, wantErr       error
		empty, invalid, fallback bool
		wantImages               int
	}{
		{name: "JPHoo fallback", code: "FC2-PPV-0012345", fallback: true, wantImages: 1},
		{name: "standard", code: " fc2-ppv-0012345 ", wantImages: 1},
		{name: "compact", code: "FC2PPV0012345", wantImages: 1},
		{name: "underscores", code: "FC2_PPV_0012345", wantImages: 1},
		{name: "not found", code: "FC2-PPV-0012345", lookupErr: scrape.ErrNotFound},
		{name: "failed", code: "FC2-PPV-0012345", lookupErr: timeout, wantErr: timeout},
		{name: "empty", code: "FC2-PPV-0012345", empty: true},
		{name: "invalid image", code: "FC2-PPV-0012345", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []scrape.Provider
			images, err := lookupJavSampleImagesByProvider(t.Context(), &models.Jav{Code: tc.code}, false, func(_ context.Context, code string, provider scrape.Provider) (*scrape.JavInfo, error) {
				calls = append(calls, provider)
				if code != "FC2-PPV-0012345" {
					t.Fatalf("unexpected lookup: %s %q", provider, code)
				}
				if tc.fallback && provider == scrape.ProviderFreeJavBT {
					return nil, scrape.ErrNotFound
				}
				if tc.lookupErr != nil {
					return nil, tc.lookupErr
				}
				if tc.empty {
					return &scrape.JavInfo{}, nil
				}
				return &scrape.JavInfo{SampleImages: []scrape.SampleImage{{DetailURL: "sample.jpg"}}}, nil
			}, func(context.Context, string) (bool, error) {
				return !tc.invalid, nil
			})
			wantCalls := []scrape.Provider{scrape.ProviderFreeJavBT}
			if tc.fallback || tc.wantImages == 0 {
				wantCalls = append(wantCalls, scrape.ProviderJPHoo)
			}
			if !reflect.DeepEqual(calls, wantCalls) || !errors.Is(err, tc.wantErr) || len(images) != tc.wantImages {
				t.Fatalf("calls = %v, images = %v, err = %v", calls, images, err)
			}
		})
	}
}

func TestLookupJavSampleImagesByProviderPreservesTemporaryErrors(t *testing.T) {
	temporaryErr := errors.New("network timeout")
	images, err := lookupJavSampleImagesByProvider(context.Background(), &models.Jav{Code: "IPX-228"}, false, func(_ context.Context, _ string, provider scrape.Provider) (*scrape.JavInfo, error) {
		switch provider {
		case scrape.ProviderJavMenu:
			return nil, temporaryErr
		case scrape.ProviderJavBus:
			return nil, scrape.ErrNotFound
		default:
			t.Fatalf("unexpected provider: %s", provider.String())
			return nil, nil
		}
	}, acceptJavSampleImageURL)
	if len(images) != 0 {
		t.Fatalf("sample image count = %d, want 0", len(images))
	}
	if !errors.Is(err, temporaryErr) {
		t.Fatalf("lookup error = %v, want network timeout", err)
	}
}

func TestLookupJavSampleImagesByProviderTreatsConfirmedMissAsNotFound(t *testing.T) {
	images, err := lookupJavSampleImagesByProvider(context.Background(), &models.Jav{Code: "IPX-228"}, false, func(_ context.Context, _ string, _ scrape.Provider) (*scrape.JavInfo, error) {
		return nil, scrape.ErrNotFound
	}, acceptJavSampleImageURL)
	if err != nil {
		t.Fatalf("confirmed miss returned error: %v", err)
	}
	if len(images) != 0 {
		t.Fatalf("sample image count = %d, want 0", len(images))
	}
}

func TestLookupJavSampleImagesByProviderValidatesLastDetailURLAndFallsBack(t *testing.T) {
	var calls []scrape.Provider
	var validated []string
	images, err := lookupJavSampleImagesByProvider(
		context.Background(),
		&models.Jav{Code: "IPX-228"},
		false,
		func(_ context.Context, _ string, provider scrape.Provider) (*scrape.JavInfo, error) {
			calls = append(calls, provider)
			return &scrape.JavInfo{SampleImages: []scrape.SampleImage{
				{ThumbnailURL: "thumb-1", DetailURL: provider.String() + "-detail-1"},
				{ThumbnailURL: "thumb-2", DetailURL: provider.String() + "-detail-10"},
			}}, nil
		},
		func(_ context.Context, detailURL string) (bool, error) {
			validated = append(validated, detailURL)
			return strings.HasPrefix(detailURL, "javbus-"), nil
		},
	)
	if err != nil {
		t.Fatalf("lookup sample images: %v", err)
	}
	if !reflect.DeepEqual(calls, []scrape.Provider{scrape.ProviderJavMenu, scrape.ProviderJavBus}) {
		t.Fatalf("provider calls = %#v", calls)
	}
	if !reflect.DeepEqual(validated, []string{"javmenu-detail-10", "javbus-detail-10"}) {
		t.Fatalf("validated URLs = %#v", validated)
	}
	if len(images) != 2 || images[1].DetailURL != "javbus-detail-10" {
		t.Fatalf("sample images = %#v", images)
	}
}

func TestValidateJavSampleImageDetailURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/valid.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00})
		case "/invalid.jpg":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("not an image"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "valid image", url: server.URL + "/valid.jpg", want: true},
		{name: "HTML response", url: server.URL + "/invalid.jpg", want: false},
		{name: "missing image", url: server.URL + "/missing.jpg", want: false},
		{name: "invalid URL", url: "javascript:alert(1)", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := validateJavSampleImageDetailURL(context.Background(), test.url)
			if err != nil {
				t.Fatalf("validate detail URL: %v", err)
			}
			if got != test.want {
				t.Fatalf("valid = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGetJavItemDetail(t *testing.T) {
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
	studio := models.JavStudio{ID: 2, Name: "Detail studio"}
	if err := database.Create(&studio).Error; err != nil {
		t.Fatal(err)
	}
	item := models.Jav{ID: 1, Code: "ABC-001", Title: "Detail title", StudioID: &studio.ID}
	if err := database.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/jav/items/:id", getJavItem)
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"1", http.StatusOK}, {"99", http.StatusNotFound}, {"invalid", http.StatusBadRequest}, {"0", http.StatusBadRequest}, {"-1", http.StatusBadRequest},
	} {
		t.Run(tc.id, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/jav/items/"+tc.id, nil))
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if tc.status == http.StatusOK {
				var loaded models.Jav
				if err := json.Unmarshal(response.Body.Bytes(), &loaded); err != nil {
					t.Fatal(err)
				}
				if loaded.ID != item.ID || loaded.Code != item.Code || loaded.Title != item.Title || loaded.Studio == nil || loaded.Studio.Name != studio.Name {
					t.Fatalf("unexpected detail: %+v", loaded)
				}
			}
		})
	}
}
