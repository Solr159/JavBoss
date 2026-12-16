package task

import (
	"context"

	"javboss/internal/models"
)

// A canceled job may still be saving its final status when a new job starts.
// A waiter can be canceled without interrupting the other operation.
var movieLocks = make(map[int64]chan struct{})

func acquireMovie(ctx context.Context, movieID int64) (func(), error) {
	for {
		coordinator.Lock()
		done := movieLocks[movieID]
		if done == nil {
			done = make(chan struct{})
			movieLocks[movieID] = done
			coordinator.Unlock()
			return func() {
				coordinator.Lock()
				delete(movieLocks, movieID)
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
func (batch *Batch) enterStage(ctx context.Context, job *models.JavScrapeMovieTask, slots chan struct{}) error {
	select {
	case slots <- struct{}{}:
		return nil
	default:
	}
	job.Status = "pending"
	if err := progress(batch.store.SaveMovieTask(job)); err != nil {
		return err
	}
	select {
	case slots <- struct{}{}:
		job.Status = "running"
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
