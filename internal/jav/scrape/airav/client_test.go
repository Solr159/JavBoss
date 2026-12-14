package airav

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"javboss/internal/jav/scrape/metadata"

	"github.com/PuerkitoBio/goquery"
)

func TestCandidates(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
 <div class="oneVideo"><a href="/video?hid=wrong"></a><h5>FC2-PPV-1234 Another</h5></div>
 <div class="oneVideo"><a href="/video?hid=42"></a><h5>FC2-PPV-123 Title</h5></div>
 <div class="oneVideo"><a href="/video?hid=42"></a><h5>FC2-PPV-123 Title</h5></div>`))
	if err != nil {
		t.Fatal(err)
	}
	got := candidates(doc, normalize("fc2-123"))
	if len(got) != 1 || got[0] != origin+"/video?hid=42" {
		t.Fatalf("targets: %v", got)
	}
}

func TestDetail(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
 <meta property="og:image" content="/cover.jpg">
 <div class="video-title"><h1>ABC-001 中文标题</h1></div>
 <div class="video-item"><div><i class="fa-clock"></i>2024-01-01</div></div>
 <div class="video-info"><p>简介</p><ul><li>番號：<span>ABC-001</span></li></ul>
 <a href="/actor?id=1">A</a><a href="/actor?id=1">A</a>
 <a href="/tag?fid=2">Studio</a><a href="/tag?tid=3">Tag</a></div>`))
	if err != nil {
		t.Fatal(err)
	}
	if parseMovie(doc, "ABC-002") != nil {
		t.Fatal("accepted mismatched detail")
	}
	m := parseMovie(doc, "ABC-001")
	if m == nil || m.Provider != metadata.ProviderAirAV || m.Title != "" || m.ZhTitle != "中文标题" || m.Synopsis != "简介" || m.Studio != "Studio" || m.CoverURL != origin+"/cover.jpg" || m.ReleaseUnix != 1704067200 || len(m.Actors) != 1 || len(m.Tags) != 1 || m.DurationMin != 0 {
		t.Fatalf("movie: %+v", m)
	}
}

func TestDetailTitleLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, title string
		chinese     bool
	}{
		{"hiragana", "雨の日", false},
		{"katakana", "夏メロディー", false},
		{"halfwidth katakana", "夏 ﾒﾛﾃﾞｨ", false},
		{"han only", "春夏秋冬", true},
		{"Chinese with Japanese names", "中文標題 星あかり アキ", true},
		{"Japanese with names", "夏の旅 星あかり アキ", false},
		{"English with Japanese name", "Summer Trip 星あかり", false},
		{"punctuation", "春・夏", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
 <div class="video-title"><h1>ABC-001 ` + tc.title + `</h1></div>
 <div class="video-info"><ul><li>番號：<span>ABC-001</span></li></ul>
 <a href="/actor?id=1">星あかり</a><a href="/actor?id=2">アキ</a></div>`))
			if err != nil {
				t.Fatal(err)
			}
			m := parseMovie(doc, "ABC-001")
			original, zh := tc.title, ""
			if tc.chinese {
				original, zh = "", tc.title
			}
			if m == nil || m.Title != original || m.ZhTitle != zh {
				t.Fatalf("movie=%+v, want titles (%q,%q)", m, original, zh)
			}
		})
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestLookupDetailFailures(t *testing.T) {
	const search = `<div class="oneVideo"><a href="/video?hid=first"></a><h5>ABC-001 A</h5></div>
 <div class="oneVideo"><a href="/video?hid=second"></a><h5>ABC-001 B</h5></div>`
	const detail = `<li>番號：<span>ABC-001</span></li><div class="video-title"><h1>ABC-001 Example</h1></div>
 <div class="video-item"><div><i class="fa-clock"></i>2024-01-01</div></div>`
	const day = 1704067200
	for _, tc := range []struct {
		name          string
		first, second int
	}{
		{"stale link before valid detail", 404, 200},
		{"stale link after inexact match", 200, 404},
		{"all links stale", 404, 404},
		{"temporary failure", 503, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := New(&http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
					status, body := http.StatusOK, search
					if req.URL.Path == "/video" {
						body = detail
						switch req.URL.Query().Get("hid") {
						case "first":
							status = tc.first
						case "second":
							status = tc.second
						default:
							t.Fatalf("unexpected request %s", req.URL)
						}
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
				})})
				movie, err := client.LookupJavByCode(t.Context(), "ABC-001", day+86400)
				switch {
				case tc.first == 503:
					if movie != nil || err == nil || errors.Is(err, metadata.ErrNotFound) {
						t.Fatalf("expected temporary error, got %+v %v", movie, err)
					}
				case tc.first == 404 && tc.second == 404:
					if movie != nil || !errors.Is(err, metadata.ErrNotFound) {
						t.Fatalf("expected miss, got %+v %v", movie, err)
					}
				default:
					if err != nil || movie == nil || movie.ReleaseUnix != day {
						t.Fatalf("expected inexact match, got %+v %v", movie, err)
					}
				}
			})
		})
	}
}
