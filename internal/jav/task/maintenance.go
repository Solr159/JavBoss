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
	latest map[string]Maintenance
}

func LibraryProgress() []Maintenance {
	maintenance.Lock()
	defer maintenance.Unlock()
	var result []Maintenance
	for _, kind := range []string{"library", "rebuild"} {
		if item, ok := maintenance.latest[kind]; ok {
			result = append(result, item)
		}
	}
	return result
}

func Library(ctx context.Context, rebuild bool) (int64, error) {
	trigger := "library"
	if rebuild {
		trigger = "rebuild"
	}
	maintenance.Lock()
	defer maintenance.Unlock()
	if maintenance.latest == nil {
		maintenance.latest = make(map[string]Maintenance)
	}
	if current := maintenance.latest[trigger]; current.Status == "running" {
		return current.ID, nil
	}
	if rebuild {
		// Reset is atomic. Each rebuild row waits for prior work on its own
		// movie and rereads the link before deciding whether to fill it.
		if err := db.Default().ResetJavStudios(ctx); err != nil {
			return 0, err
		}
	}
	rows, err := db.Default().ScrapeLibrary(ctx, rebuild)
	if err != nil {
		return 0, err
	}
	b, err := Start(ctx, 0, trigger, nil)
	if err != nil {
		return 0, err
	}
	m := Maintenance{ScrapeScan: b.row, Total: len(rows)}
	maintenance.latest[trigger] = m
	revision.Add(1)
	go func() {
		partial := false
		publish := func() {
			maintenance.Lock()
			maintenance.latest[trigger] = m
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
