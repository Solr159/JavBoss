package enrichment

import (
	"context"
	"sync"
	"time"

	"javboss/internal/db"
)

// Both workers must finish before clearing links, including pending series updates.
type studioScheduler struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	workers sync.WaitGroup
	start   func()
}

var studios studioScheduler

func (s *studioScheduler) stopLocked() {
	if s.cancel != nil {
		s.cancel()
		s.workers.Wait()
		s.cancel = nil
	}
}

// StartStudioEnrichment runs both studio jobs under the server lifetime.
func StartStudioEnrichment(ctx context.Context, interval time.Duration) {
	studios.mu.Lock()
	defer studios.mu.Unlock()
	studios.stopLocked()
	studios.start = func() {
		if ctx.Err() != nil {
			return
		}
		var workerCtx context.Context
		workerCtx, studios.cancel = context.WithCancel(ctx)
		studios.workers.Go(func() {
			runPeriodicJob(workerCtx, interval, "censored jav studios", EnrichCensoredStudios)
		})
		studios.workers.Go(func() {
			runPeriodicJob(workerCtx, interval, "uncensored jav studios", EnrichUncensoredStudios)
		})
	}
	studios.start()
}

// RebuildStudios only resets the database once. The normal workers refill missing links.
func RebuildStudios(ctx context.Context) error {
	studios.mu.Lock()
	defer studios.mu.Unlock()
	if studios.start != nil {
		studios.stopLocked()
		defer studios.start()
	}
	return db.Default().ResetJavStudios(ctx)
}
