package scrape

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"javboss/internal/jav/scrape/theporndb"
)

func TestThePornDBLookupSelectsEditionBeforeCaching(t *testing.T) {
	const response = `{"data":[
		{"external_id":"ABC-001","date":"2023-01-01","background":{"full":"first.jpg"}},
		{"external_id":"ABC-002","date":"2024-01-01","background":{"full":"other.jpg"}},
		{"external_id":"ABC-001","date":"","background":{"full":"unknown.jpg"}},
		{"external_id":"ABC-001","date":"2023-12-27","background":{"full":"near.jpg"}},
		{"external_id":"abc001","date":"2024-01-01","background":{"full":"second.jpg"}}
	]}`
	day := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC).Unix()
	for _, tc := range []struct {
		name      string
		dates     []int64
		wantCover string
	}{
		{"undated", nil, "first.jpg"},
		{"later edition", []int64{day}, "second.jpg"},
		{"closest edition", []int64{day - 86400}, "second.jpg"},
		{"ten days", []int64{day + 10*86400}, "second.jpg"},
		{"outside window", []int64{day + 11*86400}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			httpClient := &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(response))}, nil
			})}
			client := NewMetadataClient(map[Provider]any{ProviderThePornDB: theporndb.New(httpClient)}, newMemoryLookupCache())
			for i := 0; i < 2; i++ {
				info, err := client.LookupJavByCode(t.Context(), "ABC-001", ProviderThePornDB, tc.dates...)
				if tc.wantCover == "" {
					if info != nil || !errors.Is(err, ErrNotFound) {
						t.Fatalf("expected no matching edition, got %+v, %v", info, err)
					}
				} else if err != nil || info == nil || info.CoverURL != tc.wantCover {
					t.Fatalf("lookup %d: got %+v, %v, want %s", i, info, err, tc.wantCover)
				}
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls)
			}
		})
	}
}
