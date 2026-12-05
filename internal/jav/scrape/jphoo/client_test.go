package jphoo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"javboss/internal/jav/scrape/internal/ratelimit"
	"javboss/internal/jav/scrape/metadata"

	"github.com/PuerkitoBio/goquery"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func fixture(t *testing.T) string {
	return readFixture(t, "movie.html")
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func searchPage(links string) string {
	return `<main><form action="/zh-TW/basic-search" method="get"><input name="q"></form>` + links + `</main>`
}

func resultLink(id, code string) string {
	return fmt.Sprintf(`<a href="/zh-TW/works/%s"><strong>%s</strong> title</a>`, id, code)
}

func testClient(handler roundTripFunc) *JPHooClient {
	p := New(&http.Client{Transport: handler})
	p.limiter = ratelimit.New(0)
	return p
}

func response(req *http.Request, body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}
}

func TestLookupSearchesAndVerifiesMovie(t *testing.T) {
	for _, code := range []string{"MUM-047", " mum047 ", "mum_047"} {
		t.Run(code, func(t *testing.T) {
			var paths []string
			p := testClient(func(req *http.Request) (*http.Response, error) {
				paths = append(paths, req.URL.Path)
				referer, language := DefaultBaseURL+"/zh-TW/", "zh-TW,zh;q=0.9"
				if strings.HasPrefix(req.URL.Path, "/en/") {
					referer, language = DefaultBaseURL+"/en/", "en-US,en;q=0.9"
				}
				if req.Header.Get("Referer") != referer || req.Header.Get("Accept-Language") != language || req.Header.Get("User-Agent") == "" {
					t.Fatal("missing request headers")
				}
				if req.URL.Path == "/zh-TW/basic-search" {
					if req.URL.Query().Get("q") != strings.TrimSpace(code) {
						t.Fatalf("query: %s", req.URL)
					}
					// Ignore similar numbers, duplicates and external links even if their labels match.
					return response(req, searchPage(resultLink("1", "MUM-0470")+`<a href="https://other.test/works/4"><strong>MUM-047</strong></a>`+resultLink("2", "MUM-047")+resultLink("2", "MUM-047")+resultLink("3", "MUM-047")), 200), nil
				}
				body := fixture(t)
				if req.URL.Path == "/en/works/3" {
					body = readFixture(t, "movie-en.html")
				}
				if req.URL.Path == "/zh-TW/works/2" {
					body = strings.ReplaceAll(body, "MUM-047", "MUM-048")
				}
				return response(req, body, 200), nil
			})
			info, target, err := p.lookup(context.Background(), code, true)
			if err != nil {
				t.Fatal(err)
			}
			if target != DefaultBaseURL+"/zh-TW/works/3" || info.Code != "MUM-047" || info.Provider != metadata.ProviderJPHoo {
				t.Fatalf("target=%s info=%+v", target, info)
			}
			if !reflect.DeepEqual(info.Actors, []string{"瀬名あゆむ"}) {
				t.Fatalf("localized actors returned: %v", info.Actors)
			}
			if !reflect.DeepEqual(paths, []string{"/zh-TW/basic-search", "/zh-TW/works/2", "/zh-TW/works/3", "/en/works/3"}) {
				t.Fatalf("paths=%v", paths)
			}
		})
	}
}

func TestLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name, search, detail       string
		searchStatus, detailStatus int
		notFound                   bool
	}{
		{"no matches", searchPage(""), "", 200, 200, true},
		{"similar number", searchPage(resultLink("1", "MUM-0470")), "", 200, 200, true},
		{"missing detail", searchPage(resultLink("1", "MUM-047")), "", 200, 404, true},
		{"wrong detail", searchPage(resultLink("1", "MUM-047")), strings.ReplaceAll(fixture(t), "MUM-047", "MUM-048"), 200, 200, true},
		{"search forbidden", "", "", 403, 200, false},
		{"rate limited", "", "", 429, 200, false},
		{"search unavailable", "", "", 503, 200, false},
		{"challenge html", `<main>Just a moment</main>`, "", 200, 200, false},
		{"detail forbidden", searchPage(resultLink("1", "MUM-047")), "", 200, 403, false},
		{"detail lacks metadata", searchPage(resultLink("1", "MUM-047")), `<main>login</main>`, 200, 200, false},
		{"broken metadata", searchPage(resultLink("1", "MUM-047")), `<script type="application/ld+json">{</script>`, 200, 200, false},
		{"incomplete metadata", searchPage(resultLink("1", "MUM-047")), `<script type="application/ld+json">{"@type":"Movie","identifier":"MUM-047"}</script>`, 200, 200, false},
		{"oversize page", strings.Repeat("x", maxResponseBytes+1), "", 200, 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testClient(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/zh-TW/basic-search" {
					return response(req, tc.search, tc.searchStatus), nil
				}
				return response(req, tc.detail, tc.detailStatus), nil
			})
			info, err := p.LookupJavByCode(context.Background(), "MUM-047")
			if err == nil || info != nil || errors.Is(err, metadata.ErrNotFound) != tc.notFound {
				t.Fatalf("info=%+v err=%v", info, err)
			}
		})
	}
}

