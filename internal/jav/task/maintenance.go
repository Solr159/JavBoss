package task

import (
	"context"
	"sync"

	"javboss/internal/db"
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
	b, err := Start(ctx, 0, "library", nil)
	if err != nil {
		return 0, err
	}
	m := Maintenance{ScrapeScan: b.row, Total: len(rows)}
	maintenance.latest = m
	revision.Add(1)
	go func() {
		partial := false
		publish := func() {
			maintenance.Lock()
			maintenance.latest = m
			maintenance.Unlock()
			revision.Add(1)
		}
		defer func() {
			b.Finish(nil)
			m.ScrapeScan = b.row
			if partial && m.Status == "success" {
				m.Status = "partial"
			}
			publish()
		}()
		for i := range rows {
			if b.ctx.Err() != nil {
				return
			}
			if status, err := b.enrich(b.ctx, &rows[i]); err != nil || status == "partial" {
				partial = true
			}
			if b.ctx.Err() == nil {
				m.Done++
				publish()
			}
		}
	}()
	return b.ID(), nil
}

func Retry(ctx context.Context, id int64) error {
	t, err := db.Default().ClaimScrape(ctx, id)
	if err != nil {
		return err
	}
	b, err := Start(ctx, 0, "retry", nil)
	if err != nil {
		return err
	}
	go func() { b.Finish(b.Run(&t)) }()
	return nil
}
