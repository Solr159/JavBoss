package directory

import (
	"context"
	"errors"
	"sync"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

const (
	javLinkWorkerCount = 4
	javLinkQueueSize   = 4096
	// Bound the number of files holding a shared job while metadata lags behind covers.
	javMovieWindow = 256
)

type javLinkBatch struct {
	ctx          context.Context
	batch        *task.Batch
	tasks        chan *models.JavScrapeTask
	seen         map[int64]struct{}
	workers      sync.WaitGroup
	movies       chan *models.JavScrapeTask
	movieWorkers sync.WaitGroup
}

func (m *Manager) runScan(ctx context.Context, dir models.Directory, trigger string) (*Summary, error) {
	batch, err := task.Start(ctx, dir.ID, trigger, func() { m.StopDirectoryScan(dir) })
	if err != nil {
		return nil, err
	}
	links := &javLinkBatch{ctx: ctx, batch: batch, tasks: make(chan *models.JavScrapeTask, javLinkQueueSize), seen: make(map[int64]struct{})}
	links.start()
	summary, err := runDirectoryScanWithSession(ctx, dir, links)
	return summary, errors.Join(err, batch.Finish(err))
}

// Keep slow provider and cover requests out of the file lookup pool. The
// shared job limits cover and metadata concurrency independently.
func (b *javLinkBatch) start() {
	b.movies = make(chan *models.JavScrapeTask, javLinkQueueSize)
	for range javMovieWindow {
		b.movieWorkers.Go(func() {
			for t := range b.movies {
				if err := b.batch.Complete(t); err != nil && !errors.Is(err, context.Canceled) {
					logging.Error("movie enrichment failed location=%d err=%v", t.LocationID, err)
				}
			}
		})
	}
	for range javLinkWorkerCount {
		b.workers.Go(b.worker)
	}
}

// Only the directory walker enqueues and closes the channel. Workers drain
// canceled entries as well so that queued files never remain pending.
func (b *javLinkBatch) Enqueue(loc *models.VideoLocation) error {
	if b == nil || loc == nil || loc.ID <= 0 {
		return nil
	}
	if _, ok := b.seen[loc.ID]; ok {
		return nil
	}
	b.seen[loc.ID] = struct{}{}
	t, err := b.batch.Queue(loc.ID, loc.VideoID, loc.RelativePath)
	if err != nil {
		return err
	}
	progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress)
	progress.record(false)
	b.tasks <- t
	return b.ctx.Err()
}

func (b *javLinkBatch) Wait() {
	if b == nil {
		return
	}
	close(b.tasks)
	b.workers.Wait()
	if b.movies != nil {
		close(b.movies)
		b.movieWorkers.Wait()
	}
}

func (b *javLinkBatch) worker() {
	progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress)
	for t := range b.tasks {
		err := b.batch.Link(t)
		if err != nil && !errors.Is(err, context.Canceled) && t.Status != "unmatched" {
			logging.Error("video location jav link failed location=%d err=%v", t.LocationID, err)
		}
		if err == nil && t.JavID != 0 {
			progress.record(true)
			b.movies <- t
			continue
		}
		// A skipped file or failed override may still have an existing link.
		if progress != nil && b.ctx.Err() == nil {
			v, err := db.Default().GetVideoForJavScan(b.ctx, t.LocationID)
			if err != nil {
				logging.Error("read directory scrape progress failed location=%d err=%v", t.LocationID, err)
			} else if v != nil && v.JavID != nil {
				progress.record(true)
			}
		}
	}
}
