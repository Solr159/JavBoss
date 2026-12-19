package task

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
)

// 全库补全直接执行两个阶段，目录扫描把第二阶段交给独立的工作协程。
func (batch *Batch) enrich(ctx context.Context, file *models.JavScrapeFileTask) (string, error) {
	finish, err := batch.prepareCover(ctx, file)
	if err != nil {
		return "", err
	}
	return finish()
}

// prepareCover 等待共享影片的封面步骤。调用方必须执行返回的函数以结束订阅。
func (batch *Batch) prepareCover(ctx context.Context, file *models.JavScrapeFileTask) (func() (string, error), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if file.JavID == 0 {
		return nil, errors.New("missing movie ID")
	}
	key := fmt.Sprintf("movie:%d", file.JavID)
	job := models.JavScrapeMovieTask{JavID: file.JavID, Code: file.Code}
	shared := batch.subscribe(ctx, key, &job, nil)
	if file.LocationID != 0 {
		if err := progress(batch.store.SaveFileTask(file)); err != nil {
			batch.unsubscribe(key, shared)
			return nil, err
		}
	}
	select {
	case <-ctx.Done():
		batch.unsubscribe(key, shared)
		return nil, ctx.Err()
	case <-shared.coverDone:
	}
	return func() (string, error) {
		defer batch.unsubscribe(key, shared)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		shared.startMetadata()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-shared.done:
			return shared.result.Status, shared.err
		}
	}, nil
}

// 两阶段共用影片锁和步骤记录。排队期间只保留后续工作，不占用封面协程。
func (batch *Batch) prepareMovie(ctx context.Context, key string, job models.JavScrapeMovieTask, shared *flight) {
	release, err := acquireMovie(ctx, job.JavID)
	if err == nil {
		job.Started = now()
		err = progress(batch.store.SaveMovieTask(&job))
	}
	var work *movieSteps
	if err == nil {
		work, err = batch.fillCover(ctx, &job)
	}
	if err == nil {
		job.Status = "pending"
		err = progress(batch.store.SaveMovieTask(&job))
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
		shared.startMetadata = func() {}
	} else {
		// 多个批次都能接手元数据，最后一个订阅者取消时也会调用此函数收尾。
		shared.startMetadata = sync.OnceFunc(func() {
			go func() { finish(work.fillMetadata(ctx, &job)) }()
		})
	}
	close(shared.coverDone)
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

func (work *movieSteps) fillMetadata(ctx context.Context, task *models.JavScrapeMovieTask) error {
	select {
	case metadataSlots <- struct{}{}:
		defer func() { <-metadataSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	movie, err := work.batch.currentMovie(ctx, task)
	if err != nil {
		return err
	}
	work.movie = movie
	task.Status = "running"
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
	if err := batch.enterStage(ctx, task, coverSlots); err != nil {
		return err
	}
	defer func() { <-coverSlots }()
	return recorder.run(ctx, "cover", func(ctx context.Context) (stepResult, error) {
		return stepResult{data: map[string]any{"code": task.Code}}, cover.Ensure(ctx, task.Code)
	})
}
