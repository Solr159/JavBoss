package enrichment

import (
	"context"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// StartCensoredStudioEnrichment periodically enriches censored JAV studios.
func StartCensoredStudioEnrichment(ctx context.Context, interval time.Duration) {
	startPeriodicJob(ctx, interval, "censored jav studios", EnrichCensoredStudios)
}

// EnrichCensoredStudios reconciles studio names, preferring English canonical names.
// Unknown censor states are treated as censored.
func EnrichCensoredStudios(ctx context.Context) error {
	return enrichCensoredStudios(ctx, scrape.LookupJavByCodeAndDate)
}

func enrichCensoredStudios(ctx context.Context, lookup movieLookup) error {
	items, err := db.Default().ListJavsNeedingStudioNames(ctx)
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
		name := lookupStudioName(ctx, item, scrape.ProviderJavDatabase, lookup)
		if !db.IsEnglishStudioName(name) {
			fallback := lookupStudioName(ctx, item, scrape.ProviderR18Dev, lookup)
			if name == "" || db.IsEnglishStudioName(fallback) {
				name = fallback
			}
		}
		if err := saveStudioNames(ctx, item, []string{name}); err != nil {
			return err
		}
	}
	_, err = db.Default().UpdateMissingJavSeriesStudios(ctx)
	return err
}
