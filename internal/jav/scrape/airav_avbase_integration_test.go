//go:build integration

package scrape_test

import (
	"testing"

	"javboss/internal/jav/scrape"
)

func TestAirAVAndAVBaseLive(t *testing.T) {
	for _, id := range []scrape.Provider{scrape.ProviderAirAV, scrape.ProviderAVBase} {
		t.Run(id.String(), func(t *testing.T) {
			t.Parallel()
			for _, code := range []string{"SSIS-497", "SSIS-001"} {
				movie, err := scrape.LookupJavByCode(t.Context(), code, id)
				if err != nil {
					t.Errorf("%s: %v", code, err)
					continue
				}
				t.Logf("%s: actors=%d tags=%d duration=%d images=%d cover=%t studio=%t date=%d", code, len(movie.Actors), len(movie.Tags), movie.DurationMin, len(movie.SampleImages), movie.CoverURL != "", movie.Studio != "", movie.ReleaseUnix)
				hasTitle := movie.Title != "" || (id == scrape.ProviderAirAV && movie.ZhTitle != "")
				if movie.Code != code || !hasTitle || movie.CoverURL == "" || len(movie.Actors) == 0 || movie.ReleaseUnix == 0 {
					t.Errorf("incomplete result for %s", code)
				}
			}
		})
	}
}
