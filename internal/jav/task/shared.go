package task

import (
	"context"
	"errors"
	"sync"

	"javboss/internal/models"
)

type movieWork func(context.Context, *models.JavScrapeMovieTask, *flight) error

type flight struct {
	mu          sync.Mutex
	snapshot    []models.JavScrapeStep
	listeners   map[*models.JavScrapeFileTask]func([]models.JavScrapeStep) error
	done        chan struct{}
	cancel      context.CancelFunc
	subscribers int
	abandoned   bool
	result      models.JavScrapeMovieTask
	err         error
}

// Before a movie has an ID lookup progress belongs to each waiting file.
// Delivery and unsubscribe are serialized so canceled files stop changing.
func (shared *flight) publish(rows []models.JavScrapeStep) error {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.snapshot = append([]models.JavScrapeStep(nil), rows...)
	for _, update := range shared.listeners {
		update(shared.snapshot)
	}
	return nil
}

// Reuse running work across directories and completed work within one scan.
func (batch *Batch) shared(ctx context.Context, key string, job models.JavScrapeMovieTask, file *models.JavScrapeFileTask, run movieWork) (models.JavScrapeMovieTask, error) {
	if err := ctx.Err(); err != nil {
		return job, err
	}
	shared := batch.subscribe(ctx, key, &job, run)
	defer batch.unsubscribe(key, shared)

	if file != nil {
		if job.JavID == 0 {
			defer shared.stopUpdates(file)
			if err := batch.followLookup(shared, file); err != nil {
				return job, err
			}
		} else if err := progress(batch.store.SaveFileTask(file)); err != nil {
			return job, err
		}
	}
	select {
	case <-ctx.Done():
		return job, ctx.Err()
	case <-shared.done:
		return shared.result, shared.err
	}
}

func (batch *Batch) subscribe(ctx context.Context, key string, job *models.JavScrapeMovieTask, run movieWork) *flight {
	coordinator.Lock()
	defer coordinator.Unlock()
	shared := batch.cache[key]
	if shared == nil || shared.abandoned {
		shared = coordinator.running[key]
	}
	if shared == nil {
		job.Started = now()
		job.Status = "running"
		workCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		shared = &flight{
			listeners: make(map[*models.JavScrapeFileTask]func([]models.JavScrapeStep) error),
			done:      make(chan struct{}),
			cancel:    cancel,
		}
		coordinator.running[key] = shared
		go batch.runShared(workCtx, key, *job, shared, run)
	}
	batch.cache[key] = shared
	shared.subscribers++
	return shared
}

// Only the last departing subscriber can cancel the underlying operation.
func (batch *Batch) unsubscribe(key string, shared *flight) {
	coordinator.Lock()
	shared.subscribers--
	last := shared.subscribers == 0 && coordinator.running[key] == shared
	if last {
		delete(coordinator.running, key)
		delete(batch.cache, key)
		shared.abandoned = true
		shared.cancel()
	}
	coordinator.Unlock()
	if last {
		<-shared.done
	}
}

func (batch *Batch) followLookup(shared *flight, file *models.JavScrapeFileTask) error {
	base := len(file.Steps)
	update := func(snapshot []models.JavScrapeStep) error {
		file.Steps = append(file.Steps[:base], snapshot...)
		return progress(batch.store.SaveFileTask(file))
	}
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.listeners[file] = update
	return update(shared.snapshot)
}

func (shared *flight) stopUpdates(file *models.JavScrapeFileTask) {
	shared.mu.Lock()
	delete(shared.listeners, file)
	shared.mu.Unlock()
}

func (batch *Batch) runShared(ctx context.Context, key string, job models.JavScrapeMovieTask, shared *flight, run movieWork) {
	defer shared.cancel()
	var err error
	var release func()
	// Resolution has no movie ID yet. Only enrichment owns a persistent movie task.
	if job.JavID != 0 {
		release, err = acquireMovie(ctx, job.JavID)
		if err == nil {
			defer release()
			job.Started = now()
			err = progress(batch.store.SaveMovieTask(&job))
		}
	}
	if err == nil {
		err = run(ctx, &job, shared)
	}
	finishMovie(&job, err)
	if release != nil {
		if saveErr := progress(batch.store.SaveMovieTask(&job)); saveErr != nil {
			err = saveErr
		}
	}
	shared.finish(key, job, err)
}

func finishMovie(job *models.JavScrapeMovieTask, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		job.Status = "canceled"
	case err != nil:
		job.Status = "failed"
		if errors.Is(err, errUnmatched) {
			job.Status = "unmatched"
		}
		job.Error = displayError(err)
	case job.Status == "running":
		job.Status = "success"
	}
	job.Finished = now()
}

func (shared *flight) finish(key string, job models.JavScrapeMovieTask, err error) {
	coordinator.Lock()
	defer coordinator.Unlock()
	// Late subscribers read movie steps from the database or the lookup snapshot.
	job.Steps = nil
	shared.result, shared.err = job, err
	if coordinator.running[key] == shared {
		delete(coordinator.running, key)
	}
	close(shared.done)
}
