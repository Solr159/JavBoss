package task

import (
	"context"
	"errors"
	"strings"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/util"
)

func (b *Batch) fillIdols(ctx context.Context, item db.JavEnrichmentItem, uncensored bool, lookup movieLookup) (map[string]any, error) {
	code := strings.TrimSpace(item.Code)
	primary := scrape.ProviderAVBase
	if uncensored {
		primary = scrape.ProviderAvsox
		if fc2, ok := util.NormalizeFC2Code(code); ok {
			code = fc2
		}
	}

	var failure error
	for _, provider := range []scrape.Provider{primary, scrape.ProviderFreeJavBT} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := lookup(ctx, code, provider, item.ReleaseUnix)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || info == nil {
			if err != nil && !errors.Is(err, scrape.ErrNotFound) {
				failure = err
			}
			// AVBase must match the movie before we can try FreeJavBT for missing actors.
			if provider == scrape.ProviderAVBase {
				return nil, failure
			}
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
		updated, err := b.store.AppendJavIdolsIfMissingForProvider(ctx, item, names, provider)
		if err != nil || !updated {
			return nil, err
		}
		return map[string]any{"actors": names}, nil
	}
	return nil, failure
}
