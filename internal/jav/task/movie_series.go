package task

import (
	"context"
	"errors"
	"strings"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/util"
)

func (batch *Batch) fillSeries(ctx context.Context, item db.JavEnrichmentItem, lookup movieLookup) (map[string]any, error) {
	code := strings.TrimSpace(item.Code)
	var providers []scrape.Provider
	if fc2, ok := util.NormalizeFC2Code(code); ok {
		code = fc2
		providers = scrape.FC2Providers()
	} else if isUncensored(item) {
		providers = []scrape.Provider{scrape.ProviderAvsox}
	} else {
		providers = []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu, scrape.ProviderFreeJavBT}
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
			continue
		}

		series := strings.TrimSpace(info.Series)
		if series == "" {
			// 只有 AVBase 匹配到影片且系列为空时，才确认无系列。
			if provider != scrape.ProviderAVBase {
				continue
			}
			updated, err := batch.store.ConfirmJavNoSeriesIfMissing(ctx, item)
			if err != nil || !updated {
				return nil, err
			}
			return map[string]any{"no_series": true}, nil
		}
		updated, err := batch.store.UpdateJavSeriesIfMissing(ctx, item, series)
		if err != nil || !updated {
			return nil, err
		}
		return map[string]any{"series": series}, nil
	}
	return nil, failure
}

// 按影片 ID 读取最新关联，为尚未指定厂商的系列补上厂商。
func (batch *Batch) linkSeriesStudio(ctx context.Context, movieID int64) (stepResult, error) {
	link, err := batch.store.LinkScanSeries(ctx, movieID)
	if err != nil {
		return stepResult{}, err
	}
	if link == nil {
		return stepResult{skipReason: "series_has_studio"}, nil
	}
	return stepResult{data: map[string]any{"studio": link.Studio, "series": link.Name}}, nil
}
