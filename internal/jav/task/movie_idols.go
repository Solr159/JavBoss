package task

import (
	"context"
	"errors"
	"strings"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/util"
)

func (batch *Batch) fillIdols(ctx context.Context, item db.JavEnrichmentItem, lookup movieLookup) (map[string]any, error) {
	code := strings.TrimSpace(item.Code)
	var providers []scrape.Provider
	if fc2, ok := util.NormalizeFC2Code(code); ok {
		code = fc2
		providers = scrape.FC2Providers()
	} else if isUncensored(item) {
		providers = []scrape.Provider{scrape.ProviderAvsox, scrape.ProviderFreeJavBT}
	} else {
		providers = []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderFreeJavBT}
	}

	var failure error
	for _, provider := range providers {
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
			// 有码影片只有在 AVBase 匹配成功但没有有效演员名时才继续查 FreeJavBT。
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
		// 写入时再次检查演员关联，避免覆盖查询期间的手动编辑。
		updated, err := batch.store.AppendJavIdolsIfMissingForProvider(ctx, item, names, provider)
		if err != nil || !updated {
			return nil, err
		}
		return map[string]any{"actors": names}, nil
	}
	return nil, failure
}
