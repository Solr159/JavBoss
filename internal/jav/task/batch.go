// Package task coordinates location-specific work and shared movie lookups.
package task

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/models"
)

type Batch struct {
	row      db.ScrapeScan
	ctx      context.Context
	cancel   context.CancelFunc
	store    *db.Store
	cache    map[string]*flight // guarded by coordinator.mu
	sequence atomic.Int64
}

type activeFile struct {
	scanID int64
	cancel context.CancelFunc
}

var coordinator = struct {
	sync.Mutex
	running map[string]*flight
	tasks   map[int64]*activeFile
	batches map[int64]context.CancelFunc
}{tasks: map[int64]*activeFile{}, running: map[string]*flight{}, batches: map[int64]context.CancelFunc{}}
var revision atomic.Uint64

func Revision() uint64 { return revision.Load() }
func now() int64       { return time.Now().UnixMilli() }

func progress(err error) error {
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			logging.Error("save scrape progress: %v", err)
		}
		return err
	}
	revision.Add(1)
	return nil
}

var lastID atomic.Int64

func scanID() int64 {
	for {
		last := lastID.Load()
		next := max(time.Now().UnixMicro(), last+1)
		if lastID.CompareAndSwap(last, next) {
			return next
		}
	}
}

func Start(ctx context.Context, dir int64, trigger string, stop context.CancelFunc) (*Batch, error) {
	b := &Batch{store: db.Default(), cache: make(map[string]*flight), row: db.ScrapeScan{ID: scanID(), DirectoryID: dir, Trigger: trigger, Started: now(), Status: "running"}}
	if err := progress(b.store.SaveScan(b.row)); err != nil {
		return nil, err
	}
	b.ctx, b.cancel = context.WithCancel(ctx)
	if stop == nil {
		stop = b.cancel
	}
	coordinator.Lock()
	coordinator.batches[b.row.ID] = stop
	coordinator.Unlock()
	return b, nil
}

func (b *Batch) ID() int64 { return b.row.ID }
func CancelTask(id int64) bool {
	coordinator.Lock()
	file := coordinator.tasks[id]
	coordinator.Unlock()
	if file == nil {
		return false
	}
	file.cancel()
	return true
}

func Cancel(id int64) bool {
	coordinator.Lock()
	cancel := coordinator.batches[id]
	coordinator.Unlock()
	if cancel != nil {
		cancel()
		return true
	}
	return false
}

func (b *Batch) Finish(err error) error {
	coordinator.Lock()
	delete(coordinator.batches, b.ID())
	coordinator.Unlock()
	defer b.cancel()
	if ctxErr := b.ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	switch {
	case errors.Is(err, context.Canceled):
		b.row.Status = "canceled"
	case err != nil:
		b.row.Status = "failed"
		b.row.Error = displayError(err)
	case b.row.DirectoryID != 0:
		// File and movie results can change after the directory scan ends.
		b.row.Status = "completed"
	default:
		b.row.Status = "success"
	}
	b.row.Finished = now()
	return progress(b.store.SaveScan(b.row))
}

type flight struct {
	mu          sync.Mutex
	snapshot    []models.JavScrapeStep
	listeners   map[*models.JavScrapeTask]func([]models.JavScrapeStep) error
	done        chan struct{}
	cancel      context.CancelFunc
	subscribers int
	abandoned   bool
	result      models.JavScrapeJob
	err         error
}

// Before a movie has an ID lookup progress belongs to each waiting file.
// Delivery and unsubscribe are serialized so canceled files stop changing.
func (f *flight) publish(rows []models.JavScrapeStep) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapshot = append([]models.JavScrapeStep(nil), rows...)
	for _, update := range f.listeners {
		update(f.snapshot)
	}
	return nil
}

// Reuse running work across directories and completed work within one scan.
// Only the last departing subscriber can cancel the underlying operation.
func (b *Batch) shared(ctx context.Context, key string, job models.JavScrapeJob, t *models.JavScrapeTask, run func(context.Context, *models.JavScrapeJob, *flight) error) (models.JavScrapeJob, error) {
	if err := ctx.Err(); err != nil {
		return job, err
	}
	coordinator.Lock()
	f := b.cache[key]
	if f != nil && f.subscribers == 0 && f.abandoned {
		f = nil
	}
	if f == nil {
		f = coordinator.running[key]
	}
	if f == nil {
		job.Started = now()
		job.Status = "running"
		work, cancel := context.WithCancel(context.WithoutCancel(ctx))
		f = &flight{listeners: make(map[*models.JavScrapeTask]func([]models.JavScrapeStep) error), done: make(chan struct{}), cancel: cancel}
		coordinator.running[key] = f
		go func(j models.JavScrapeJob) {
			defer cancel()
			var err error
			persistent := j.JavID != 0
			var release func()
			if persistent {
				release, err = acquireMovie(work, j.JavID)
				if err == nil {
					defer release()
					j.Started = now()
					err = progress(b.store.SaveJob(&j))
				}
			}
			if err == nil {
				err = run(work, &j, f)
			}
			if j.Status == "running" {
				j.Status = "success"
			}
			if errors.Is(err, context.Canceled) {
				j.Status = "canceled"
			} else if err != nil {
				j.Status = "failed"
				if errors.Is(err, errUnmatched) {
					j.Status = "unmatched"
				}
				j.Error = displayError(err)
			}
			j.Finished = now()
			if release != nil {
				if e := progress(b.store.SaveJob(&j)); e != nil {
					err = e
				}
			}
			coordinator.Lock()
			// Only the summary is needed for late subscribers. Movie steps are
			// read from the database and lookup steps from the published snapshot.
			j.Steps = nil
			f.result, f.err = j, err
			if coordinator.running[key] == f {
				delete(coordinator.running, key)
			}
			close(f.done)
			coordinator.Unlock()
		}(job)
	}
	b.cache[key] = f
	f.subscribers++
	coordinator.Unlock()
	defer func() {
		coordinator.Lock()
		f.subscribers--
		last := f.subscribers == 0 && coordinator.running[key] == f
		if last {
			delete(coordinator.running, key)
			delete(b.cache, key)
			f.abandoned = true
			f.cancel()
		}
		coordinator.Unlock()
		if last {
			<-f.done
		}
	}()
	if t != nil {
		if job.JavID != 0 {
			if err := progress(b.store.SaveTask(t)); err != nil {
				return job, err
			}
		} else {
			base := len(t.Steps)
			update := func(rows []models.JavScrapeStep) error {
				t.Steps = append(t.Steps[:base], rows...)
				return progress(b.store.SaveTask(t))
			}
			f.mu.Lock()
			f.listeners[t] = update
			err := update(f.snapshot)
			f.mu.Unlock()
			defer func() { f.mu.Lock(); delete(f.listeners, t); f.mu.Unlock() }()
			if err != nil {
				return job, err
			}
		}
	}
	select {
	case <-ctx.Done():
		return job, ctx.Err()
	case <-f.done:
		return f.result, f.err
	}
}
