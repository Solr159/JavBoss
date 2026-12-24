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
	ctx             context.Context
	batch           *task.Batch
	tasks           chan *models.JavScrapeFileTask
	seen            map[int64]struct{}
	workers         sync.WaitGroup
	covers          chan *models.JavScrapeFileTask
	coverWorkers    sync.WaitGroup
	metadata        chan func()
	metadataWorkers sync.WaitGroup
}

func (m *Manager) runScan(ctx context.Context, dir models.Directory, trigger string, skipExistingEnrichment bool) (*Summary, map[int64]struct{}, error) {
	batch, err := task.Start(ctx, dir.ID, trigger, func() { m.StopDirectoryScan(dir) })
	if err != nil {
		return nil, nil, err
	}
	batch.SkipExistingEnrichment = skipExistingEnrichment
	links := &javLinkBatch{ctx: ctx, batch: batch, tasks: make(chan *models.JavScrapeFileTask, javLinkQueueSize), seen: make(map[int64]struct{})}
	links.start()
	summary, err := runDirectoryScanWithSession(ctx, dir, links)
	return summary, links.seen, errors.Join(err, batch.Finish(err))
}

// 元数据队列满时封面协程等待空位。取消后仍需排空队列，完成退订和状态保存。
func (b *javLinkBatch) start() {
	b.covers = make(chan *models.JavScrapeFileTask, javLinkQueueSize)
	b.metadata = make(chan func(), javLinkQueueSize)
	for range task.MetadataConcurrency {
		b.metadataWorkers.Go(func() {
			for run := range b.metadata {
				run()
			}
		})
	}
	for range task.CoverConcurrency {
		b.coverWorkers.Go(func() {
			for file := range b.covers {
				complete, err := b.batch.PrepareCover(file)
				if err != nil {
					logEnrichmentError(file.LocationID, err)
					continue
				}
				b.metadata <- func() { logEnrichmentError(file.LocationID, complete()) }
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
	t, err := b.batch.Queue(loc.ID, loc.VideoID)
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
	if b.covers != nil {
		close(b.covers)
		b.coverWorkers.Wait()
		close(b.metadata)
		b.metadataWorkers.Wait()
	}
}

func (b *javLinkBatch) worker() {
	progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress)
	for t := range b.tasks {
		err := b.batch.Link(t)
		if err != nil && !errors.Is(err, context.Canceled) && t.Status != "unmatched" {
			logging.Error("video location jav link failed location=%d err=%v", t.LocationID, err)
		}
		if err == nil && t.Status == models.ScrapePendingCover {
			progress.record(true)
			b.covers <- t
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

func logEnrichmentError(locationID int64, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		logging.Error("movie enrichment failed location=%d err=%v", locationID, err)
	}
}
