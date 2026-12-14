package enrichment

import (
	"context"
	"errors"
	"strings"
	"sync"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

func lookupStudioName(ctx context.Context, item db.JavEnrichmentItem, provider scrape.Provider, lookup movieLookup) string {
	code := strings.TrimSpace(item.Code)
	if code == "" || ctx.Err() != nil {
		return ""
	}
	info, err := lookup(ctx, code, provider, item.ReleaseUnix)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, scrape.ErrNotFound) {
			logging.Error("lookup jav studio failed provider=%s id=%d code=%s err=%v", provider, item.ID, code, err)
		}
		return ""
	}
	if info == nil {
		return ""
	}
	return strings.TrimSpace(info.Studio)
}

func enrichJavStudio(ctx context.Context, item db.JavEnrichmentItem, providers []scrape.Provider, lookup movieLookup) error {
	// Each provider writes its own slot so name priority is independent of
	// response order. Only one movie's providers are in flight at a time.
	names := make([]string, len(providers))
	var pending sync.WaitGroup
	for i, provider := range providers {
		pending.Add(1)
		go func() {
			defer pending.Done()
			names[i] = lookupStudioName(ctx, item, provider, lookup)
		}()
	}
	pending.Wait()
	return saveStudioNames(ctx, item, names)
}

func saveStudioNames(ctx context.Context, item db.JavEnrichmentItem, names []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if updated, err := db.Default().ReconcileJavStudioNames(ctx, item, names); err != nil {
		return err
	} else if updated {
		logging.Info("jav studio names reconciled id=%d code=%s names=%q", item.ID, item.Code, names)
	}
	return nil
}
