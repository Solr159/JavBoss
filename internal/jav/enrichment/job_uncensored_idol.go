package enrichment

import (
	"context"
	"errors"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/util"
)

// StartUncensoredIdolEnrichment periodically enriches uncensored JAV idols.
func StartUncensoredIdolEnrichment(ctx context.Context, interval time.Duration) {
	startPeriodicJob(ctx, interval, "uncensored jav idols", EnrichUncensoredIdols)
}

// EnrichUncensoredIdols fills missing idols through JPHoo, then AVSOX. FC2 uses AVSOX alone.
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
		if (item.IsUncensored != nil && *item.IsUncensored) != true {
			continue
		}
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		providers := []scrape.Provider{scrape.ProviderJPHoo, scrape.ProviderAvsox}
		if fc2, ok := util.NormalizeFC2Code(code); ok {
			code = fc2
			providers = []scrape.Provider{scrape.ProviderAvsox}
		}
		for _, provider := range providers {
			info, err := scrape.LookupJavByCodeAndDate(ctx, code, provider, item.ReleaseUnix)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				if !errors.Is(err, scrape.ErrNotFound) {
					logging.Error("lookup jav idols failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
				}
				continue
			}
			if info == nil {
				continue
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
				continue
			} else if updated {
				logging.Info("jav idols updated provider=%s id=%d code=%s", provider, item.ID, code)
			}
			// A valid result either filled the field or an existing value was preserved.
			break
		}
	}
	return nil
}
