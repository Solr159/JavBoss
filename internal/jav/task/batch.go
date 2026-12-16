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
)

type Batch struct {
	row      db.ScrapeScan
	ctx      context.Context
	cancel   context.CancelFunc
	store    *db.Store
	cache    map[string]*flight // guarded by coordinator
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
}{
	tasks:   make(map[int64]*activeFile),
	running: make(map[string]*flight),
	batches: make(map[int64]context.CancelFunc),
}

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

func Start(ctx context.Context, directoryID int64, trigger string, stop context.CancelFunc) (*Batch, error) {
	batch := &Batch{
		store: db.Default(),
		cache: make(map[string]*flight),
		row: db.ScrapeScan{
			ID:          scanID(),
			DirectoryID: directoryID,
			Trigger:     trigger,
			Started:     now(),
			Status:      "running",
		},
	}
	if err := progress(batch.store.SaveScan(batch.row)); err != nil {
		return nil, err
	}
	batch.ctx, batch.cancel = context.WithCancel(ctx)
	if stop == nil {
		stop = batch.cancel
	}
	coordinator.Lock()
	coordinator.batches[batch.row.ID] = stop
	coordinator.Unlock()
	return batch, nil
}

func (batch *Batch) ID() int64 { return batch.row.ID }

func Cancel(scanID int64) bool {
	coordinator.Lock()
	cancel := coordinator.batches[scanID]
	coordinator.Unlock()
	if cancel != nil {
		cancel()
		return true
	}
	return false
}

func (batch *Batch) Finish(err error) error {
	coordinator.Lock()
	delete(coordinator.batches, batch.ID())
	coordinator.Unlock()
	defer batch.cancel()
	if ctxErr := batch.ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	switch {
	case errors.Is(err, context.Canceled):
		batch.row.Status = "canceled"
	case err != nil:
		batch.row.Status = "failed"
		batch.row.Error = displayError(err)
	case batch.row.DirectoryID != 0:
		// File and movie results can change after the directory scan ends.
		batch.row.Status = "completed"
	default:
		batch.row.Status = "success"
	}
	batch.row.Finished = now()
	return progress(batch.store.SaveScan(batch.row))
}
