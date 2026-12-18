package task

import (
	"context"
	"errors"
	"sync"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

var errUnmatched = errors.New("no matching movie")
var linkSlots = make(chan struct{}, 8)

type activeFile struct {
	cancel context.CancelFunc
}

// 同步目录入队和阶段认领，避免在检查归属和登记执行者之间替换任务。
// 不持锁执行刮削，也不阻塞共享影片任务的调度。
var fileOwners = struct {
	sync.Mutex
	active map[int64]*activeFile
}{active: make(map[int64]*activeFile)}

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
	fileOwners.Lock()
	defer fileOwners.Unlock()
	if err := progress(batch.store.QueueScrape(task)); err != nil {
		return nil, err
	}
	if prior := fileOwners.active[task.ID]; prior != nil {
		prior.cancel()
	}
	return task, nil
}

// Run 用于单文件重试。只有关联成功并取得影片 ID 后才执行补全。
func (batch *Batch) Run(task *models.JavScrapeFileTask) error {
	if err := batch.Link(task); err != nil || task.JavID == 0 {
		return err
	}
	return batch.Complete(task)
}

// Link 执行文件关联阶段，建立关联后将任务留在 pending 状态，等待扫描器调用 PrepareCover。
func (batch *Batch) Link(task *models.JavScrapeFileTask) error {
	return batch.runStage(task, batch.link)
}

func (batch *Batch) runStage(task *models.JavScrapeFileTask, run func(context.Context, *models.JavScrapeFileTask) error) error {
	ctx, finish, err := batch.claimStage(task)
	if err != nil {
		return err
	}
	return finish(run(ctx, task))
}

// Complete 用于单文件重试，同步执行两个阶段。
func (batch *Batch) Complete(task *models.JavScrapeFileTask) error {
	complete, err := batch.PrepareCover(task)
	if err != nil {
		return err
	}
	return complete()
}

// PrepareCover 在封面步骤结束后返回元数据任务。即使取消也要执行它来释放文件和影片的执行权。
func (batch *Batch) PrepareCover(task *models.JavScrapeFileTask) (func() error, error) {
	ctx, finish, err := batch.claimStage(task)
	if err != nil {
		return nil, err
	}
	metadata, err := batch.prepareCover(ctx, task)
	if err != nil {
		return nil, finish(err)
	}
	return func() error {
		_, err := metadata()
		return finish(batch.complete(ctx, task, err))
	}, nil
}

// 先保存结果，再释放执行权。封面和元数据之间保持同一个文件的取消入口。
func (batch *Batch) claimStage(task *models.JavScrapeFileTask) (context.Context, func(error) error, error) {
	ctx, cancel := context.WithCancel(batch.ctx)
	active := &activeFile{cancel: cancel}
	if err := active.claim(batch.store, task); err != nil {
		cancel()
		return nil, nil, err
	}
	if batch.row.Trigger == "retry" {
		ctx = scrape.RefreshMovie(ctx)
	}
	task.Status = "running"
	return ctx, func(err error) error {
		defer cancel()
		defer active.release(task.ID)
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		finishFile(task, err)
		if saveErr := progress(batch.store.SaveFileTask(task)); saveErr != nil {
			return saveErr
		}
		return err
	}, nil
}

// ScanID 标识任务归属。先启动的目录批次也可能更晚才遍历到该文件。
func (active *activeFile) claim(store *db.Store, task *models.JavScrapeFileTask) error {
	fileOwners.Lock()
	defer fileOwners.Unlock()
	if err := store.CheckFileTask(task.ID, task.ScanID); err != nil {
		return err
	}
	fileOwners.active[task.ID] = active
	return nil
}

// 被替换的任务退出时，不能移除后来接手的任务。
func (active *activeFile) release(taskID int64) {
	fileOwners.Lock()
	defer fileOwners.Unlock()
	if fileOwners.active[taskID] == active {
		delete(fileOwners.active, taskID)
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

func (batch *Batch) complete(ctx context.Context, task *models.JavScrapeFileTask, err error) error {
	if err != nil {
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
