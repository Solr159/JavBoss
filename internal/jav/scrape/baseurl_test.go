package scrape

import (
	"context"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"javboss/internal/util"
)

func TestConfigurableBaseURLProviders(t *testing.T) {
	want := map[Provider]string{
		ProviderJavBus:  "javbus_base_url",
		ProviderJavDB:   "javdb_base_url",
		ProviderJavMenu: "javmenu_base_url",
		ProviderJPHoo:   "jphoo_base_url",
	}
	providers := ConfigurableBaseURLProviders()
	if len(providers) != len(want) {
		t.Fatalf("providers = %v, want %d entries", providers, len(want))
	}
	for _, provider := range providers {
		if got := ProviderBaseURLConfigKey(provider); got != want[provider] {
			t.Fatalf("%s config key = %q, want %q", provider, got, want[provider])
		}
		if DefaultProviderBaseURL(provider) == "" {
			t.Fatalf("%s has no default base url", provider)
		}
	}
	for _, provider := range []Provider{ProviderJavDatabase, ProviderAvmoo, ProviderAvsox, ProviderJavModel, ProviderMinnanoAV, ProviderAVWiki, ProviderJavDBAPI, ProviderThePornDB, ProviderUser, ProviderManualScrape, ProviderUnknown} {
		if key := ProviderBaseURLConfigKey(provider); key != "" {
			t.Fatalf("%s config key = %q, want empty", provider, key)
		}
		if err := SetProviderBaseURL(provider, "https://mirror.test"); err != ErrUnsupportedProvider {
			t.Fatalf("%s SetProviderBaseURL error = %v", provider, err)
		}
		if _, err := NormalizeProviderBaseURL(provider, "https://mirror.test"); err == nil {
			t.Fatalf("%s accepted a custom base url", provider)
		}
	}
}

func TestNormalizeProviderBaseURL(t *testing.T) {
	got, err := NormalizeProviderBaseURL(ProviderJavBus, "  HTTPS://Mirror.JavBus.Test/ ")
	if err != nil || got != "https://mirror.javbus.test" {
		t.Fatalf("normalized = %q, err = %v", got, err)
	}
	if got, err := NormalizeProviderBaseURL(ProviderJavBus, "   "); err != nil || got != "" {
		t.Fatalf("blank normalized = %q, err = %v", got, err)
	}
	if _, err := NormalizeProviderBaseURL(ProviderJavBus, "https://mirror.javbus.test/genre"); err == nil {
		t.Fatal("path accepted")
	}
}

func TestSetProviderBaseURLAppliesAndResets(t *testing.T) {
	t.Cleanup(func() {
		_ = SetProviderBaseURL(ProviderJavBus, "")
		util.SetJavImageSources(nil)
	})
	if err := SetProviderBaseURL(ProviderJavBus, "https://mirror.javbus.test/"); err != nil {
		t.Fatalf("SetProviderBaseURL: %v", err)
	}
	if got := ProviderBaseURL(ProviderJavBus); got != "https://mirror.javbus.test" {
		t.Fatalf("ProviderBaseURL = %q", got)
	}
	var listed AvailabilityProvider
	for _, provider := range AvailabilityProviders() {
		if provider.ID == ProviderJavBus {
			listed = provider
		}
	}
	if listed.BaseURL != "https://mirror.javbus.test" || listed.Domain != "mirror.javbus.test" {
		t.Fatalf("listed provider = %+v", listed)
	}
	if listed.DefaultBaseURL != DefaultProviderBaseURL(ProviderJavBus) {
		t.Fatalf("listed default base url = %q", listed.DefaultBaseURL)
	}
	if err := SetProviderBaseURL(ProviderJavBus, ""); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := ProviderBaseURL(ProviderJavBus); got != "" {
		t.Fatalf("ProviderBaseURL after reset = %q", got)
	}
	if err := SetProviderBaseURL(ProviderJavBus, "https://mirror.javbus.test/genre"); err == nil {
		t.Fatal("invalid base url accepted")
	}
}

type lookupCacheWithReadHook struct {
	*memoryLookupCache
	onRead func()
}

func (c lookupCacheWithReadHook) Get(key string, now time.Time) ([]byte, bool, error) {
	c.onRead()
	return c.memoryLookupCache.Get(key, now)
}

