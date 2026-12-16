package task

import (
	"context"
	"sync"

	"javboss/internal/db"
	"javboss/internal/models"
)

// Library operations have no file row. Keep only their current progress in memory.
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

// ResetStudios keeps new batches from starting work until the reset commits.
func ResetStudios(ctx context.Context) error {
	coordinator.Lock()
	defer coordinator.Unlock()
	if len(coordinator.batches) != 0 {
		return db.ErrScrapeBusy
	}
	return db.Default().ResetJavStudios(ctx)
}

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

func Retry(ctx context.Context, taskID int64) error {
	task, err := db.Default().ClaimScrape(ctx, taskID)
	if err != nil {
		return err
	}
	batch, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return err
	}
	go func() { batch.Finish(batch.Run(&task)) }()
	return nil
}
