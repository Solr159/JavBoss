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

// StartCensoredIdolEnrichment periodically enriches censored JAV idols.
func StartCensoredIdolEnrichment(ctx context.Context, interval time.Duration) {
	startPeriodicJob(ctx, interval, "censored jav idols", EnrichCensoredIdols)
}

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
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		for _, provider := range []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderFreeJavBT} {
			info, err := lookup(ctx, code, provider, item.ReleaseUnix)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				if !errors.Is(err, scrape.ErrNotFound) {
					logging.Error("lookup jav idols failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
				}
				break
			}
			if info == nil {
				break
			}
			var names []string
			for _, name := range info.Actors {
				if name = strings.TrimSpace(name); name != "" {
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				continue
			}
			if updated, err := db.Default().AppendJavIdolsIfMissingForProvider(ctx, item, names, provider); err != nil {
				logging.Error("update jav idols failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
			} else if updated {
				logging.Info("jav idols updated provider=%s id=%d code=%s", provider, item.ID, code)
			}
			break
		}
	}
	return nil
}
