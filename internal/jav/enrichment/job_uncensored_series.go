package enrichment

import (
	"context"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// EnrichUncensoredSeries fills missing series through AVSOX.
// Only JAVs explicitly marked uncensored are eligible.
func EnrichUncensoredSeries(ctx context.Context) error {
	items, err := db.Default().ListJavsMissingSeries(ctx)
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
		if _, err := fillMovie(ctx, item, "series", scrape.LookupJavByCodeAndDate); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Error("enrich series id=%d: %v", item.ID, err)
		}
	}
	return nil
}
