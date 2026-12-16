package task

import (
	"context"
	"errors"
	"strings"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// 有码影片依次尝试 AVBase、JavMenu 和 FreeJavBT，无码影片只查 Avsox。
func (batch *Batch) fillSeries(ctx context.Context, item db.JavEnrichmentItem, lookup movieLookup) (map[string]any, error) {
	providers := []scrape.Provider{scrape.ProviderAVBase, scrape.ProviderJavMenu, scrape.ProviderFreeJavBT}
	if isUncensored(item) {
		providers = []scrape.Provider{scrape.ProviderAvsox}
	}

	code := strings.TrimSpace(item.Code)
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
			// AVBase 已匹配影片但系列为空时停止查询。未匹配或查询出错时才尝试后续来源。
			if provider == scrape.ProviderAVBase {
				return nil, nil
			}
			continue
		}
		updated, err := batch.store.UpdateJavSeriesIfMissing(ctx, item, series)
		if err != nil || !updated {
			return nil, err
		}
		return map[string]any{"series": series}, nil
	}
	return nil, failure
}

// 按影片 ID 读取最新关联，为尚未指定厂商的原文系列和英文系列补上厂商。
func (batch *Batch) linkSeriesStudio(ctx context.Context, movieID int64) (stepResult, error) {
	links, err := batch.store.LinkScanSeries(ctx, movieID)
	if err != nil {
		return stepResult{}, err
	}
	if len(links) == 0 {
		return stepResult{skipReason: "series_has_studio"}, nil
	}
	data := map[string]any{"studio": links[0].Studio}
	for _, link := range links {
		if link.IsEnglish {
			data["series_en"] = link.Name
		} else {
			data["series"] = link.Name
		}
	}
	return stepResult{data: data}, nil
}
