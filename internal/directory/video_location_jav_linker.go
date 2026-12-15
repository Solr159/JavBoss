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
)

type javLinkBatch struct {
	ctx     context.Context
	batch   *task.Batch
	tasks   chan *models.JavScrapeTask
	seen    map[int64]struct{}
	workers sync.WaitGroup
}

func (m *Manager) runScan(ctx context.Context, dir models.Directory, trigger string) (*Summary, error) {
	batch, err := task.Start(ctx, dir.ID, trigger, func() { m.StopDirectoryScan(dir) })
	if err != nil {
		return nil, err
	}
	links := &javLinkBatch{ctx: ctx, batch: batch, tasks: make(chan *models.JavScrapeTask, javLinkQueueSize), seen: make(map[int64]struct{})}
	for range javLinkWorkerCount {
		links.workers.Add(1)
		go links.worker()
	}
	summary, err := runDirectoryScanWithSession(ctx, dir, links)
	return summary, errors.Join(err, batch.Finish(err))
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
}

func (b *javLinkBatch) worker() {
	defer b.workers.Done()
	for t := range b.tasks {
		if err := b.batch.Run(t); err != nil && !errors.Is(err, context.Canceled) && t.Status != "unmatched" {
			logging.Error("video location jav link failed location=%d err=%v", t.LocationID, err)
		}
		if progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress); progress != nil && b.ctx.Err() == nil {
			v, err := db.Default().GetVideoForJavScan(b.ctx, t.LocationID)
			if err != nil {
				logging.Error("read directory scrape progress failed location=%d err=%v", t.LocationID, err)
			} else if v != nil && v.JavID != nil {
				progress.record(true)
			}
		}
	}
}
