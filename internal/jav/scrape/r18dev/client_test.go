package r18dev

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"javboss/internal/jav/scrape/metadata"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestLookup(t *testing.T) {
	const movie = `{"content_id":"1stars00198","release_date":"2020-02-06","maker":{"name":" SOD Create "},"label":{"name":"SOD star"},"title":"Title","runtime_minutes":123}`
	day := time.Date(2020, 2, 6, 0, 0, 0, 0, time.UTC).Unix()
	for _, tc := range []struct {
		name, code, body string
		status, days     int
		want             string
		miss             bool
	}{
		{"maker", "stars-198", movie, 200, 10, "SOD Create", false},
		{"no maker", "STARS-198", strings.Replace(movie, "maker", "other", 1), 200, 0, "", false},
		{"wrong date", "STARS-198", movie, 200, -11, "", true},
		{"wrong number", "STARS-199", movie, 200, 0, "", true},
		{"digit prefix", "T28-430", strings.Replace(movie, "1stars00198", "55t2800430", 1), 200, 0, "SOD Create", false},
		{"other prefix", "T28-430", strings.Replace(movie, "1stars00198", "55t0028430", 1), 200, 0, "", true},
		{"not found", "STARS-198", "", 404, 0, "", true},
		{"rate limited", "STARS-198", "", 429, 0, "", false},
		{"bad response", "STARS-198", "<html>", 200, 0, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := New(&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
					if req.URL.String() != origin+"/videos/vod/movies/detail/-/dvd_id="+strings.ToUpper(tc.code)+"/json" {
						t.Fatalf("url=%s", req.URL)
					}
					return &http.Response{StatusCode: tc.status, Header: http.Header{"Retry-After": {"120"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				})})
				client.limit = &throttle{busy: make(chan struct{}, 1)}
				start := time.Now()
				got, err := client.LookupJavByCode(t.Context(), tc.code, day+int64(tc.days)*86400)
				if errors.Is(err, metadata.ErrNotFound) != tc.miss {
					t.Fatalf("unexpected error %v", err)
				}
				if tc.status == 429 && client.limit.next.Before(start.Add(120*time.Second)) {
					t.Fatal("ignored Retry-After")
				}
				if tc.miss || tc.status != 200 || tc.body == "<html>" {
					if got != nil || err == nil {
						t.Fatalf("got %v, %v", got, err)
					}
					return
				}
				if err != nil || got == nil || got.Code != strings.ToUpper(tc.code) || got.Studio != tc.want || got.ReleaseUnix != day || got.Provider != metadata.ProviderR18Dev || got.DurationMin != 123 || got.Title != "Title" {
					t.Fatalf("got %+v, %v", got, err)
				}
			})
		})
	}
}

func TestCancelDuringCooldown(t *testing.T) {
	client := New(&http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("request during cooldown")
		return nil, nil
	})})
	deadline := time.Now().Add(time.Minute)
	client.limit = &throttle{busy: make(chan struct{}, 1), next: deadline}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := client.LookupJavByCode(ctx, "IPX-398"); !errors.Is(err, context.DeadlineExceeded) || client.limit.next != deadline || len(client.limit.busy) != 0 {
		t.Fatalf("cancel: %v", err)
	}
}

func TestMovieFields(t *testing.T) {
	const detail = `{
 "content_id":"ipx00398","release_date":"2019-11-13",
 "actresses":[{"name":" A "},{"name":"A"},{"name":"B"},{"name":" "}],
 "actors":[{"name":"Other"}],
 "categories":[{"name":"Tag"},{"name":" Tag "},{}],
 "images":{"jacket_image":{"large":" ","large2":"https://example.org/cover.jpg"}},
 "sample":{"high":"https://example.org/video.mp4"}
 }`
	calls := 0
	client := New(&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Path != "/videos/vod/movies/detail/-/dvd_id=IPX-398/json" {
			t.Fatalf("unexpected request: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(detail))}, nil
	})})
	client.limit = &throttle{busy: make(chan struct{}, 1)}
	got, err := client.LookupJavByCode(t.Context(), "IPX-398")
	if err != nil || calls != 1 || got == nil || !slices.Equal(got.Actors, []string{"A", "B"}) || !slices.Equal(got.Tags, []string{"Tag"}) || got.CoverURL != "https://example.org/cover.jpg" || len(got.SampleImages) != 0 {
		t.Fatalf("calls=%d got=%+v err=%v", calls, got, err)
	}
}

func TestRequestSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var finished time.Time
		client := New(&http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
			if !finished.IsZero() && time.Since(finished) != 4*time.Second {
				t.Fatalf("request started %s after previous response", time.Since(finished))
			}
			time.Sleep(500 * time.Millisecond)
			finished = time.Now()
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		})})
		client.limit = &throttle{busy: make(chan struct{}, 1)}
		for _, code := range []string{"IPX-398", "IPX-536"} {
			if _, err := client.LookupJavByCode(t.Context(), code); !errors.Is(err, metadata.ErrNotFound) {
				t.Fatal(err)
			}
		}
	})
}
