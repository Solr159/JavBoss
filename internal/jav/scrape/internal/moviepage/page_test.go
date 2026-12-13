package moviepage

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"javboss/internal/jav/scrape/metadata"
)

func TestGet(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		challenge bool
	}{
		{"html", 200, false},
		{"missing", 404, false},
		{"blocked", 403, false},
		{"challenge", 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.challenge {
					w.Header().Set("Cf-Mitigated", "challenge")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("<h1>Page</h1>"))
			}))
			defer server.Close()
			doc, err := New(server.Client()).Get(t.Context(), server.URL)
			switch tc.name {
			case "html":
				if err != nil || doc.Find("h1").Text() != "Page" {
					t.Fatalf("html: %v", err)
				}
			case "missing":
				if !errors.Is(err, metadata.ErrNotFound) {
					t.Fatalf("missing: %v", err)
				}
			default:
				if err == nil || errors.Is(err, metadata.ErrNotFound) {
					t.Fatalf("blocked page mistaken for a result or miss: %v", err)
				}
			}
		})
	}
}
