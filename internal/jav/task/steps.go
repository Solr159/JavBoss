package task

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sync"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

type steps struct {
	list  *[]models.JavScrapeStep
	flush func() error
}

func (recorder steps) record(step models.JavScrapeStep) error {
	step.Started = now()
	step.Finished = step.Started
	*recorder.list = append(*recorder.list, step)
	return recorder.flush()
}

func (recorder steps) skip(name, reason string) error {
	return recorder.record(models.JavScrapeStep{Name: name, Status: "skipped", SkipReason: reason})
}

type stepResult struct {
	data       map[string]any
	skipReason string
}

// run owns status, timing, error reporting and provider attempts.
func (recorder steps) run(ctx context.Context, name string, runStep func(context.Context) (stepResult, error)) error {
	step := models.JavScrapeStep{Name: name, Status: "running", Started: now()}
	*recorder.list = append(*recorder.list, step)
	flush := func() error {
		(*recorder.list)[len(*recorder.list)-1] = step
		return recorder.flush()
	}
	if err := recorder.flush(); err != nil {
		return err
	}
	var mu sync.Mutex
	finished := false
	ctx = scrape.WithObserver(ctx, func(event scrape.Attempt) {
		mu.Lock()
		defer mu.Unlock()
		if finished {
			return
		}
		recordAttempt(&step, models.ScrapeAttempt(event))
		flush()
	})
	result, err := runStep(ctx)
	mu.Lock()
	defer mu.Unlock()
	finished = true
	err = finishStep(ctx, &step, result, err)
	if saveErr := flush(); saveErr != nil {
		return saveErr
	}
	return err
}

// Published steps may still reference the previous slice.
func recordAttempt(step *models.JavScrapeStep, attempt models.ScrapeAttempt) {
	attempts := slices.Clone(step.Attempts)
	if attempt.Status == "running" {
		step.Attempts = append(attempts, attempt)
		return
	}
	for index, prior := range attempts {
		if prior.Provider == attempt.Provider && prior.Code == attempt.Code && prior.Status == "running" {
			attempts[index] = attempt
			step.Attempts = attempts
			return
		}
	}
}

func finishStep(ctx context.Context, step *models.JavScrapeStep, result stepResult, err error) error {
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
	return err
}

// HTTP errors often include signed image URLs. Keep them out of task data.
var requestURL = regexp.MustCompile(`(?i)https?://[^[:space:]"]+`)

func displayError(err error) string {
	return requestURL.ReplaceAllString(err.Error(), "[URL]")
}
