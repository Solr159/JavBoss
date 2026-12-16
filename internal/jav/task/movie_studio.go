package task

import (
	"context"
	"errors"
	"strings"
	"sync"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
)

// 无码影片并发查询 Avsox 和 JavBus，按固定位置保存结果，避免返回顺序影响选择。
// 有码影片先查 JavDatabase，未取得英文厂商名时再查 R18Dev。
func (batch *Batch) fillStudio(ctx context.Context, item db.JavEnrichmentItem, lookup movieLookup) (map[string]any, error) {
	var names [2]string
	var errs [2]error
	lookupStudio := func(index int, provider scrape.Provider) {
		info, err := lookup(ctx, item.Code, provider, item.ReleaseUnix)
		if err != nil {
			if !errors.Is(err, scrape.ErrNotFound) {
				errs[index] = err
			}
			return
		}
		if info != nil {
			names[index] = strings.TrimSpace(info.Studio)
		}
	}
	if isUncensored(item) {
		var wg sync.WaitGroup
		wg.Go(func() { lookupStudio(0, scrape.ProviderAvsox) })
		wg.Go(func() { lookupStudio(1, scrape.ProviderJavBus) })
		wg.Wait()
	} else {
		lookupStudio(0, scrape.ProviderJavDatabase)
		if ctx.Err() == nil && !db.IsEnglishStudioName(names[0]) {
			lookupStudio(1, scrape.ProviderR18Dev)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// 将候选名称交给数据库层统一处理名称冲突。成功写入时，单个来源失败不影响本次结果。
	updated, err := batch.store.ReconcileJavStudioNames(ctx, item, names[:])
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
