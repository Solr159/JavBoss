package avshared

import (
	"strings"

	"javboss/internal/jav/scrape/internal/parseutil"
	"javboss/internal/jav/scrape/metadata"
)

// MovieSearchResult contains the fields common to Avmoo and AVSOX search hits.
type MovieSearchResult struct {
	MovieID     string `json:"movieId"`
	MovieFanHao string `json:"movieFanHao"`
	ReleaseDate string `json:"releaseDate"`
}

// A missing search date can still be verified on the detail page.
func (r MovieSearchResult) Matches(code string, normalize func(string) string, releaseUnix ...int64) bool {
	if strings.TrimSpace(r.MovieID) == "" || normalize(r.MovieFanHao) != normalize(code) {
		return false
	}
	if len(releaseUnix) == 0 {
		return true
	}
	date := parseutil.ParseDateUnix(r.ReleaseDate)
	return date == 0 || metadata.MatchesProviderReleaseDate(date, releaseUnix...)
}