func TestLookupCacheUsesOriginOfCapturedProvider(t *testing.T) {
	const (
		oldMirror = "https://old.javmenu.test"
		newMirror = "https://new.javmenu.test"
		code      = "SSIS-001"
	)
	provider := ProviderJavMenu
	oldProvider, err := newProvider(provider, &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "old.javmenu.test" {
			t.Errorf("lookup sent to %s, want %s", req.URL, oldMirror)
		}
		return mockJavMenuMovie(), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	oldProvider.(baseURLProvider).SetBaseURL(oldMirror)
	c := defaultMetadataClient
	c.providersMu.Lock()
	c.providers[provider] = oldProvider
	c.providersMu.Unlock()
	t.Cleanup(func() {
		_ = SetProviderBaseURL(provider, "")
		util.SetJavImageSources(nil)
	})

	cache := newMemoryLookupCache()
	oldCache := c.currentLookupCache()
	t.Cleanup(func() { SetCache(oldCache) })
	SetCache(lookupCacheWithReadHook{memoryLookupCache: cache, onRead: func() {
		// Switch after looking up the key and before the upstream request starts.
		if err := SetProviderBaseURL(provider, newMirror); err != nil {
			t.Fatal(err)
		}
		SetCache(cache)
	}})

	result, err := LookupJavByCode(context.Background(), code, provider)
	if err != nil || result == nil || result.Title != "Test movie" {
		t.Fatalf("lookup=%+v, err=%v", result, err)
	}
	if got := ProviderBaseURL(provider); got != newMirror {
		t.Fatalf("active provider origin = %q, want %q", got, newMirror)
	}
	oldKey := lookupCacheKey(provider, "lookup_jav", code, oldMirror)
	if got, ok, err := lookupCacheGet[JavInfo](c, oldKey); err != nil || !ok || got.Title != result.Title {
		t.Fatalf("old cache: profile=%+v, hit=%v, err=%v", got, ok, err)
	}
	newKey := lookupCacheKey(provider, "lookup_jav", code, newMirror)
	if _, ok, _ := lookupCacheGet[JavInfo](c, newKey); ok {
		t.Fatal("old lookup result was cached under the new origin")
	}
}

func TestChangingOriginInvalidatesOnlyThatProvidersAvailability(t *testing.T) {
	c := defaultMetadataClient
	InvalidateAvailabilityCache()
	t.Cleanup(InvalidateAvailabilityCache)
	t.Cleanup(func() {
		_ = SetProviderBaseURL(ProviderJavBus, "")
		util.SetJavImageSources(nil)
	})

	now := time.Now()
	other := AvailabilityResult{Provider: ProviderAVWiki, Status: "ok", CheckedAt: now}
	c.cacheAvailabilityResult(other, c.beginAvailabilityCheck(other.Provider))
	edited := AvailabilityResult{Provider: ProviderJavBus, Status: "ok", CheckedAt: now}
	c.cacheAvailabilityResult(edited, c.beginAvailabilityCheck(edited.Provider))
	pending := c.beginAvailabilityCheck(edited.Provider)

	if err := SetProviderBaseURL(edited.Provider, "https://mirror.javbus.test"); err != nil {
		t.Fatal(err)
	}
	c.cacheAvailabilityResult(edited, pending)
	if got := c.cachedAvailabilityResult(edited.Provider); got != nil {
		t.Fatalf("edited provider kept a stale result: %+v", got)
	}
	if got := c.cachedAvailabilityResult(other.Provider); got == nil || *got != other {
		t.Fatalf("other provider lost its result: %+v", got)
	}
}

func TestApplyProviderBaseURLConfig(t *testing.T) {
	t.Cleanup(func() {
		_ = SetProviderBaseURL(ProviderJavMenu, "")
		_ = SetProviderBaseURL(ProviderJPHoo, "")
		util.SetJavImageSources(nil)
	})
	cfg := map[string]string{
		"javmenu_base_url": "https://mirror.javmenu.test",
		"javbus_base_url":  "http://mirror.javbus.test:8080",
		"jphoo_base_url":   "https://mirror.jphoo.test",
	}
	fixed := map[Provider]string{
		ProviderJavDatabase: "www.javdatabase.com",
		ProviderAvmoo:       "avmoo.shop",
		ProviderAvsox:       "avsox.shop",
		ProviderJavModel:    "javmodel.com",
		ProviderMinnanoAV:   "www.minnano-av.com",
		ProviderAVWiki:      "av-wiki.net",
	}
	for provider := range fixed {
		cfg[provider.String()+"_base_url"] = "https://mirror." + provider.String() + ".test"
	}
	ApplyProviderBaseURLConfig(cfg)
	for _, provider := range AvailabilityProviders() {
		if domain, ok := fixed[provider.ID]; ok {
			if provider.Configurable || provider.BaseURL != "" || provider.DefaultBaseURL != "" || provider.Domain != domain {
				t.Fatalf("removed provider accepted persisted override: %+v", provider)
			}
		}
	}

	if got := ProviderBaseURL(ProviderJavMenu); got != "https://mirror.javmenu.test" {
		t.Fatalf("javmenu base url = %q", got)
	}
	if got := ProviderBaseURL(ProviderJPHoo); got != "https://mirror.jphoo.test" {
		t.Fatalf("jphoo base url = %q", got)
	}
	if got := ProviderBaseURL(ProviderAvmoo); got != "" {
		t.Fatalf("avmoo base url = %q", got)
	}
	if got := ProviderBaseURL(ProviderJavBus); got != "" {
		t.Fatalf("javbus base url = %q, want default", got)
	}
}

func TestCheckAvailabilityUsesConfiguredBaseURL(t *testing.T) {
	const mirror = "https://mirror.javmenu.test"
	c := defaultMetadataClient
	originalFactory := c.availabilityFactory
	t.Cleanup(func() {
		c.availabilityFactory = originalFactory
		_ = SetProviderBaseURL(ProviderJavMenu, "")
		util.SetJavImageSources(nil)
		InvalidateAvailabilityCache()
	})

	requests := 0
	c.availabilityFactory = func(provider Provider, client *http.Client) (any, error) {
		client.Transport = testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests++
			if req.URL.Scheme != "https" || req.URL.Host != "mirror.javmenu.test" || req.URL.Path != "/SSIS-001" {
				t.Errorf("unexpected availability request: %s", req.URL)
			}
			return mockJavMenuMovie(), nil
		})
		return newProvider(provider, client)
	}

	if err := SetProviderBaseURL(ProviderJavMenu, mirror); err != nil {
		t.Fatalf("SetProviderBaseURL: %v", err)
	}
	result, err := CheckAvailability(context.Background(), ProviderJavMenu)
	if err != nil {
		t.Fatalf("CheckAvailability: %v", err)
	}
	if result.Status != "ok" {
		t.Fatalf("status = %q, want ok (requests=%d)", result.Status, requests)
	}
	if requests != 1 {
		t.Fatal("availability check did not reach the configured origin")
	}
}

