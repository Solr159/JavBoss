package task

import (
	"context"
	"errors"
	"strings"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
	"javboss/internal/util"
)

// resolve 先按候选顺序查本地库。全部未命中时才请求外部元数据并保存影片。
// 这里得到的影片 ID 供各文件分别关联，封面和缺失字段由后续 Complete 处理。
func (batch *Batch) resolve(ctx context.Context, job *models.JavScrapeMovieTask, codes []string, candidates util.JavCodeCandidates, shared *flight) error {
	recorder := steps{list: &job.Steps, flush: func() error { return shared.publish(job.Steps) }}
	for _, code := range codes {
		existing, err := batch.store.GetJavByCode(ctx, code)
		if err != nil {
			return err
		}
		if existing != nil {
			job.JavID, job.Code = existing.ID, existing.Code
			return recorder.record(models.JavScrapeStep{Name: "local", Status: "success", Data: map[string]any{"code": job.Code}})
		}
	}
	if err := recorder.record(models.JavScrapeStep{Name: "local", Status: "not_found"}); err != nil {
		return err
	}
	var info *scrape.JavInfo
	err := recorder.run(ctx, "metadata", func(ctx context.Context) (stepResult, error) {
		var lookupErr error
		info, lookupErr = scrape.ResolveJavByCodes(ctx, candidates)
		if lookupErr != nil {
			return stepResult{}, lookupErr
		}
		return stepResult{data: map[string]any{"code": info.Code, "title": info.Title}}, nil
	})
	// 区分没有匹配影片（unmatched）与查询出错（failed）。
	if errors.Is(err, scrape.ErrNotFound) {
		return errUnmatched
	}
	if err != nil {
		return err
	}
	return recorder.run(ctx, "save", func(ctx context.Context) (stepResult, error) {
		movie, saveErr := batch.store.CreateScanJav(ctx, info)
		if saveErr != nil {
			return stepResult{}, saveErr
		}
		job.JavID, job.Code = movie.ID, movie.Code
		return stepResult{data: map[string]any{"code": job.Code}}, nil
	})
}

// FC2 番号有多种写法，直接比较失败后再比较规范化结果。
func matchesJavCode(linked, candidate string) bool {
	if strings.EqualFold(strings.TrimSpace(linked), candidate) {
		return true
	}
	fc2, ok := util.NormalizeFC2Code(candidate)
	if !ok {
		return false
	}
	current, ok := util.NormalizeFC2Code(linked)
	return ok && current == fc2
}

// 手动指定的番号优先于文件名。普通手动番号同时参与有码和无码查询。
func javScrapeCodesForVideo(filename, forcedCode string) util.JavCodeCandidates {
	forcedCode = strings.TrimSpace(forcedCode)
	if fc2, ok := util.NormalizeFC2Code(forcedCode); ok {
		return util.JavCodeCandidates{FC2: []string{fc2}}
	}
	if forcedCode != "" {
		return util.JavCodeCandidates{Censored: []string{forcedCode}, Uncensored: []string{forcedCode}}
	}
	return util.ExtractJavCodeCandidates(filename)
}

func forcedJavScrapeCode(override string) string {
	override = util.NormalizeJavScrapeOverride(override)
	if override == "" || override == models.JavScrapeOverrideSkip {
		return ""
	}
	return strings.TrimPrefix(override, models.JavScrapeOverrideManualPrefix)
}
