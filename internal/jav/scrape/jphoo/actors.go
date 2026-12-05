package jphoo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"javboss/internal/jav/scrape/metadata"
)

func (p *JPHooClient) resolveActors(ctx context.Context, movieURL, code string, expected int) ([]string, error) {
	// Keep the same work ID: the English page exposes Japanese original names.
	englishURL := baseURL + "/en/" + strings.TrimPrefix(movieURL, baseURL+localePath+"/")
	doc, err := p.fetch(ctx, englishURL)
	if err != nil {
		// A missing translated page does not mean the movie is missing.
		if errors.Is(err, metadata.ErrNotFound) {
			return nil, fmt.Errorf("jphoo: english work page missing")
		}
		return nil, err
	}
	if lang, _ := doc.Find("html").Attr("lang"); lang != "en" {
		return nil, fmt.Errorf("jphoo: expected english work page")
	}
	info, err := parseMovie(doc, englishURL, code)
	if errors.Is(err, metadata.ErrNotFound) {
		return nil, fmt.Errorf("jphoo: english work identifier mismatch")
	}
	if err != nil {
		return nil, err
	}
	if len(info.Actors) != expected {
		return nil, fmt.Errorf("jphoo: inconsistent cast: english has %d actors, zh-TW has %d", len(info.Actors), expected)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Return the entire cast together; partial results prevent missing-idol retries.
	return info.Actors, nil
}
