package task

import (
	"context"
	"errors"
	"regexp"
	"sync"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

type steps struct {
	list  *[]models.JavScrapeStep
	flush func() error
}

func (r steps) record(step models.JavScrapeStep) error {
	step.Started = now()
	step.Finished = step.Started
	*r.list = append(*r.list, step)
	return r.flush()
}

func (r steps) skip(name, reason string) error {
	return r.record(models.JavScrapeStep{Name: name, Status: "skipped", SkipReason: reason})
}

type stepResult struct {
	data       map[string]any
	skipReason string
}

// run owns status, timing, error reporting and provider attempts.
func (r steps) run(ctx context.Context, name string, fn func(context.Context) (stepResult, error)) error {
	step := models.JavScrapeStep{Name: name, Status: "running", Started: now()}
	*r.list = append(*r.list, step)
	flush := func() error { (*r.list)[len(*r.list)-1] = step; return r.flush() }
	if err := r.flush(); err != nil {
		return err
	}
	var mu sync.Mutex
	var attempts []models.ScrapeAttempt
	finished := false
	ctx = scrape.WithObserver(ctx, func(event scrape.Attempt) {
		a := models.ScrapeAttempt(event)
		mu.Lock()
		defer mu.Unlock()
		if finished {
			return
		}
		if a.Status == "running" {
			attempts = append(attempts, a)
		} else {
			for i, v := range attempts {
				if v.Provider == a.Provider && v.Code == a.Code && v.Status == "running" {
					attempts[i] = a
					break
				}
			}
		}
		step.Attempts = append([]models.ScrapeAttempt(nil), attempts...)
		flush()
	})
	result, err := fn(ctx)
	mu.Lock()
	defer mu.Unlock()
	finished = true
	step.Finished = now()
	switch {
	case ctx.Err() != nil:
		step.Status = "canceled"
		err = ctx.Err()
	case errors.Is(err, scrape.ErrNotFound):
		step.Status = "not_found"
	case err != nil:
		step.Status = "failed"
		step.Error = displayError(err)
	case result.skipReason != "":
		step.Status = "skipped"
		step.SkipReason = result.skipReason
	default:
		step.Status = "success"
		step.Data = result.data
	}
	if e := flush(); e != nil {
		return e
	}
	return err
}

// HTTP errors often include signed image URLs. Keep them out of task data.
var requestURL = regexp.MustCompile(`(?i)https?://[^[:space:]"]+`)

func displayError(err error) string {
	return requestURL.ReplaceAllString(err.Error(), "[URL]")
}
