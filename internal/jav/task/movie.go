package task

import (
	"context"
	"errors"
	"fmt"

	"javboss/internal/jav/enrichment"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
)

// Serialize writes for the same movie even if a studio rebuild overlaps a scan.
// A waiter can be canceled without interrupting the other operation.
var movieLocks = make(map[int64]chan struct{})

func acquireMovie(ctx context.Context, id int64) (func(), error) {
	for {
		coordinator.Lock()
		done := movieLocks[id]
		if done == nil {
			done = make(chan struct{})
			movieLocks[id] = done
			coordinator.Unlock()
			return func() {
				coordinator.Lock()
				delete(movieLocks, id)
				close(done)
				coordinator.Unlock()
			}, nil
		}
		coordinator.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
		}
	}
}

var coverSlots = make(chan struct{}, 3)

func (b *Batch) enrich(ctx context.Context, t *models.JavScrapeTask) error {
	key := fmt.Sprintf("movie:%d", t.JavID)
	if b.row.Trigger == "rebuild" {
		key += fmt.Sprintf(":rebuild:%d", b.ID())
	}
	var file *models.JavScrapeTask
	if t.LocationID != 0 {
		file = t
	}
	job, err := b.shared(ctx, key, models.JavScrapeJob{JavID: t.JavID, Code: t.Code}, file, func(work context.Context, j *models.JavScrapeJob, _ *flight) error {
		return b.fill(work, j)
	})
	if job.Status == "partial" {
		b.partial.Store(true)
	}
	return err
}

func (b *Batch) fill(ctx context.Context, j *models.JavScrapeJob) error {
	m, err := b.store.ScrapeMovie(ctx, j.JavID)
	if err != nil {
		return err
	}
	if m.Code != j.Code {
		return errors.New("movie code changed during scrape")
	}
	r := steps{list: &j.Steps, flush: func() error { return progress(b.store.SaveJob(j)) }}
	partial := false
	for _, name := range []string{"studio", "series", "idols", "series_studio", "cover"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.row.Trigger == "rebuild" && name != "studio" && name != "series_studio" {
			continue
		}
		reason := ""
		switch {
		case name == "cover" && !cover.Enabled():
			reason = "disabled"
		case name == "cover" && cover.Exists(m.Code), name == "studio" && m.StudioID != nil, name == "series" && m.SeriesID != nil, name == "idols" && m.HasIdols:
			reason = "exists"
		case name != "cover" && name != "series_studio" && m.ReleaseUnix <= 0:
			reason = "undated"
		}
		if reason != "" {
			if err := r.record(name, "skipped", reason); err != nil {
				return err
			}
			continue
		}
		err := r.run(ctx, name, func(ctx context.Context) (string, error) {
			switch name {
			case "cover":
				select {
				case coverSlots <- struct{}{}:
					defer func() { <-coverSlots }()
				case <-ctx.Done():
					return "", ctx.Err()
				}
				return m.Code, cover.Ensure(ctx, m.Code)
			case "series_studio":
				changed, e := b.store.LinkScanSeries(ctx, m.ID)
				if !changed {
					return "", e
				}
				return m.Code, e
			default:
				value, e := enrichment.FillMovie(ctx, m.JavEnrichmentItem, name)
				if e == nil && value == "" {
					e = scrape.ErrNotFound
				}
				return value, e
			}
		})
		if err != nil && !errors.Is(err, scrape.ErrNotFound) {
			partial = true
		}
	}
	if partial {
		j.Status = "partial"
	}
	return ctx.Err()
}
