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

func (work *movieSteps) runMetadata(ctx context.Context) error {
	hasStudio, err := work.fillField(ctx, "studio", work.movie.StudioID != nil)
	if err != nil {
		return err
	}

	hasSeries, err := work.fillField(ctx, "series", work.movie.SeriesID != nil)
	if err != nil {
		return err
	}

	hasSeries = hasSeries || work.movie.SeriesEnID != nil
	if err := work.linkSeries(ctx, hasSeries, hasStudio); err != nil {
		return err
	}

	_, err = work.fillField(ctx, "idols", work.movie.HasIdols)
	return err
}

// A failed lookup leaves the remaining metadata steps runnable.
func (work *movieSteps) recordFailure(err error) {
	if err != nil && !errors.Is(err, scrape.ErrNotFound) {
		work.partial = true
	}
}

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
