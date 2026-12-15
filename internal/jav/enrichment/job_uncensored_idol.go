package enrichment

import (
	"context"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// EnrichUncensoredIdols fills missing idols through AVSOX, then FreeJavBT.
// Only JAVs explicitly marked uncensored are eligible.
func EnrichUncensoredIdols(ctx context.Context) error {
	items, err := db.Default().ListJavsMissingIdols(ctx)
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
		if _, err := fillMovie(ctx, item, "idols", scrape.LookupJavByCodeAndDate); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Error("enrich idols id=%d: %v", item.ID, err)
		}
	}
	return nil
}