func mockJavMenuMovie() *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`<h1>Test movie</h1><div class="card rounded"><div class="card-body">影片資料</div></div>`))}
}

func TestJPHooAvailabilityUsesConfiguredOriginForBothLocales(t *testing.T) {
	const mirror = "https://mirror.jphoo.test"
	c := NewMetadataClient(nil, nil)
	implementation, err := c.providerFor(ProviderJPHoo)
	if err != nil {
		t.Fatal(err)
	}
	defaultKey := providerLookupCacheKey(ProviderJPHoo, implementation, "lookup_jav", "SSIS-001")
	implementation.(baseURLProvider).SetBaseURL(mirror)
	if key := providerLookupCacheKey(ProviderJPHoo, implementation, "lookup_jav", "SSIS-001"); key == defaultKey || !strings.HasSuffix(key, ":"+mirror) {
		t.Fatalf("configured origin must have a separate cache key: %s", key)
	}
	var paths []string
	c.availabilityFactory = func(provider Provider, client *http.Client) (any, error) {
		client.Transport = testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			paths = append(paths, req.URL.Path)
			if req.URL.Scheme+"://"+req.URL.Host != mirror {
				t.Errorf("unexpected availability origin: %s", req.URL)
			}
			body := `<main><form action="/zh-TW/basic-search"><input name="q"></form><a href="/zh-TW/works/123"><strong>SSIS-001</strong></a></main>`
			if req.URL.Path != "/zh-TW/basic-search" {
				file := "jphoo/testdata/movie.html"
				if req.URL.Path == "/en/works/123" {
					file = "jphoo/testdata/movie-en.html"
				}
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				body = strings.ReplaceAll(string(data), "MUM-047", "SSIS-001")
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		return newProvider(provider, client)
	}
	result, err := c.CheckAvailability(t.Context(), ProviderJPHoo)
	if err != nil || result.Status != "ok" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if !reflect.DeepEqual(paths, []string{"/zh-TW/basic-search", "/zh-TW/works/123", "/en/works/123"}) {
		t.Fatalf("paths=%v", paths)
	}
}
