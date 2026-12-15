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

const MetadataConcurrency = 8

var coverSlots = make(chan struct{}, 3)
var metadataSlots = make(chan struct{}, MetadataConcurrency)

// Queue the shared movie once, regardless of how many files are waiting for it.
// Publish pending only when a stage actually has to wait for capacity.
func (b *Batch) enterStage(ctx context.Context, j *models.JavScrapeJob, slots chan struct{}) error {
	select {
	case slots <- struct{}{}:
		return nil
	default:
	}
	j.Status = "pending"
	if err := progress(b.store.SaveJob(j)); err != nil {
		return err
	}
	select {
	case slots <- struct{}{}:
		j.Status = "running"
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Batch) downloadCover(ctx context.Context, j *models.JavScrapeJob, r steps) error {
	if !cover.Enabled() {
		return r.skip("cover", "disabled")
	}
	if cover.Exists(j.Code) {
		return r.skip("cover", "exists")
	}
	if err := b.enterStage(ctx, j, coverSlots); err != nil {
		return err
	}
	defer func() { <-coverSlots }()
	return r.run(ctx, "cover", func(ctx context.Context) (stepResult, error) {
		return stepResult{data: map[string]any{"code": j.Code}}, cover.Ensure(ctx, j.Code)
	})
}

func (b *Batch) enrich(ctx context.Context, t *models.JavScrapeTask) (string, error) {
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
	return job.Status, err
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
	if b.row.Trigger != "rebuild" {
		err = b.downloadCover(ctx, j, r)
		partial = err != nil && !errors.Is(err, scrape.ErrNotFound)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := b.enterStage(ctx, j, metadataSlots); err != nil {
		return err
	}
	defer func() { <-metadataSlots }()
	hasStudio := m.StudioID != nil
	hasSeries := m.SeriesID != nil || m.SeriesEnID != nil
	for _, name := range []string{"studio", "series", "series_studio", "idols"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.row.Trigger == "rebuild" && name != "studio" && name != "series_studio" {
			continue
		}
		reason := ""
		switch {
		case name == "series_studio" && !hasSeries:
			reason = "no_series"
		case name == "series_studio" && !hasStudio:
			reason = "no_studio"
		case name == "studio" && m.StudioID != nil, name == "series" && m.SeriesID != nil, name == "idols" && m.HasIdols:
			reason = "exists"
		case name != "series_studio" && m.ReleaseUnix <= 0:
			reason = "undated"
		}
		if reason != "" {
			if err := r.skip(name, reason); err != nil {
				return err
			}
			continue
		}
		err = r.run(ctx, name, func(ctx context.Context) (stepResult, error) {
			if name == "series_studio" {
				return b.linkSeriesStudio(ctx, m.ID)
			}
			data, err := enrichment.FillMovie(ctx, m.JavEnrichmentItem, name)
			if err != nil {
				return stepResult{}, err
			}
			if len(data) == 0 {
				return stepResult{}, scrape.ErrNotFound
			}
			hasStudio = hasStudio || name == "studio"
			hasSeries = hasSeries || name == "series"
			return stepResult{data: data}, nil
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

func (b *Batch) linkSeriesStudio(ctx context.Context, id int64) (stepResult, error) {
	links, err := b.store.LinkScanSeries(ctx, id)
	if err != nil {
		return stepResult{}, err
	}
	if len(links) == 0 {
		return stepResult{skipReason: "series_has_studio"}, nil
	}
	data := map[string]any{"studio": links[0].Studio}
	for _, link := range links {
		if link.IsEnglish {
			data["series_en"] = link.Name
		} else {
			data["series"] = link.Name
		}
	}
	return stepResult{data: data}, nil
}
