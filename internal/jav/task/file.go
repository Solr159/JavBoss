package task

import (
	"context"
	"errors"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

var errUnmatched = errors.New("no matching movie")
var linkSlots = make(chan struct{}, 8)

func (batch *Batch) Queue(locationID, videoID int64) (*models.JavScrapeFileTask, error) {
	task := &models.JavScrapeFileTask{
		DirectoryID: batch.row.DirectoryID,
		ScanID:      batch.ID(),
		Sequence:    batch.sequence.Add(1),
		LocationID:  locationID,
		VideoID:     videoID,
		Status:      "pending",
	}
	return task, progress(batch.store.QueueScrape(task))
}

// Run keeps individual retries synchronous through both stages.
func (batch *Batch) Run(task *models.JavScrapeFileTask) error {
	if err := batch.Link(task); err != nil || task.JavID == 0 {
		return err
	}
	return batch.Complete(task)
}

// Link hands successfully linked files back to the scanner for the movie queue.
func (batch *Batch) Link(task *models.JavScrapeFileTask) error {
	return batch.runStage(task, batch.link)
}

func (batch *Batch) Complete(task *models.JavScrapeFileTask) error {
	return batch.runStage(task, batch.complete)
}

func (batch *Batch) runStage(task *models.JavScrapeFileTask, run func(context.Context, *models.JavScrapeFileTask) error) (err error) {
	ctx, cancel := context.WithCancel(batch.ctx)
	defer cancel()
	active := &activeFile{scanID: task.ScanID, cancel: cancel}
	if !active.claim(task.ID) {
		return context.Canceled
	}
	defer active.release(task.ID)

	if batch.row.Trigger == "retry" {
		ctx = scrape.RefreshMovie(ctx)
	}
	defer func() {
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		finishFile(task, err)
		if saveErr := progress(batch.store.SaveFileTask(task)); saveErr != nil {
			err = saveErr
		}
	}()
	task.Status = "running"
	return run(ctx, task)
}

func (active *activeFile) claim(taskID int64) bool {
	coordinator.Lock()
	defer coordinator.Unlock()
	if prior := coordinator.tasks[taskID]; prior != nil {
		if prior.scanID > active.scanID {
			return false
		}
		prior.cancel()
	}
	coordinator.tasks[taskID] = active
	return true
}

func (active *activeFile) release(taskID int64) {
	coordinator.Lock()
	defer coordinator.Unlock()
	if coordinator.tasks[taskID] == active {
		delete(coordinator.tasks, taskID)
	}
}

func finishFile(task *models.JavScrapeFileTask, err error) {
	if errors.Is(err, context.Canceled) {
		task.Status = "canceled"
		if count := len(task.Steps); count > 0 && task.Steps[count-1].Status == "running" {
			task.Steps[count-1].Status = "canceled"
			task.Steps[count-1].Finished = now()
		}
	} else if err != nil {
		task.Error = displayError(err)
		task.Status = "failed"
		if errors.Is(err, errUnmatched) {
			task.Status = "unmatched"
		}
	}
	if task.Status != "pending" {
		task.Finished = now()
	}
}

func (batch *Batch) complete(ctx context.Context, task *models.JavScrapeFileTask) error {
	if _, err := batch.enrich(ctx, task); err != nil {
		// A saved movie error follows the shared job on subsequent retries.
		// Storage failures without a movie result belong to this file run.
		if ctx.Err() == nil {
			job, readErr := batch.store.MovieTask(ctx, task.JavID)
			if readErr != nil || job.Finished == 0 || job.Status != "failed" {
				return err
			}
		}
	}
	task.Status = "success"
	return ctx.Err()
}
