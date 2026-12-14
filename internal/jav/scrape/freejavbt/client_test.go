package freejavbt

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"javboss/internal/jav/scrape/metadata"

	"github.com/PuerkitoBio/goquery"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLookupFC2(t *testing.T) {
	const detail = `<link rel="canonical" href="https://freejavbt.com/FC2-00123">
 <meta property="og:image" content="/cover.jpg"><h1>FC2-00123 Example 免費AV在線看</h1>
 <div class="single-video-meta code"><span>番號:&nbsp;</span> <a>FC2</a> <span>-00123</span></div>
 <div class="single-video-meta">日期: 2024-01-01</div>
 <div class="single-video-meta">時長: 59分鐘</div>
 <div class="single-video-meta"><a class="actress"> Actor </a><a class="btn-danger"> Tag </a></div>
 <div class="preview"><a class="tile-item" data-fancybox="gallery" href="/big.jpg"><img src="/loading.gif" data-src="/small.jpg"></a></div>`
	const day = 1704067200
	for _, tc := range []struct {
		name, code, html string
		dates            []int64
		hit              bool
	}{
		{"hit", "FC2-PPV-00123", detail, []int64{day + 10*86400}, true},
		{"full-width colons", "FC2-PPV-00123", strings.NewReplacer("番號:", "番號：", "日期: ", "日期：", "時長: ", "時長：").Replace(detail), []int64{day}, true},
		{"short form", "fc2-00123", detail, nil, true},
		{"date mismatch", "FC2PPV00123", detail, []int64{day + 11*86400}, false},
		{"wrong canonical", "FC2_PPV_00123", strings.Replace(detail, "/FC2-00123", "/FC2-001234", 1), nil, false},
		{"wrong number", "FC2-00123", strings.Replace(detail, "-00123</span>", "-001234</span>", 1), nil, false},
		{"missing number", "FC2-00123", strings.Replace(detail, "meta code", "meta", 1), nil, false},
		{"empty title", "FC2-00123", strings.Replace(detail, " Example", "", 1), nil, false},
		{"no prefix", "FC2-00123", strings.Replace(detail, "<h1>FC2-00123 ", "<h1>", 1), nil, true},
		{"recommendations", "FC2-00123", `<link rel="canonical" href="/FC2-00123"><h1>More videos</h1>`, nil, false},
		{"empty", " ", "", nil, false},
		{"invalid path", "../IPX-228", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := New(&http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if tc.html == "" || req.URL.String() != origin+"/FC2-00123" {
					t.Fatalf("unexpected request %s", req.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.html)), Header: make(http.Header)}, nil
			})})
			m, err := client.LookupJavByCode(t.Context(), tc.code, tc.dates...)
			if !tc.hit {
				if !errors.Is(err, metadata.ErrNotFound) || m != nil {
					t.Fatalf("expected miss, got %+v %v", m, err)
				}
				return
			}
			if err != nil || m == nil || m.Provider != metadata.ProviderFreeJavBT || m.Code != "FC2-PPV-00123" || m.Title != "Example" || m.ReleaseUnix != day || m.DurationMin != 59 || m.CoverURL != origin+"/cover.jpg" {
				t.Fatalf("movie=%+v err=%v", m, err)
			}
			if len(m.Tags) != 1 || m.Tags[0] != "Tag" || len(m.Actors) != 1 || m.Actors[0] != "Actor" || len(m.SampleImages) != 1 || m.SampleImages[0].ThumbnailURL != origin+"/small.jpg" || m.SampleImages[0].DetailURL != origin+"/big.jpg" {
				t.Fatalf("metadata=%+v", m)
			}
		})
	}
}

func TestLookupRegularCode(t *testing.T) {
	for _, number := range []string{"IPX-228", "IPX-2280"} {
		t.Run(number, func(t *testing.T) {
			client := New(&http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != origin+"/IPX-228" {
					t.Fatalf("unexpected request %s", req.URL)
				}
				html := `<link rel="canonical" href="/IPX-228"><h1>IPX-228 Example 免費AV在線看</h1><div class="single-video-meta code">Code: ` + number + `</div>`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(html)), Header: make(http.Header)}, nil
			})})
			m, err := client.LookupJavByCode(t.Context(), " ipx-228 ")
			if number != "IPX-228" {
				if m != nil || !errors.Is(err, metadata.ErrNotFound) {
					t.Fatalf("expected miss, got %+v %v", m, err)
				}
				return
			}
			if err != nil || m == nil || m.Code != "IPX-228" || m.Title != "Example" {
				t.Fatalf("movie=%+v err=%v", m, err)
			}
		})
	}
}

