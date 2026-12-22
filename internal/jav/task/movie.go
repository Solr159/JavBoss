package task

import (
	"context"
	"errors"
	"sync"

	"gorm.io/gorm"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
)

// 两阶段共用影片锁和步骤记录。排队期间只保留后续工作，不占用封面协程。
func (batch *Batch) prepareMovie(ctx context.Context, key string, job models.JavScrapeMovieTask, shared *flight) {
	release, err := acquireMovie(ctx, job.JavID)
	// 影片任务只有一行，第一次保存排队状态前先读取上次的补全结果。
	var previous models.JavScrapeMovieTask
	if err == nil && batch.SkipExistingEnrichment {
		previous, err = batch.store.MovieTask(ctx, job.JavID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = nil
		} else if err != nil {
			release()
			shared.cancel()
			shared.finish(key, job, err)
			return
		}
	}
	// 获得影片锁后立即登记排队状态，让重试检查覆盖等待封面名额的时间。
	queue := func() error {
		job.Status = "pending"
		return progress(batch.store.SaveMovieTask(&job))
	}
	if err == nil {
		err = queue()
	}
	var work *movieSteps
	if err == nil {
		err = runMovieStage(ctx, coverSlots, shared.coverStarted, func() error {
			job.Status = "running"
			job.Started = now()
			if err := progress(batch.store.SaveMovieTask(&job)); err != nil {
				return err
			}
			var coverErr error
			work, coverErr = batch.fillCover(ctx, &job)
			return coverErr
		})
	}
	if err == nil {
		err = queue()
	}
	finish := func(err error) {
		defer shared.cancel()
		finishMovie(&job, err)
		if release != nil {
			defer release()
			if saveErr := progress(batch.store.SaveMovieTask(&job)); saveErr != nil {
				err = saveErr
			}
		}
		shared.finish(key, job, err)
	}
	if err != nil {
		finish(err)
		return
	}
	// 只有成功交接才允许文件进入补全队列。多个批次共享同一次启动。
	shared.startMetadata = sync.OnceFunc(func() {
		go func() {
			finish(runMovieStage(ctx, metadataSlots, shared.metadataStarted, func() error {
				return work.fillMetadata(ctx, &job, &previous)
			}))
		}()
	})
	close(shared.metadataReady)
}

func (batch *Batch) fillCover(ctx context.Context, task *models.JavScrapeMovieTask) (*movieSteps, error) {
	if _, err := batch.currentMovie(ctx, task); err != nil {
		return nil, err
	}
	recorder := steps{
		list:  &task.Steps,
		flush: func() error { return progress(batch.store.SaveMovieTask(task)) },
	}
	work := &movieSteps{steps: recorder, batch: batch}
	work.recordFailure(batch.downloadCover(ctx, task, recorder))
	return work, ctx.Err()
}

// 两个阶段都可能排队，开始时重新核对番号并读取最新的手动编辑。
func (batch *Batch) currentMovie(ctx context.Context, task *models.JavScrapeMovieTask) (db.ScrapeMovie, error) {
	movie, err := batch.store.ScrapeMovie(ctx, task.JavID)
	if err == nil && movie.Code != task.Code {
		err = errors.New("movie code changed during scrape")
	}
	return movie, err
}

// 封面每轮单独检查。只复用已结束的补全步骤，避免沿用已经恢复的封面错误。
func (work *movieSteps) reuseMetadata(task, previous *models.JavScrapeMovieTask) bool {
	if previous.Finished == 0 || (previous.Status != "success" && previous.Status != "partial" && previous.Status != "failed") {
		return false
	}
	// 补上发行日期后，原先因缺少日期而跳过的字段可以查询了。
	if work.movie.ReleaseUnix > 0 {
		for _, step := range previous.Steps {
			if step.SkipReason == "undated" {
				return false
			}
		}
	}
	reused := false
	for _, step := range previous.Steps {
		switch step.Name {
		case "studio", "series", "series_studio", "idols":
			step.Reused = true
			task.Steps = append(task.Steps, step)
			reused = true
			if step.Status == "failed" {
				work.partial = true
			}
		}
	}
	if reused && previous.Status == "failed" {
		task.Status, task.Error = previous.Status, previous.Error
	}
	return reused
}

func (work *movieSteps) fillMetadata(ctx context.Context, task, previous *models.JavScrapeMovieTask) error {
	movie, err := work.batch.currentMovie(ctx, task)
	if err != nil {
		return err
	}
	work.movie = movie
	task.Status = "running"
	if !work.reuseMetadata(task, previous) {
		if err := work.runMetadata(ctx); err != nil {
			return err
		}
	}
	if work.partial && task.Status != "failed" {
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

	var hasSeries bool
	if work.movie.NoSeries {
		err = work.steps.skip("series", "confirmed_no_series")
	} else {
		hasSeries, err = work.fillField(ctx, "series", work.movie.SeriesID != nil)
	}
	if err != nil {
		return err
	}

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
// 并发刮削同一番号时共享正在进行的封面下载。
func (batch *Batch) downloadCover(ctx context.Context, task *models.JavScrapeMovieTask, recorder steps) error {
	if !cover.Enabled() {
		return recorder.skip("cover", "disabled")
	}
	if cover.Exists(task.Code) {
		return recorder.skip("cover", "exists")
	}
	return recorder.run(ctx, "cover", func(ctx context.Context) (stepResult, error) {
		return stepResult{data: map[string]any{"code": task.Code}}, cover.Ensure(ctx, task.Code)
	})
}
