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

func (r steps) record(name, status, detail string) error {
	t := now()
	*r.list = append(*r.list, models.JavScrapeStep{Name: name, Status: status, Detail: detail, Started: t, Finished: t})
	return r.flush()
}

// run tracks concurrent provider attempts without exposing request URLs or credentials.
func (r steps) run(ctx context.Context, name string, fn func(context.Context) (string, error)) error {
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
	detail, err := fn(ctx)
	mu.Lock()
	defer mu.Unlock()
	finished = true
	step.Finished = now()
	step.Detail = detail
	step.Status = "success"
	switch {
	case ctx.Err() != nil:
		step.Status = "canceled"
		err = ctx.Err()
	case errors.Is(err, scrape.ErrNotFound):
		step.Status = "not_found"
	case err != nil:
		step.Status = "failed"
		step.Detail = displayError(err)
	case detail == "":
		step.Status = "skipped"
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