func TestParseMovieActresses(t *testing.T) {
	for _, tc := range []struct {
		name, links string
		want        []string
	}{
		{"mixed cast", `<a class="actress ">A</a><a class="actress text-primary">B</a><a class="text-primary actress">C</a><a class="actress">D</a>`, []string{"A", "D"}},
		{"only excluded links", `<a class="actress text-primary">B</a>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<link rel="canonical" href="/IPX-228"><h1>IPX-228 Example</h1><div class="single-video-meta code">番號：IPX-228</div><div class="single-video-meta"><span>女優:</span><div>` + tc.links + `</div></div>`))
			if err != nil {
				t.Fatal(err)
			}
			info := parseMovie(doc, "IPX-228", "IPX-228")
			if info == nil || !slices.Equal(info.Actors, tc.want) {
				t.Fatalf("movie=%+v, want actors %v", info, tc.want)
			}
		})
	}
}

func TestMovieCensorState(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name, number, heading, links string
		want                         *bool
	}{
		{"censored", "IPX-228", "IPX-228 Example", `<a href="https://freejavbt.com/censored/director/3980">Director</a>`, &no},
		{"uncensored", "HEYZO-3607", "heyzo-3607-Example", `<a href="/uncensored/maker/441">Studio</a>`, &yes},
		{"conflict", "ABC-001", "ABC-001 Example", `<a href="/uncensored/genre/3"></a><a href="/censored/series/1"></a>`, nil},
		{"no classification", "ABC-001", "ABC-001 Example", `<a href="/actor/1?next=/uncensored/genre/1">Actor</a>`, nil},
		{"FC2 genre ID", "FC2-123", "FC2-123 Example", `<a href="/fc2/genre/1492?test">Label</a>`, &yes},
		{"FC2 label", "FC2-123", "FC2-123 Example", `<a href="/fc2/genre/1">無碼</a>`, &yes},
		{"FC2 censored", "FC2-123", "FC2-123 Example", `<a href="/fc2/genre/2">有码</a>`, &no},
		{"FC2 unknown", "FC2-123", "FC2-123 Example", `<a href="/fc2/genre/1482">私人攝影</a><a href="/fc2/genre/3">流出</a>`, nil},
		{"FC2 conflict", "FC2-123", "FC2-123 Example", `<a href="/fc2/genre/1492">無碼</a><a href="/fc2/genre/2">有碼</a>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := `<link rel="canonical" href="/` + tc.number + `"><h1>` + tc.heading + ` 免費AV在線看</h1>
 <div class="single-video-meta code">番號: ` + tc.number + `</div>
 <a href="/uncensored/play">無碼</a><div class="single-video-meta">` + tc.links + `</div><a href="/fc2/genre/1492">無碼</a>`
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
			if err != nil {
				t.Fatal(err)
			}
			code := strings.Replace(tc.number, "FC2-", "FC2-PPV-", 1)
			m := parseMovie(doc, tc.number, code)
			if m == nil || m.Title != "Example" {
				t.Fatalf("unexpected movie: %+v", m)
			}
			if (m.IsUncensored == nil) != (tc.want == nil) || tc.want != nil && *m.IsUncensored != *tc.want {
				t.Fatalf("IsUncensored=%v, want %v", m.IsUncensored, tc.want)
			}
		})
	}
}

func TestMovieNumberInsideTitle(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
 <link rel="canonical" href="https://freejavbt.com/LLDV-44">
 <h1>Example LLDV 44 Title 免費AV在線看</h1>
 <div class="single-video-meta code d-flex">
 <span>番號:&nbsp;</span> <a href="/code/LLDV">LLDV</a> <span>-44</span>
 </div>`))
	if err != nil {
		t.Fatal(err)
	}
	m := parseMovie(doc, "LLDV-44", "LLDV-44")
	if m == nil || m.Title != "Example LLDV 44 Title" {
		t.Fatalf("unexpected movie: %+v", m)
	}
}
