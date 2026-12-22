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

// Retry 认领已有文件任务，在新批次中重新执行关联和补全。
func Retry(ctx context.Context, taskID int64) error {
	task, err := db.Default().ClaimScrape(ctx, taskID)
	if err != nil {
		return err
	}
	return runFile(ctx, task)
}

// RetryScan 保留原扫描和排序。同一批次共享影片查询，单项失败不影响其他文件。
func RetryScan(ctx context.Context, scanID int64) (int, error) {
	files, err := db.Default().ClaimScanRetries(ctx, scanID)
	if err != nil || len(files) == 0 {
		return 0, err
	}
	batch, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return 0, err
	}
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
	file, err := db.Default().ClaimVideoScrape(ctx, videoID, locationID, scanID())
	if err != nil {
		return 0, err
	}
	return file.ID, runFile(ctx, file)
}

func runFile(ctx context.Context, task models.JavScrapeFileTask) error {
	batch, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return err
	}
	go func() { batch.Finish(batch.Run(&task)) }()
	return nil
}
