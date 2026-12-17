package task

import (
	"context"
	"sync"

	"javboss/internal/db"
	"javboss/internal/models"
)

// Maintenance 记录媒体库补全进度。这类操作没有对应的文件任务，进度只保存在内存中。
type Maintenance struct {
	db.ScrapeScan
	Done  int `json:"done"`
	Total int `json:"total"`
}

var maintenance struct {
	sync.Mutex
	latest Maintenance
}

func LibraryProgress() []Maintenance {
	maintenance.Lock()
	defer maintenance.Unlock()
	if maintenance.latest.ID == 0 {
		return nil
	}
	return []Maintenance{maintenance.latest}
}

// ResetStudios 只在没有活动批次时重置厂商，提交前阻止新批次开始处理任务。
func ResetStudios(ctx context.Context) error {
	coordinator.Lock()
	defer coordinator.Unlock()
	if len(coordinator.batches) != 0 {
		return db.ErrScrapeBusy
	}
	return db.Default().ResetJavStudios(ctx)
}

// Library 启动全库补全。已有任务运行时直接返回其批次 ID，避免重复扫描。
func Library(ctx context.Context) (int64, error) {
	maintenance.Lock()
	defer maintenance.Unlock()
	if current := maintenance.latest; current.Status == "running" {
		return current.ID, nil
	}
	rows, err := db.Default().ScrapeLibrary(ctx)
	if err != nil {
		return 0, err
	}
	batch, err := Start(ctx, 0, "library", nil)
	if err != nil {
		return 0, err
	}
	scan := Maintenance{ScrapeScan: batch.row, Total: len(rows)}
	maintenance.latest = scan
	revision.Add(1)
	go batch.runLibrary(rows, scan)
	return batch.ID(), nil
}

// 库中已有影片 ID，跳过文件关联，直接复用影片补全流程。单部影片失败后继续处理其余影片。
func (batch *Batch) runLibrary(rows []models.JavScrapeFileTask, scan Maintenance) {
	partial := false
	for index := range rows {
		if batch.ctx.Err() != nil {
			break
		}
		status, err := batch.enrich(batch.ctx, &rows[index])
		if err != nil || status == "partial" {
			partial = true
		}
		if batch.ctx.Err() == nil {
			scan.Done++
			scan.publish()
		}
	}
	batch.Finish(nil)
	scan.ScrapeScan = batch.row
	if partial && scan.Status == "success" {
		scan.Status = "partial"
	}
	scan.publish()
}

func (scan Maintenance) publish() {
	maintenance.Lock()
	maintenance.latest = scan
	maintenance.Unlock()
	revision.Add(1)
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
