package task

import (
	"context"
	"errors"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

var errUnmatched = errors.New("no matching movie")
var linkSlots = make(chan struct{}, 8)

// Queue 为文件位置登记待处理任务。实际入队和调度由目录扫描器负责。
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

// Run 用于单文件重试。只有关联成功并取得影片 ID 后才执行补全。
func (batch *Batch) Run(task *models.JavScrapeFileTask) error {
	if err := batch.Link(task); err != nil || task.JavID == 0 {
		return err
	}
	return batch.Complete(task)
}

// Link 执行文件关联阶段，建立关联后将任务留在 pending 状态，等待扫描器调用 Complete。
func (batch *Batch) Link(task *models.JavScrapeFileTask) error {
	return batch.runStage(task, batch.link)
}

// Complete 等待共享影片任务结束，再保存当前文件的最终状态。
func (batch *Batch) Complete(task *models.JavScrapeFileTask) error {
	return batch.runStage(task, batch.complete)
}

// runStage 统一处理两个阶段的执行权、取消和状态保存。先保存结果，再释放执行权。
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

// 同一文件任务只允许最新批次执行。旧批次即使较晚出队，也不能取消新批次。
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

// 被替换的任务退出时，不能移除后来接手的任务。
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
		// 已保存的影片失败记录由共享任务展示。没有对应失败记录时，错误归当前文件任务。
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
