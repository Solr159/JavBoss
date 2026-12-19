package task

import (
	"context"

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
