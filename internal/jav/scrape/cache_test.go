package scrape

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"javboss/internal/jav/scrape/javdatabase"
)

func TestLookupJavByCodeUsesCache(t *testing.T) {
	cache := newMemoryLookupCache()

	provider := &countingLookupProvider{
		javInfo: &JavInfo{Code: "ABC-001", Title: "Cached Title", Provider: ProviderJavBus},
	}
	client := NewMetadataClient(map[Provider]any{ProviderJavBus: provider}, cache)

	first, err := client.LookupJavByCode(context.Background(), "abc-001", ProviderJavBus)
	if err != nil {
		t.Fatalf("first lookup: %v", err)
	}
	second, err := client.LookupJavByCode(context.Background(), "ABC-001", ProviderJavBus)
	if err != nil {
		t.Fatalf("second lookup: %v", err)
	}
	if provider.javCalls != 1 {
		t.Fatalf("unexpected provider calls: got %d want 1", provider.javCalls)
	}
	if first == nil || second == nil || second.Title != first.Title {
		t.Fatalf("unexpected cached result: first=%#v second=%#v", first, second)
	}
}

func TestLookupJavByCodeCachesNotFound(t *testing.T) {
	cache := newMemoryLookupCache()

	provider := &countingLookupProvider{err: ErrNotFound}
	client := NewMetadataClient(map[Provider]any{ProviderJavBus: provider}, cache)

	for i := 0; i < 2; i++ {
		_, err := client.LookupJavByCode(context.Background(), "MISS-001", ProviderJavBus)
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("lookup %d err=%v want ErrNotFound", i, err)
		}
	}
	if provider.javCalls != 1 {
		t.Fatalf("unexpected provider calls: got %d want 1", provider.javCalls)
	}
}

func TestLookupJavByCodeDoesNotCacheTemporaryErrors(t *testing.T) {
	cache := newMemoryLookupCache()

	provider := &countingLookupProvider{err: errors.New("temporary")}
	client := NewMetadataClient(map[Provider]any{ProviderJavBus: provider}, cache)

	for i := 0; i < 2; i++ {
		_, err := client.LookupJavByCode(context.Background(), "TMP-001", ProviderJavBus)
		if err == nil {
			t.Fatalf("lookup %d expected error", i)
		}
	}
	if provider.javCalls != 2 {
		t.Fatalf("unexpected provider calls: got %d want 2", provider.javCalls)
	}
}

type actressNameLookupFunc func(context.Context, string) (*ActressInfo, error)

func (f actressNameLookupFunc) LookupActressByName(ctx context.Context, name string) (*ActressInfo, error) {
	return f(ctx, name)
}

