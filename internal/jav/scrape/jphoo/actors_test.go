package jphoo

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"javboss/internal/jav/scrape/metadata"
)

func TestLookupUsesEnglishCastAndTraditionalChineseMetadata(t *testing.T) {
	for _, multiple := range []bool{false, true} {
		name := "solo"
		if multiple {
			name = "multiple actors"
		}
		t.Run(name, func(t *testing.T) {
			chinese, english := fixture(t), readFixture(t, "movie-en.html")
			wantActors := []string{"瀬名あゆむ"}
			if multiple {
				chinese = strings.Replace(chinese, `"name":"濑名步（広瀬藍子）"}`, `"name":"濑名步（広瀬藍子）"},{"name":"岬奈奈美"}`, 1)
				english = strings.Replace(english, `"name":"瀬名あゆむ"}`, `"name":" 瀬名あゆむ "},{"name":"岬ななみ"},{"name":"岬ななみ"},{"name":" "}`, 1)
				wantActors = append(wantActors, "岬ななみ")
			}
			var paths []string
			p := testClient(func(req *http.Request) (*http.Response, error) {
				paths = append(paths, req.URL.Path)
				switch req.URL.Path {
				case "/zh-TW/basic-search":
					return response(req, searchPage(resultLink("123", "MUM-047")), 200), nil
				case "/zh-TW/works/123":
					return response(req, chinese, 200), nil
				case "/en/works/123":
					return response(req, english, 200), nil
				default:
					t.Fatalf("unexpected request: %s", req.URL)
					return nil, errors.New("unexpected request")
				}
			})
			info, err := p.LookupJavByCode(t.Context(), "MUM-047")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(info.Actors, wantActors) {
				t.Fatalf("actors=%v, want %v", info.Actors, wantActors)
			}
			if info.Title != "作品タイトル" || info.Studio != "メーカー" || info.Series != "シリーズ" || info.DurationMin != 124 || len(info.SampleImages) != 2 || !reflect.DeepEqual(info.Tags, []string{"高清", "獨占配信"}) {
				t.Fatalf("Traditional Chinese metadata replaced: %+v", info)
			}
			if !reflect.DeepEqual(paths, []string{"/zh-TW/basic-search", "/zh-TW/works/123", "/en/works/123"}) {
				t.Fatalf("unexpected request sequence: %v", paths)
			}
		})
	}
}

func TestEnglishCastFailureDoesNotReturnLocalizedOrPartialActors(t *testing.T) {
	english := readFixture(t, "movie-en.html")
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"missing page", "", 404},
		{"forbidden", "", 403},
		{"rate limited", "", 429},
		{"invalid page", `<html lang="en"><body>challenge</body></html>`, 200},
		{"localized page", fixture(t), 200},
		{"wrong movie", strings.ReplaceAll(english, "MUM-047", "MUM-048"), 200},
		{"blank actor", strings.ReplaceAll(english, "瀬名あゆむ", " "), 200},
		{"inconsistent cast", strings.Replace(english, `"name":"瀬名あゆむ"}`, `"name":"瀬名あゆむ"},{"name":"岬ななみ"}`, 1), 200},
		{"broken json", `<html lang="en"><script type="application/ld+json">{</script></html>`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testClient(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/zh-TW/basic-search":
					return response(req, searchPage(resultLink("123", "MUM-047")), 200), nil
				case "/zh-TW/works/123":
					return response(req, fixture(t), 200), nil
				case "/en/works/123":
					return response(req, tc.body, tc.status), nil
				default:
					t.Fatalf("unexpected request: %s", req.URL)
					return nil, errors.New("unexpected request")
				}
			})
			info, err := p.LookupJavByCode(t.Context(), "MUM-047")
			if err == nil || info != nil || errors.Is(err, metadata.ErrNotFound) {
				t.Fatalf("bad English cast must fail without caching a movie miss: info=%+v err=%v", info, err)
			}
		})
	}
}

func TestEnglishCastHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := testClient(func(req *http.Request) (*http.Response, error) {
		cancel()
		return response(req, readFixture(t, "movie-en.html"), 200), nil
	})
	names, err := p.resolveActors(ctx, DefaultBaseURL+"/zh-TW/works/123", "MUM-047", 1)
	if names != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("names=%v err=%v", names, err)
	}
}
