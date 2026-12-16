package task

import (
	"context"
	"errors"
	"fmt"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
)

// enrich 是关联完成后的入口。同一影片的多个文件按 JavID 共享一次 fill。
// 全库补全没有文件位置，因此无需同步文件任务进度。
func (batch *Batch) enrich(ctx context.Context, fileTask *models.JavScrapeFileTask) (string, error) {
	key := fmt.Sprintf("movie:%d", fileTask.JavID)
	var file *models.JavScrapeFileTask
	if fileTask.LocationID != 0 {
		file = fileTask
	}
	movie := models.JavScrapeMovieTask{JavID: fileTask.JavID, Code: fileTask.Code}
	job, err := batch.shared(ctx, key, movie, file, func(work context.Context, task *models.JavScrapeMovieTask, _ *flight) error {
		return batch.fill(work, task)
	})
	return job.Status, err
}

// fill 重新读取影片，防止排队期间番号已被修改。先等待封面步骤结束，再申请元数据并发名额。
func (batch *Batch) fill(ctx context.Context, task *models.JavScrapeMovieTask) error {
	movie, err := batch.store.ScrapeMovie(ctx, task.JavID)
	if err != nil {
		return err
	}
	if movie.Code != task.Code {
		return errors.New("movie code changed during scrape")
	}
	recorder := steps{
		list:  &task.Steps,
		flush: func() error { return progress(batch.store.SaveMovieTask(task)) },
	}
	work := movieSteps{steps: recorder, movie: movie, batch: batch}

	coverErr := batch.downloadCover(ctx, task, recorder)
	work.recordFailure(coverErr)
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := batch.enterStage(ctx, task, metadataSlots); err != nil {
		return err
	}
	defer func() { <-metadataSlots }()

	if err := work.runMetadata(ctx); err != nil {
		return err
	}
	if work.partial {
		task.Status = "partial"
	}
	return ctx.Err()
}

type movieSteps struct {
	steps   steps
	movie   db.ScrapeMovie
	batch   *Batch
	partial bool
}

// 厂商和系列都可能在本轮刚补齐。用每一步的返回值判断能否建立关联，最后独立补全演员。
func (work *movieSteps) runMetadata(ctx context.Context) error {
	hasStudio, err := work.fillField(ctx, "studio", work.movie.StudioID != nil)
	if err != nil {
		return err
	}

	hasSeries, err := work.fillField(ctx, "series", work.movie.SeriesID != nil)
	if err != nil {
		return err
	}

	// 已有英文系列也可以关联厂商，但仍应尝试补全缺失的原文系列。
	hasSeries = hasSeries || work.movie.SeriesEnID != nil
	if err := work.linkSeries(ctx, hasSeries, hasStudio); err != nil {
		return err
	}

	_, err = work.fillField(ctx, "idols", work.movie.HasIdols)
	return err
}

// 查无结果只记为 not_found。其他步骤错误会让影片标记为 partial，后续步骤仍可继续。
func (work *movieSteps) recordFailure(err error) {
	if err != nil && !errors.Is(err, scrape.ErrNotFound) {
		work.partial = true
	}
}

// 未启用封面服务或已有封面时跳过。否则由 cover.Ensure 按番号查找并下载封面。
// 若 API 已触发同一番号的下载，这里会等待该下载完成。具体逻辑见 internal/jav/scrape/cover/queue.go。
func (batch *Batch) downloadCover(ctx context.Context, task *models.JavScrapeMovieTask, recorder steps) error {
	if !cover.Enabled() {
		return recorder.skip("cover", "disabled")
	}
	if cover.Exists(task.Code) {
		return recorder.skip("cover", "exists")
	}
	if err := batch.enterStage(ctx, task, coverSlots); err != nil {
		return err
	}
	defer func() { <-coverSlots }()
	return recorder.run(ctx, "cover", func(ctx context.Context) (stepResult, error) {
		return stepResult{data: map[string]any{"code": task.Code}}, cover.Ensure(ctx, task.Code)
	})
}
