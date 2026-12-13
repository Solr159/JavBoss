package scrape

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestAVSearchChecksReleaseDateOnSearchAndDetail(t *testing.T) {
	for _, provider := range []Provider{ProviderAvmoo, ProviderAvsox} {
		t.Run(provider.String(), func(t *testing.T) {
			t.Parallel()
			var details []string
			httpClient := &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				var body string
				header := make(http.Header)
				switch {
				case req.Method == http.MethodGet:
					header.Add("Set-Cookie", "session=test")
					body = `<meta name="csrf-token" content="token">`
				case strings.HasSuffix(req.URL.Path, "/api/search"):
					body = `{"code":200,"data":[
						{"movieId":"different","movieFanHao":"ABC-001","releaseDate":"2023-12-21"},
						{"movieId":"conflict","movieFanHao":"ABC-001","releaseDate":"2024-01-01"},
						{"movieId":"match","movieFanHao":"ABC-001"}
					]}`
				case strings.HasSuffix(req.URL.Path, "/api/getMovie"):
					var args []string
					if err := json.NewDecoder(req.Body).Decode(&args); err != nil || len(args) == 0 {
						t.Fatalf("detail request %v error %v", args, err)
					}
					details = append(details, args[0])
					switch args[0] {
					case "conflict":
						body = `{"code":200,"data":{"movieFanHao":"ABC-001","releaseDate":"2024-01-02"}}`
					case "match":
						body = `{"code":200,"data":{"movieFanHao":"ABC-001","releaseDate":"2024-01-01","title":"Correct"}}`
					default:
						t.Fatalf("unexpected detail request %s", args[0])
					}
				default:
					t.Fatalf("unexpected request %s", req.URL)
				}
				return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})}
			p, err := newProvider(provider, httpClient)
			if err != nil {
				t.Fatal(err)
			}
			client := NewMetadataClient(map[Provider]any{provider: p}, nil)
			info, err := client.LookupJavByCode(t.Context(), "ABC-001", provider, 1704067200)
			if err != nil || info == nil || info.Title != "Correct" || !slices.Equal(details, []string{"conflict", "match"}) {
				t.Fatalf("info=%+v details=%v err=%v", info, details, err)
			}
		})
	}
}

func TestJavDBSelectsClosestDetailWithSameCode(t *testing.T) {
	httpClient := &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/search":
			body = `<div class="movie-list h cols-4 vcols-8">
				<div class="item"><a href="/v/first"><div class="video-title"><strong>ABC-001</strong></div></a></div>
				<div class="item"><a href="/v/closest"><div class="video-title"><strong>ABC-001</strong></div></a></div>
			</div>`
		case "/v/first", "/v/closest":
			date := "2024-01-10"
			if req.URL.Path == "/v/closest" {
				date = "2023-12-31"
			}
			body = `<nav class="panel movie-panel-info"><div class="panel-block"><strong>日期:</strong><span class="value">` + date + `</span></div></nav>`
		default:
			t.Fatalf("unexpected request %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	p, err := newProvider(ProviderJavDB, httpClient)
	if err != nil {
		t.Fatal(err)
	}
	client := NewMetadataClient(map[Provider]any{ProviderJavDB: p}, nil)
	const day = int64(1704067200)
	info, err := client.LookupJavByCode(t.Context(), "ABC-001", ProviderJavDB, day)
	if err != nil || info == nil || info.ReleaseUnix != day-86400 {
		t.Fatalf("info=%+v err=%v", info, err)
	}
}
