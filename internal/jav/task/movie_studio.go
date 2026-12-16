package task

import (
	"context"
	"errors"
	"strings"
	"sync"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

func (b *Batch) fillStudio(ctx context.Context, item db.JavEnrichmentItem, uncensored bool, lookup movieLookup) (map[string]any, error) {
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
	if uncensored {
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
	updated, err := b.store.ReconcileJavStudioNames(ctx, item, names[:])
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
