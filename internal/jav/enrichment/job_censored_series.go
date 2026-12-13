package enrichment

import (
	"context"
	"errors"
	"fmt"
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
// Only a miss or lookup error falls back to JavMenu.
// The fallback probes JavDatabase for a series before extracting it from Avmoo.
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
	providers := []struct {
		name           string
		stopOnMovieHit bool
		lookup         func(context.Context, string, int64) (*scrape.JavInfo, error)
	}{
		{name: "avbase", stopOnMovieHit: true, lookup: func(ctx context.Context, code string, releaseUnix int64) (*scrape.JavInfo, error) {
			return lookup(ctx, code, scrape.ProviderAVBase, releaseUnix)
		}},
		{name: "javmenu", lookup: func(ctx context.Context, code string, releaseUnix int64) (*scrape.JavInfo, error) {
			return lookup(ctx, code, scrape.ProviderJavMenu, releaseUnix)
		}},
		{name: "javdatabase -> avmoo", lookup: func(ctx context.Context, code string, releaseUnix int64) (*scrape.JavInfo, error) {
			return lookupAvmooSeriesAfterJavDatabase(ctx, code, releaseUnix, lookup)
		}},
	}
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
			info, err := provider.lookup(ctx, code, item.ReleaseUnix)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				if !errors.Is(err, scrape.ErrNotFound) {
					logging.Error("lookup jav series failed provider=%s id=%d code=%s err=%v", provider.name, item.ID, code, err)
				}
				continue
			}
			if info == nil {
				continue
			}
			series := strings.TrimSpace(info.Series)
			if series == "" {
				if provider.stopOnMovieHit {
					break
				}
				continue
			}
			if updated, err := db.Default().UpdateJavSeriesIfMissing(ctx, item, series); err != nil {
				logging.Error("update jav series failed provider=%s id=%d code=%s err=%v", provider.name, item.ID, code, err)
				if provider.stopOnMovieHit {
					break
				}
				continue
			} else if updated {
				logging.Info("jav series updated provider=%s id=%d code=%s", provider.name, item.ID, code)
			}
			// A valid result either filled the field or an existing value was preserved.
			break
		}
	}
	return nil
}

// JavDatabase only confirms that a series exists. Persist the series from Avmoo,
// never the English probe result.
func lookupAvmooSeriesAfterJavDatabase(ctx context.Context, code string, releaseUnix int64, lookup movieLookup) (*scrape.JavInfo, error) {
	info, err := lookup(ctx, code, scrape.ProviderJavDatabase, releaseUnix)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, fmt.Errorf("probe javdatabase series: %w", err)
	}
	if info == nil || strings.TrimSpace(info.Series) == "" {
		return nil, nil
	}
	info, err = lookup(ctx, code, scrape.ProviderAvmoo, releaseUnix)
	if err != nil {
		return nil, fmt.Errorf("lookup avmoo series: %w", err)
	}
	return info, nil
}
