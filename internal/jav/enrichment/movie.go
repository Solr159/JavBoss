package enrichment

import (
	"context"
	"errors"
	"strings"
	"sync"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/util"
)

// FillMovie uses the same release-date checks and provider fallbacks for scans
// and explicit library maintenance. An empty result means no field was written.
func FillMovie(ctx context.Context, item db.JavEnrichmentItem, field string) (map[string]any, error) {
	return fillMovie(ctx, item, field, scrape.LookupJavByCodeAndDate)
}

func fillMovie(ctx context.Context, item db.JavEnrichmentItem, field string, lookup movieLookup) (map[string]any, error) {
	unc := item.IsUncensored != nil && *item.IsUncensored
	code := strings.TrimSpace(item.Code)
	if code == "" || item.ReleaseUnix <= 0 {
		return nil, nil
	}
	if field == "studio" {
		return fillStudio(ctx, item, unc, lookup)
	}
	providers := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu, scrape.ProviderFreeJavBT}
	if unc {
		providers = []scrape.Provider{scrape.ProviderAvsox}
	}
	if field == "idols" {
		providers = []scrape.Provider{providers[0], scrape.ProviderFreeJavBT}
		if fc2, ok := util.NormalizeFC2Code(code); unc && ok {
			code = fc2
		}
	}
	var failure error
	for _, p := range providers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := lookup(ctx, code, p, item.ReleaseUnix)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || info == nil {
			if err != nil && !errors.Is(err, scrape.ErrNotFound) {
				failure = err
			}
			// Only a matching AVBase movie with no actors permits fallback.
			if field == "idols" && !unc {
				break
			}
			continue
		}
		var updated bool
		var data map[string]any
		if field == "idols" {
			var names []string
			for _, name := range info.Actors {
				if n := strings.TrimSpace(name); n != "" {
					names = append(names, n)
				}
			}
			if len(names) == 0 {
				continue
			}
			data = map[string]any{"actors": names}
			updated, err = db.Default().AppendJavIdolsIfMissingForProvider(ctx, item, names, p)
		} else {
			value := strings.TrimSpace(info.Series)
			if value == "" {
				if p == scrape.ProviderAVBase {
					return nil, nil
				}
				continue
			}
			data = map[string]any{"series": value}
			updated, err = db.Default().UpdateJavSeriesIfMissing(ctx, item, value)
		}
		if err != nil {
			return nil, err
		}
		if !updated {
			return nil, nil
		}
		return data, nil
	}
	return nil, failure
}

// Standalone series jobs have no subsequent series_studio task step.
func fillStandaloneSeries(ctx context.Context, item db.JavEnrichmentItem, lookup movieLookup) error {
	data, err := fillMovie(ctx, item, "series", lookup)
	if err != nil || len(data) == 0 {
		return err
	}
	_, err = db.Default().LinkScanSeries(ctx, item.ID)
	return err
}

func fillStudio(ctx context.Context, item db.JavEnrichmentItem, unc bool, lookup movieLookup) (map[string]any, error) {
	var names [2]string
	var errs [2]error
	get := func(i int, p scrape.Provider) {
		info, err := lookup(ctx, item.Code, p, item.ReleaseUnix)
		if err != nil {
			if !errors.Is(err, scrape.ErrNotFound) {
				errs[i] = err
			}
			return
		}
		if info != nil {
			names[i] = strings.TrimSpace(info.Studio)
		}
	}
	if unc {
		var wg sync.WaitGroup
		wg.Go(func() { get(0, scrape.ProviderAvsox) })
		wg.Go(func() { get(1, scrape.ProviderJavBus) })
		wg.Wait()
	} else {
		get(0, scrape.ProviderJavDatabase)
		if ctx.Err() == nil && !db.IsEnglishStudioName(names[0]) {
			get(1, scrape.ProviderR18Dev)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	updated, err := db.Default().ReconcileJavStudioNames(ctx, item, names[:])
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, errors.Join(errs[:]...)
	}
	var studios []string
	for _, name := range names {
		if name != "" {
			studios = append(studios, name)
		}
	}
	return map[string]any{"studios": studios}, nil
}
