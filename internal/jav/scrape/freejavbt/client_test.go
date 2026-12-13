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
		{"short form", "fc2-00123", detail, nil, true},
		{"date mismatch", "FC2PPV00123", detail, []int64{day + 11*86400}, false},
		{"wrong canonical", "FC2_PPV_00123", strings.Replace(detail, "/FC2-00123", "/FC2-001234", 1), nil, false},
		{"wrong heading", "FC2-00123", strings.Replace(detail, "<h1>FC2-00123", "<h1>FC2-001234", 1), nil, false},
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
	for _, heading := range []string{"IPX-228", "IPX-2280"} {
		t.Run(heading, func(t *testing.T) {
			client := New(&http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != origin+"/IPX-228" {
					t.Fatalf("unexpected request %s", req.URL)
				}
				html := `<link rel="canonical" href="/IPX-228"><h1>` + heading + ` Example 免費AV在線看</h1>`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(html)), Header: make(http.Header)}, nil
			})})
			m, err := client.LookupJavByCode(t.Context(), " ipx-228 ")
			if heading != "IPX-228" {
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
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<link rel="canonical" href="/IPX-228"><h1>IPX-228 Example</h1><div class="single-video-meta"><span>女優:</span><div>` + tc.links + `</div></div>`))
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
