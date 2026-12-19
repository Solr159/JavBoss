package task

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sync"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

// steps 负责记录任务步骤。调用方通过 flush 决定将进度保存到数据库，还是同步给等待中的文件。
type steps struct {
	list  *[]models.JavScrapeStep
	flush func() error
}

// record 用于已经得到结果的步骤，例如文件检查、识别和跳过。
func (recorder steps) record(step models.JavScrapeStep) error {
	step.Started = now()
	step.Finished = step.Started
	*recorder.list = append(*recorder.list, step)
	return recorder.flush()
}

func (recorder steps) skip(name, reason string) error {
	return recorder.record(models.JavScrapeStep{Name: name, Status: "skipped", SkipReason: reason})
}

type stepResult struct {
	data       map[string]any
	skipReason string
}

// run 先发布 running 状态，再执行具体操作并记录结果。操作期间，各数据源的请求进度也会实时更新。
func (recorder steps) run(ctx context.Context, name string, runStep func(context.Context) (stepResult, error)) error {
	step := models.JavScrapeStep{Name: name, Status: "running", Started: now()}
	*recorder.list = append(*recorder.list, step)
	flush := func() error {
		(*recorder.list)[len(*recorder.list)-1] = step
		return recorder.flush()
	}
	if err := recorder.flush(); err != nil {
		return err
	}
	// 多个来源可能并发回调。完成步骤和处理回调共用一把锁，防止迟到的回调改写最终状态。
	var mu sync.Mutex
	finished := false
	ctx = scrape.WithObserver(ctx, func(event scrape.Attempt) {
		mu.Lock()
		defer mu.Unlock()
		if finished {
			return
		}
		recordAttempt(&step, models.ScrapeAttempt(event))
		flush()
	})
	result, err := runStep(ctx)
	mu.Lock()
	defer mu.Unlock()
	finished = true
	err = finishStep(ctx, &step, result, err)
	if saveErr := flush(); saveErr != nil {
		return saveErr
	}
	return err
}

// 已发布的快照可能仍引用原切片。复制后再更新对应数据源、番号和匹配规则的请求状态。
func recordAttempt(step *models.JavScrapeStep, attempt models.ScrapeAttempt) {
	attempts := slices.Clone(step.Attempts)
	if attempt.Status == "running" {
		step.Attempts = append(attempts, attempt)
		return
	}
	for index, prior := range attempts {
		if prior.Provider == attempt.Provider && prior.Code == attempt.Code &&
			prior.CodeGroup == attempt.CodeGroup && prior.Status == "running" {
			attempts[index] = attempt
			step.Attempts = attempts
			return
		}
	}
}

// 任务取消优先于查询结果。未找到、查询失败和主动跳过分别记录，便于定位中断原因。
func finishStep(ctx context.Context, step *models.JavScrapeStep, result stepResult, err error) error {
	step.Finished = now()
	switch {
	case ctx.Err() != nil:
		step.Status = "canceled"
		err = ctx.Err()
	case errors.Is(err, scrape.ErrNotFound):
		step.Status = "not_found"
	case err != nil:
		step.Status = "failed"
		step.Error = displayError(err)
	case result.skipReason != "":
		step.Status = "skipped"
		step.SkipReason = result.skipReason
	default:
		step.Status = "success"
		step.Data = result.data
	}
	return err
}

// HTTP 错误可能包含带签名的图片地址，保存错误信息前应隐藏 URL。
var requestURL = regexp.MustCompile(`(?i)https?://[^[:space:]"]+`)

func displayError(err error) string {
	return requestURL.ReplaceAllString(err.Error(), "[URL]")
}
