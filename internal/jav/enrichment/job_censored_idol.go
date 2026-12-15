package enrichment

import (
	"context"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// EnrichCensoredIdols fills missing idols through AVBASE. Only a matching movie without actors falls back to FreeJavBT.
// Unknown censor states are treated as censored.
func EnrichCensoredIdols(ctx context.Context) error {
	return enrichCensoredIdols(ctx, scrape.LookupJavByCodeAndDate)
}

func enrichCensoredIdols(ctx context.Context, lookup movieLookup) error {
	items, err := db.Default().ListJavsMissingIdols(ctx)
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
		if _, err := fillMovie(ctx, item, "idols", lookup); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Error("enrich idols id=%d: %v", item.ID, err)
		}
	}
	return nil
}