func TestLookupCancellationAndTransportError(t *testing.T) {
	injected := errors.New("transport failed")
	calls := 0
	p := testClient(func(req *http.Request) (*http.Response, error) { calls++; return nil, injected })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.LookupJavByCode(ctx, "MUM-047"); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	if _, err := p.LookupJavByCode(context.Background(), " "); !errors.Is(err, metadata.ErrNotFound) || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	if _, err := p.LookupJavByCode(context.Background(), "MUM-047"); !errors.Is(err, injected) {
		t.Fatalf("err=%v", err)
	}
	// Cancellation must also interrupt a provider's rate-limit wait.
	p.limiter = ratelimit.New(time.Hour)
	if err := p.limiter.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := p.LookupJavByCode(ctx, "MUM-047"); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestLookupMovieURLByCode(t *testing.T) {
	p := testClient(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/zh-TW/basic-search" {
			return response(req, searchPage(resultLink("123", "MUM-047")), 200), nil
		}
		if req.URL.Path != "/zh-TW/works/123" {
			t.Fatalf("movie URL lookup fetched an unnecessary page: %s", req.URL)
		}
		return response(req, fixture(t), 200), nil
	})
	got, err := p.LookupMovieURLByCode(context.Background(), "MUM-047")
	if err != nil || got != DefaultBaseURL+"/zh-TW/works/123" {
		t.Fatalf("url=%s err=%v", got, err)
	}
}

func TestParseMovie(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(fixture(t)))
	if err != nil {
		t.Fatal(err)
	}
	info, err := parseMovie(doc, DefaultBaseURL+"/zh-TW/works/123", "MUM-047")
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "作品タイトル" || info.ZhTitle != "" || info.Studio != "メーカー" || info.Series != "シリーズ" || info.DurationMin != 124 || info.ReleaseUnix != time.Date(2012, 11, 29, 0, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("info=%+v", info)
	}
	if info.IsUncensored == nil || *info.IsUncensored || !reflect.DeepEqual(info.Tags, []string{"高清", "獨占配信"}) || !reflect.DeepEqual(info.Actors, []string{"濑名步（広瀬藍子）"}) {
		t.Fatalf("info=%+v", info)
	}
	if info.CoverURL != "https://imagendjll2c.dalicdn.com/censored/2012/MUM/047/poster.webp" || len(info.SampleImages) != 2 || info.SampleImages[1].DetailURL != DefaultBaseURL+"/images/2.webp" {
		t.Fatalf("info=%+v", info)
	}
}

func TestOptionalMovieFields(t *testing.T) {
	for _, tc := range []struct {
		badge string
		want  *bool
	}{{"有碼", boolPointer(false)}, {"無碼", boolPointer(true)}, {"欧美", nil}} {
		body := `<script type="application/ld+json">{"@type":"Movie","identifier":"TEST-001","name":"Title"}</script><main><article><div><header><h1><span aria-hidden="true"><span>` + tc.badge + `</span></span></h1></header></div></article></main>`
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
		info, err := parseMovie(doc, DefaultBaseURL+"/zh-TW/works/1", "TEST-001")
		if err != nil || !reflect.DeepEqual(info.IsUncensored, tc.want) || info.ReleaseUnix != 0 || info.DurationMin != 0 || info.CoverURL != "" {
			t.Fatalf("info=%+v err=%v", info, err)
		}
	}
}

func boolPointer(value bool) *bool { return &value }

func TestDurationMinutes(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int
	}{{"PT2H4M", 124}, {"PT124M", 124}, {"PT1H", 60}, {"PT1H2M30S", 62}, {"PT30S", 0}, {"", 0}, {"invalid", 0}} {
		if got := durationMinutes(tc.input); got != tc.want {
			t.Errorf("durationMinutes(%q)=%d want %d", tc.input, got, tc.want)
		}
	}
}
