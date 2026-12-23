package task

import (
	"context"
	"sync"

	"javboss/internal/db"
	"javboss/internal/models"
)

// ResetStudios 只在没有活动批次时重置厂商，提交前阻止新批次开始处理任务。
func ResetStudios(ctx context.Context) error {
	coordinator.Lock()
	defer coordinator.Unlock()
	if len(coordinator.batches) != 0 {
		return db.ErrScrapeBusy
	}
	return db.Default().ResetJavStudios(ctx)
}

// 每次重试独立分配执行批次，避免改动目录扫描进度。
func Retry(ctx context.Context, taskID int64) error {
	batch, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return err
	}
	file, err := batch.store.ClaimScrape(ctx, taskID, batch.ID())
	return batch.runFile(file, err)
}

func RetryDirectory(ctx context.Context, directoryID int64) (int, error) {
	batch, err := Start(ctx, directoryID, "retry", nil)
	if err != nil {
		return 0, err
	}
	files, err := batch.store.ClaimDirectoryRetries(ctx, directoryID, batch.ID())
	if err != nil || len(files) == 0 {
		batch.Finish(err)
		return 0, err
	}
	revision.Add(1)
	go func() {
		var workers sync.WaitGroup
		queue := make(chan *models.JavScrapeFileTask)
		for range min(len(files), cap(linkSlots)) {
			workers.Go(func() {
				for file := range queue {
					batch.Run(file)
				}
			})
		}
		for index := range files {
			queue <- &files[index]
		}
		close(queue)
		workers.Wait()
		batch.Finish(nil)
	}()
	return len(files), nil
}

// ScrapeVideo starts a single file without requiring a prior directory scan.
func ScrapeVideo(ctx context.Context, videoID, locationID int64) (int64, error) {
	batch, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return 0, err
	}
	file, err := batch.store.ClaimVideoScrape(ctx, videoID, locationID, batch.ID())
	return file.ID, batch.runFile(file, err)
}

func (batch *Batch) runFile(file models.JavScrapeFileTask, err error) error {
	if err != nil {
		batch.Finish(err)
		return err
	}
	revision.Add(1)
	go func() { batch.Finish(batch.Run(&file)) }()
	return nil
}