func TestAVWikiActressLookupCache(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       error
		wantCalls int
	}{
		{"profile", nil, 1},
		{"missing actress", ErrNotFound, 1},
		{"unavailable API", errors.New("avwiki: http 403"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			provider := actressNameLookupFunc(func(_ context.Context, name string) (*ActressInfo, error) {
				calls++
				if tc.err != nil {
					return nil, tc.err
				}
				return &ActressInfo{JapaneseName: name, HeightCM: 160, ProfileURL: "https://av-wiki.net/av-actress/test/"}, nil
			})
			client := NewMetadataClient(map[Provider]any{ProviderAVWiki: provider}, newMemoryLookupCache())
			for range 2 {
				info, err := client.LookupActressByJapaneseName(context.Background(), "女優名", ProviderAVWiki)
				if tc.err == nil {
					if err != nil || info == nil || info.HeightCM != 160 || info.JapaneseName != "女優名" {
						t.Fatalf("info=%+v error=%v", info, err)
					}
				} else if !errors.Is(err, tc.err) {
					t.Fatalf("error=%v, want %v", err, tc.err)
				}
			}
			if calls != tc.wantCalls {
				t.Fatalf("calls=%d, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestLookupCacheKeyVersionIsProviderSpecific(t *testing.T) {
	cases := []struct {
		name     string
		provider Provider
		method   string
		input    string
		want     string
	}{
		{
			name:     "jphoo original actors invalidate localized cache",
			provider: ProviderJPHoo,
			method:   "lookup_jav",
			input:    "ipx-228",
			want:     "v3:jav:jphoo:lookup_jav:IPX-228",
		},
		{
			name:     "javbus lookup jav uses provider version",
			provider: ProviderJavBus,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v8:jav:javbus:lookup_jav:ABC-001",
		},
		{
			name:     "javdatabase lookup jav uses provider version",
			provider: ProviderJavDatabase,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v4:jav:javdatabase:lookup_jav:ABC-001",
		},
		{
			name:     "javdb lookup jav uses provider version",
			provider: ProviderJavDB,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v4:jav:javdb:lookup_jav:ABC-001",
		},
		{
			name:     "javdb-api excludes cached localized titles",
			provider: ProviderJavDBAPI,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v6:jav:javdb-api:lookup_jav:ABC-001",
		},
		{
			name:     "javdb-api studio link uses strict number version",
			provider: ProviderJavDBAPI,
			method:   "lookup_studio_url",
			input:    "053026_001",
			want:     "v2:jav:javdb-api:lookup_studio_url:053026_001",
		},
		{
			name:     "javdb-api series link uses strict number version",
			provider: ProviderJavDBAPI,
			method:   "lookup_series_url",
			input:    "053026_001",
			want:     "v2:jav:javdb-api:lookup_series_url:053026_001",
		},
		{
			name:     "javdb-api actress link uses strict number version",
			provider: ProviderJavDBAPI,
			method:   "lookup_actress_url_code_name",
			input:    "053026_001|Actress",
			want:     "v2:jav:javdb-api:lookup_actress_url_code_name:053026_001|Actress",
		},
		{
			name:     "avmoo lookup jav uses provider version",
			provider: ProviderAvmoo,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v7:jav:avmoo:lookup_jav:ABC-001",
		},
		{
			name:     "avsox lookup jav uses provider version",
			provider: ProviderAvsox,
			method:   "lookup_jav",
			input:    "030919_047",
			want:     "v4:jav:avsox:lookup_jav:030919_047",
		},
		{
			name:     "javmenu lookup jav uses provider version",
			provider: ProviderJavMenu,
			method:   "lookup_jav",
			input:    "abc-001",
			want:     "v5:jav:javmenu:lookup_jav:ABC-001",
		},
		{
			name:     "javdb actress url uses fallback version",
			provider: ProviderJavDB,
			method:   "lookup_actress_url_code_name",
			input:    "HEYZO-1867|美月アンジェリア",
			want:     "v3:jav:javdb:lookup_actress_url_code_name:HEYZO-1867|美月アンジェリア",
		},
		{
			name:     "javdatabase actress lookup uses fixed parser version",
			provider: ProviderJavDatabase,
			method:   "lookup_actress_code",
			input:    "ipx-228",
			want:     "v2:jav:javdatabase:lookup_actress_code:IPX-228",
		},
		{
			name:     "minnanoav actress name lookup uses qualified result parser version",
			provider: ProviderMinnanoAV,
			method:   "lookup_actress_name",
			input:    "倉沢裕美",
			want:     "v4:jav:minnanoav:lookup_actress_name:倉沢裕美",
		},
		{
			name:     "avwiki actress lookup uses normalized roman name version",
			provider: ProviderAVWiki,
			method:   "lookup_actress_name",
			input:    "九井スナオ",
			want:     "v5:jav:avwiki:lookup_actress_name:九井スナオ",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := lookupCacheKey(tc.provider, tc.method, tc.input); got != tc.want {
				t.Fatalf("lookupCacheKey() = %q, want %q", got, tc.want)
			}
		})
	}
}

type memoryLookupCache struct {
	items map[string]memoryLookupCacheItem
}

type memoryLookupCacheItem struct {
	value     []byte
	expiresAt time.Time
}

func newMemoryLookupCache() *memoryLookupCache {
	return &memoryLookupCache{items: map[string]memoryLookupCacheItem{}}
}

func (m *memoryLookupCache) Get(key string, now time.Time) ([]byte, bool, error) {
	item, ok := m.items[key]
	if !ok || !item.expiresAt.After(now) {
		return nil, false, nil
	}
	return item.value, true, nil
}

func (m *memoryLookupCache) Set(key string, value []byte, expiresAt time.Time) error {
	m.items[key] = memoryLookupCacheItem{value: append([]byte(nil), value...), expiresAt: expiresAt}
	return nil
}

type countingLookupProvider struct {
	javInfo    *JavInfo
	actress    *ActressInfo
	profileURL string
	seriesURL  string
	studioURL  string
	err        error

	javCalls int
}

func (p *countingLookupProvider) LookupJavByCode(_ context.Context, _ string, _ ...int64) (*JavInfo, error) {
	p.javCalls++
	return p.javInfo, p.err
}

func TestLookupJavReleaseDateCacheIsolation(t *testing.T) {
	const day = int64(1704067200)
	provider := &countingLookupProvider{}
	client := NewMetadataClient(map[Provider]any{ProviderJPHoo: provider}, newMemoryLookupCache())
	for _, tc := range []struct {
		name   string
		dates  []int64
		remote int64
		want   int64
		calls  int
	}{
		{"ordinary lookup", nil, day, day, 1},
		{"outside window", []int64{day + 11*86400}, day, 0, 2},
		{"missing date", []int64{day + 12*86400}, 0, 0, 3},
		{"matching day", []int64{day + 13*86400}, day + 13*86400, day + 13*86400, 4},
		{"same UTC day cached", []int64{day + 14*86400 - 1}, 0, day + 13*86400, 4},
		{"dated miss cached", []int64{day + 11*86400}, day + 86400, 0, 4},
		{"ordinary hit unchanged", nil, 0, day, 4},
		{"explicit unknown", []int64{0}, day, 0, 4},
		{"invalid date", []int64{-1}, day, 0, 4},
		{"ambiguous input", []int64{day, day + 86400}, day, 0, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider.javInfo = &JavInfo{Code: "ABC-001", ReleaseUnix: tc.remote}
			got, err := client.LookupJavByCode(t.Context(), "ABC-001", ProviderJPHoo, tc.dates...)
			if tc.want == 0 {
				if !errors.Is(err, ErrNotFound) || got != nil {
					t.Fatalf("unexpected result %+v err=%v", got, err)
				}
			} else if err != nil || got == nil || got.ReleaseUnix != tc.want {
				t.Fatalf("result=%+v err=%v want=%d", got, err, tc.want)
			}
			if provider.javCalls != tc.calls {
				t.Fatalf("calls=%d want=%d", provider.javCalls, tc.calls)
			}
		})
	}
}

func TestLookupJavReleaseDateReusesOnlyMatchingCodeCache(t *testing.T) {
	const day = int64(1704067200)
	for _, tc := range []struct {
		name      string
		cachedDay int64
		negative  bool
		expired   bool
		reuse     bool
	}{
		{name: "same UTC day", cachedDay: day + 86399, reuse: true},
		{name: "ten days early", cachedDay: day - 10*86400, reuse: true},
		{name: "ten days late", cachedDay: day + 10*86400 + 86399, reuse: true},
		{name: "outside window", cachedDay: day - 10*86400 - 1},
		{name: "unknown release date"},
		{name: "ordinary not found", negative: true},
		{name: "expired matching hit", cachedDay: day, expired: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newMemoryLookupCache()
			provider := &countingLookupProvider{javInfo: &JavInfo{Code: "ABC-001", ReleaseUnix: day, Title: "Fresh"}}
			client := NewMetadataClient(map[Provider]any{ProviderJavBus: provider}, cache)
			key := lookupCacheKey(ProviderJavBus, "lookup_jav", "ABC-001")
			if tc.negative {
				lookupCacheSetNotFound(client, key)
			} else {
				lookupCacheSetHit(client, key, &JavInfo{Code: "ABC-001", ReleaseUnix: tc.cachedDay, Title: "Cached"})
			}
			if tc.expired {
				item := cache.items[key]
				item.expiresAt = time.Now().Add(-time.Minute)
				cache.items[key] = item
			}
			original := cache.items[key]
			wantTitle, wantCalls := "Fresh", 1
			if tc.reuse {
				wantTitle, wantCalls = "Cached", 0
			}
			for i := 0; i < 2; i++ {
				got, err := client.LookupJavByCode(t.Context(), "abc-001", ProviderJavBus, day)
				if err != nil || got == nil || got.Title != wantTitle || provider.javCalls != wantCalls {
					t.Fatalf("lookup %d: got=%+v err=%v calls=%d", i, got, err, provider.javCalls)
				}
			}
			if got := cache.items[key]; got.expiresAt != original.expiresAt || string(got.value) != string(original.value) {
				t.Fatal("dated lookup changed the ordinary cache entry")
			}
			if tc.reuse && len(cache.items) != 1 {
				t.Fatal("reusing an ordinary hit should not create a new cache entry")
			}
		})
	}
}

func TestLookupJavReleaseDateCacheTakesPriority(t *testing.T) {
	const day = int64(1704067200)
	provider := &countingLookupProvider{}
	client := NewMetadataClient(map[Provider]any{ProviderJPHoo: provider}, newMemoryLookupCache())
	for _, code := range []string{"HIT-001", "MISS-001"} {
		key := lookupCacheKey(ProviderJPHoo, "lookup_jav", code)
		datedKey := "release:v2:2024-01-01:" + key
		lookupCacheSetHit(client, key, &JavInfo{Code: code, ReleaseUnix: day, Title: "Ordinary"})
		if code == "HIT-001" {
			lookupCacheSetHit(client, datedKey, &JavInfo{Code: code, ReleaseUnix: day, Title: "Dated"})
		} else {
			lookupCacheSetNotFound(client, datedKey)
		}
		got, err := client.LookupJavByCode(t.Context(), code, ProviderJPHoo, day)
		if code == "HIT-001" {
			if err != nil || got == nil || got.Title != "Dated" {
				t.Fatalf("expected dated hit, got=%+v err=%v", got, err)
			}
		} else if !errors.Is(err, ErrNotFound) || got != nil {
			t.Fatalf("expected dated miss, got=%+v err=%v", got, err)
		}
	}
	if provider.javCalls != 0 {
		t.Fatalf("unexpected provider calls: %d", provider.javCalls)
	}
}

func TestDatedLookupIgnoresLegacyMiss(t *testing.T) {
	const day = int64(1704067200)
	provider := &countingLookupProvider{javInfo: &JavInfo{Code: "ABC-001", ReleaseUnix: day + 86400}}
	client := NewMetadataClient(map[Provider]any{ProviderJavBus: provider}, newMemoryLookupCache())
	lookupCacheSetNotFound(client, "release:2024-01-01:"+lookupCacheKey(ProviderJavBus, "lookup_jav", "ABC-001"))
	for range 2 {
		got, err := client.LookupJavByCode(t.Context(), "ABC-001", ProviderJavBus, day)
		if err != nil || got == nil || got.ReleaseUnix != day+86400 || provider.javCalls != 1 {
			t.Fatalf("got=%+v calls=%d err=%v", got, provider.javCalls, err)
		}
	}
}

func TestDatedLookupChecksOtherEditionsAfterInexactCodeHit(t *testing.T) {
	const day = int64(1704067200)
	provider := &countingLookupProvider{javInfo: &JavInfo{Code: "ABC-001", ReleaseUnix: day}}
	client := NewMetadataClient(map[Provider]any{ProviderJPHoo: provider}, newMemoryLookupCache())
	lookupCacheSetHit(client, lookupCacheKey(ProviderJPHoo, "lookup_jav", "ABC-001"), &JavInfo{Code: "ABC-001", ReleaseUnix: day - 86400})
	got, err := client.LookupJavByCode(t.Context(), "ABC-001", ProviderJPHoo, day)
	if err != nil || got == nil || got.ReleaseUnix != day || provider.javCalls != 1 {
		t.Fatalf("got=%+v calls=%d err=%v", got, provider.javCalls, err)
	}
}

func TestRefreshMovieBypassesCachedLookupsAndUpdatesCache(t *testing.T) {
	const day int64 = 1704067200
	for _, tc := range []struct {
		name             string
		seedDates, dates []int64
		miss             bool
	}{
		{"dated hit", []int64{day}, []int64{day}, false},
		{"code-only fallback", nil, []int64{day}, false},
		{"undated hit", nil, nil, false},
		{"dated miss", []int64{day}, []int64{day}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &countingLookupProvider{javInfo: &JavInfo{Code: "ABC-001", ReleaseUnix: day}}
			if tc.miss {
				p.javInfo = nil
				p.err = ErrNotFound
			}
			client := NewMetadataClient(map[Provider]any{ProviderJavBus: p}, newMemoryLookupCache())
			lookup := func(ctx context.Context, dates []int64) *JavInfo {
				info, err := client.LookupJavByCode(ctx, "ABC-001", ProviderJavBus, dates...)
				if err != nil && !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
				return info
			}
			lookup(t.Context(), tc.seedDates)
			p.err = nil
			p.javInfo = &JavInfo{Code: "ABC-001", ReleaseUnix: day, Series: "Updated"}
			if got := lookup(t.Context(), tc.dates); p.javCalls != 1 || (got == nil) != tc.miss || got != nil && got.Series != "" {
				t.Fatalf("ordinary scan did not reuse cache: %+v calls=%d", got, p.javCalls)
			}
			for _, ctx := range []context.Context{RefreshMovie(t.Context()), t.Context()} {
				if got := lookup(ctx, tc.dates); got == nil || got.Series != "Updated" || p.javCalls != 2 {
					t.Fatalf("refresh: %+v calls=%d", got, p.javCalls)
				}
			}
		})
	}
}

func TestJavDatabaseMultipleActressesCachedAsNotFound(t *testing.T) {
	calls := 0
	httpClient := &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`<p class="mb-1"><b>Idols:</b><a href="/idols/first/">A</a><a href="/idols/second/">B</a></p>`)),
			Request:    req,
		}, nil
	})}
	client := NewMetadataClient(map[Provider]any{ProviderJavDatabase: javdatabase.New(httpClient)}, newMemoryLookupCache())
	for range 2 {
		_, err := client.LookupActressByCode(t.Context(), "ABC-001", ProviderJavDatabase)
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("ambiguous actress lookup: %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("HTTP requests = %d, want 1", calls)
	}
}
