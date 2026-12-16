package task

import (
	"context"
	"fmt"
	"strings"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

type movieLookup func(context.Context, string, scrape.Provider, int64) (*scrape.JavInfo, error)

// An empty result means no metadata was written.
func (b *Batch) fillMovieMetadata(ctx context.Context, item db.JavEnrichmentItem, field string, lookup movieLookup) (map[string]any, error) {
	if strings.TrimSpace(item.Code) == "" || item.ReleaseUnix <= 0 {
		return nil, nil
	}
	switch field {
	case "studio":
		return b.fillStudio(ctx, item, lookup)
	case "series":
		return b.fillSeries(ctx, item, lookup)
	case "idols":
		return b.fillIdols(ctx, item, lookup)
	default:
		return nil, fmt.Errorf("unsupported movie field %q", field)
	}
}

func isUncensored(item db.JavEnrichmentItem) bool {
	return item.IsUncensored != nil && *item.IsUncensored
}
