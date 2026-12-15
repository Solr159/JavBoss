package enrichment

import (
	"context"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// EnrichUncensoredStudios fills missing studio links, preferring English names.
// Only JAVs explicitly marked uncensored are eligible.
func EnrichUncensoredStudios(ctx context.Context) error {
	return enrichUncensoredStudios(ctx, scrape.LookupJavByCodeAndDate)
}

func enrichUncensoredStudios(ctx context.Context, lookup movieLookup) error {
	items, err := db.Default().ListJavsNeedingStudioNames(ctx)
	if err != nil {
		return err
	}
	shuffleCandidates(items)
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.IsUncensored == nil || !*item.IsUncensored {
			continue
		}
		if _, err := fillMovie(ctx, item, "studio", lookup); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Error("enrich studio id=%d: %v", item.ID, err)
		}
	}
	_, err = db.Default().UpdateMissingJavSeriesStudios(ctx)
	return err
}
