package jphoo

import (
	"net/http"
	"reflect"
	"testing"
)

func TestConfiguredOriginAppliesToEveryLookupRequest(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		urlOnly, changeDuringLookup bool
	}{
		{name: "metadata"},
		{name: "movie URL", urlOnly: true},
		{name: "in-flight lookup keeps its origin", changeDuringLookup: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const mirror = "https://mirror.jphoo.test"
			var paths []string
			var p *JPHooClient
			p = testClient(func(req *http.Request) (*http.Response, error) {
				paths = append(paths, req.URL.Path)
				if req.URL.Scheme+"://"+req.URL.Host != mirror {
					t.Fatalf("unexpected origin: %s", req.URL)
				}
				referer := mirror + "/zh-TW/"
				body := fixture(t)
				switch req.URL.Path {
				case "/zh-TW/basic-search":
					if tc.changeDuringLookup {
						p.SetBaseURL("https://next.jphoo.test")
					}
					body = searchPage(resultLink("123", "MUM-047"))
				case "/zh-TW/works/123":
				case "/en/works/123":
					referer = mirror + "/en/"
					body = readFixture(t, "movie-en.html")
				default:
					t.Fatalf("unexpected request: %s", req.URL)
				}
				if req.Header.Get("Referer") != referer {
					t.Fatalf("referer=%q, want %q", req.Header.Get("Referer"), referer)
				}
				return response(req, body, http.StatusOK), nil
			})
			p.SetBaseURL(" HTTPS://Mirror.JPHoo.Test/ ")
			if p.OriginURL() != mirror {
				t.Fatalf("origin=%q", p.OriginURL())
			}
			wantPaths := []string{"/zh-TW/basic-search", "/zh-TW/works/123"}
			if tc.urlOnly {
				got, err := p.LookupMovieURLByCode(t.Context(), "MUM-047")
				if err != nil || got != mirror+"/zh-TW/works/123" {
					t.Fatalf("url=%q err=%v", got, err)
				}
			} else {
				info, err := p.LookupJavByCode(t.Context(), "MUM-047")
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(info.Actors, []string{"瀬名あゆむ"}) || info.SampleImages[1].DetailURL != mirror+"/images/2.webp" {
					t.Fatalf("unexpected metadata: %+v", info)
				}
				wantPaths = append(wantPaths, "/en/works/123")
			}
			if !reflect.DeepEqual(paths, wantPaths) {
				t.Fatalf("paths=%v want=%v", paths, wantPaths)
			}
		})
	}
}

func TestBaseURLReset(t *testing.T) {
	p := New(&http.Client{})
	if p.OriginURL() != DefaultBaseURL {
		t.Fatalf("default origin=%q", p.OriginURL())
	}
	for _, raw := range []string{"", "http://mirror.test", "https://mirror.test/zh-TW", "https://mirror.test:443", "https://www.jphoo.net/"} {
		p.SetBaseURL("https://mirror.jphoo.test")
		p.SetBaseURL(raw)
		if p.BaseURL() != DefaultBaseURL {
			t.Errorf("SetBaseURL(%q): origin=%q", raw, p.BaseURL())
		}
	}
}
