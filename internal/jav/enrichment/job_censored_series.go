package enrichment

import (
	"context"
	"errors"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// StartCensoredSeriesEnrichment periodically enriches censored JAV series.
func StartCensoredSeriesEnrichment(ctx context.Context, interval time.Duration) {
	startPeriodicJob(ctx, interval, "censored jav series", EnrichCensoredSeries)
}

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
	providers := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu, scrape.ProviderFreeJavBT}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.IsUncensored != nil && *item.IsUncensored {
			continue
		}
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		for _, provider := range providers {
			info, err := lookup(ctx, code, provider, item.ReleaseUnix)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				if !errors.Is(err, scrape.ErrNotFound) {
					logging.Error("lookup jav series failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
				}
				continue
			}
			if info == nil {
				continue
			}
			series := strings.TrimSpace(info.Series)
			if series == "" {
				if provider == scrape.ProviderAVBase {
					break
				}
				continue
			}
			if updated, err := db.Default().UpdateJavSeriesIfMissing(ctx, item, series); err != nil {
				logging.Error("update jav series failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
				if provider == scrape.ProviderAVBase {
					break
				}
				continue
			} else if updated {
				logging.Info("jav series updated provider=%s id=%d code=%s", provider, item.ID, code)
			}
			// A valid result either filled the field or an existing value was preserved.
			break
		}
	}
	return nil
}
