package enrichment

import (
	"context"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// EnrichCensoredSeries accepts a matching AVBASE movie even when it has no series.
// On a miss or lookup error, try JavMenu, then FreeJavBT.
// Unknown censor states are treated as censored.
func EnrichCensoredSeries(ctx context.Context) error {
	return enrichCensoredSeries(ctx, scrape.LookupJavByCodeAndDate)
}

func enrichCensoredSeries(ctx context.Context, lookup movieLookup) error {
	items, err := db.Default().ListJavsMissingSeries(ctx)
	if err != nil {
		return err
	}
	shuffleCandidates(items)
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.IsUncensored != nil && *item.IsUncensored {
			continue
		}
		if _, err := fillMovie(ctx, item, "series", lookup); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Error("enrich series id=%d: %v", item.ID, err)
		}
	}
	return nil
}
