//go:build integration

package scrape_test

import (
	"errors"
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

func TestAVBaseActressLive(t *testing.T) {
	info, err := scrape.LookupActressByCode(t.Context(), "SSIS-497", scrape.ProviderAVBase)
	if err != nil {
		t.Fatal(err)
	}
	if info == nil || info.JapaneseName == "" || info.ProfileURL == "" || info.HeightCM == 0 || info.BirthDate == 0 {
		t.Fatalf("incomplete AVBase profile: %+v", info)
	}
	if _, err := scrape.LookupActressByCode(t.Context(), "SSIS-001", scrape.ProviderAVBase); !errors.Is(err, scrape.ErrNotFound) {
		t.Fatalf("multiple actresses: %v", err)
	}
}

func TestAVBaseActressByNameLive(t *testing.T) {
	info, err := scrape.LookupActressByJapaneseName(t.Context(), "伊賀まこ", scrape.ProviderAVBase)
	if err != nil {
		t.Fatal(err)
	}
	if info == nil || info.JapaneseName != "伊賀まこ" || info.HeightCM == 0 || info.BirthDate == 0 || info.ProfileURL != "https://www.avbase.net/talents/%E4%BC%8A%E8%B3%80%E3%81%BE%E3%81%93" {
		t.Fatalf("unexpected AVBase profile: %+v", info)
	}
}
