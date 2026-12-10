package gfriends

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIndexUsesValueFilenameQualityOrderAndExactAliases(t *testing.T) {
	// Alphabetical folder order deliberately differs from the declared quality order.
	raw := `{"Content":{
		"Z low":{"Actor.jpg":"wrong.jpg"},
		"A high":{"Actor.jpg":"Actual Portrait.jpg?t=42","Old Name.jpg":"Actual Portrait.jpg?t=42"}
	}}`
	index, err := parseIndex([]byte(raw), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://example.com/Content/A%20high/Actual%20Portrait.jpg?t=42"
	for _, names := range [][]string{{" Actor "}, {"missing", "OLD NAME"}} {
		if got, ok := index.Lookup(names...); !ok || got != want {
			t.Fatalf("lookup %v = %q, %v; want %q", names, got, ok, want)
		}
	}
	if _, ok := index.Lookup("Act"); ok {
		t.Fatal("partial name should not match another actress")
	}
}

func TestLoadCachesIndexAndDoesNotPoisonCacheOnFailure(t *testing.T) {
	requests, fail := 0, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/Filetree.json" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if fail {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"Content":{"source":{"名前.jpg":"写真.jpg?t=1"}}}`))
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.baseURL = server.URL + "/"
	for range 2 {
		index, err := client.Load(t.Context())
		if err != nil || len(index) != 1 {
			t.Fatalf("load = %v, %v", index, err)
		}
	}
	if requests != 1 {
		t.Fatalf("downloaded index %d times", requests)
	}
	client.loadedAt = time.Now().Add(-25 * time.Hour)
	fail = true
	if _, err := client.Load(t.Context()); err == nil {
		t.Fatal("expected refresh error")
	}
	fail = false
	if _, err := client.Load(t.Context()); err != nil || requests != 3 {
		t.Fatalf("retry failed: requests=%d error=%v", requests, err)
	}
}

func TestRejectInvalidIndexes(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"Content":null}`, `{"Content":{}}`, `{"Content":[]}`,
		`{"Content":{"source":{"actor.jpg":"../other.jpg"}}}`,
		`{"Content":{"source":{"actor.jpg":""}}}`,
		`{"Content":{"source":{"actor.jpg":123}}}`,
		`{"Content":{"source":{"actor.jpg":"ok.jpg"}}} garbage`,
	} {
		t.Run(strings.ReplaceAll(raw, "/", "_"), func(t *testing.T) {
			if _, err := parseIndex([]byte(raw), "https://example.com/"); err == nil {
				t.Fatal("accepted invalid index")
			}
		})
	}
}
