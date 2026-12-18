package enrichment

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"javboss/internal/common"
	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape/gfriends"
	"javboss/internal/util"
)

const (
	idolAvatarRetryDelay   = time.Hour
	idolAvatarRecheckDelay = 24 * time.Hour
	idolAvatarWorkers      = 2
)

type idolAvatarJob struct {
	dir             string
	loadIndex       func(context.Context) (gfriends.Index, error)
	download        func(context.Context, int64, ...string) (string, error)
	now             func() time.Time
	mu              sync.Mutex
	retryAt         map[int64]time.Time
	sourceRetryAt   time.Time
	sourceRetryStep int
}

// StartIdolAvatarEnrichment downloads missing portraits independently of profile
// enrichment into the avatars directory beside the configured database.
// It also prepares thumbnails for existing portraits without downloading again.
// Successful checks and index misses are remembered for a day in memory.
// New idols are eligible immediately, and a restart clears all delays.
func StartIdolAvatarEnrichment(ctx context.Context, interval time.Duration) {
	cfg := common.CurrentConfig()
	if cfg == nil || cfg.DatabasePath == "" {
		logging.Error("start idol avatar enrichment: database path is not configured")
		return
	}
	dir := filepath.Join(filepath.Dir(cfg.DatabasePath), "avatars")
	client := util.NewHTTPClient(30 * time.Second)
	job := &idolAvatarJob{
		dir:       dir,
		loadIndex: gfriends.NewClient(client).Load,
		download: func(ctx context.Context, id int64, imageURLs ...string) (string, error) {
			return downloadIdolAvatar(ctx, client, dir, id, imageURLs...)
		},
		now:     time.Now,
		retryAt: make(map[int64]time.Time),
	}
	go job.schedule(ctx, interval)
}

func (job *idolAvatarJob) schedule(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := job.run(ctx); err != nil && ctx.Err() == nil {
			logging.Error("idol avatar enrichment failed: %v", err)
		}
		// A request can fail just after a tick. Wake at the retry deadline
		// so a one-minute delay doesn't turn into two minutes.
		var retry <-chan time.Time
		if delay := job.sourceRetryAt.Sub(job.now()); delay > 0 {
			retry = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-retry:
		}
	}
}

func (job *idolAvatarJob) run(ctx context.Context) error {
	// A complete pass finishes before the next begins; IDs cannot be queued twice.
	job.mu.Lock()
	defer job.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	idols, err := db.Default().ListIdolAvatarCandidates(ctx)
	if err != nil {
		return err
	}
	pending := make([]db.JavIdolAvatarCandidate, 0, len(idols))
	live := make(map[int64]bool, len(idols))
	for _, idol := range idols {
		if err := ctx.Err(); err != nil {
			return err
		}
		live[idol.ID] = true
		if job.now().Before(job.retryAt[idol.ID]) {
			continue
		}
		if path, ok := FindIdolAvatarPath(job.dir, idol.ID); ok {
			// Warm legacy portraits as well as retrying failed thumbnail writes.
			// The shared generator bounds decoding across background and HTTP work.
			if _, err := IdolAvatarThumbnail(ctx, path); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				job.retryAt[idol.ID] = job.now().Add(idolAvatarRetryDelay)
				logging.Error("prepare idol avatar thumbnail failed idol=%d err=%v", idol.ID, err)
				continue
			}
			job.retryAt[idol.ID] = job.now().Add(idolAvatarRecheckDelay)
			continue
		}
		pending = append(pending, idol)
	}
	for id := range job.retryAt {
		if !live[id] {
			delete(job.retryAt, id)
		}
	}
	if len(pending) == 0 || job.now().Before(job.sourceRetryAt) {
		return nil
	}
	index, err := job.loadIndex(ctx)
	if err != nil {
		if ctx.Err() == nil {
			minutes := [...]time.Duration{1, 1, 1, 2, 5, 10}
			job.sourceRetryAt = job.now().Add(minutes[job.sourceRetryStep] * time.Minute)
			job.sourceRetryStep = min(job.sourceRetryStep+1, len(minutes)-1)
		}
		return err
	}
	job.sourceRetryAt = time.Time{}
	job.sourceRetryStep = 0
	// A bounded queue and two workers keep downloads asynchronous without
	// allowing a large library to create an unbounded number of goroutines.
	tasks := make(chan int)
	retries := make([]time.Time, len(pending))
	var workers sync.WaitGroup
	for range idolAvatarWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range tasks {
				if ctx.Err() != nil {
					return
				}
				idol := pending[i]
				imageURLs, ok := index.Lookup(idol.Names...)
				if !ok {
					retries[i] = job.now().Add(idolAvatarRecheckDelay)
					continue
				}
				taskCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				_, err := job.download(taskCtx, idol.ID, imageURLs...)
				cancel()
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					retries[i] = job.now().Add(idolAvatarRetryDelay)
					logging.Error("download idol avatar failed idol=%d err=%v", idol.ID, err)
				} else {
					retries[i] = job.now().Add(idolAvatarRecheckDelay)
					logging.Info("idol avatar saved idol=%d name=%q", idol.ID, idol.Names[0])
				}
			}
		}()
	}
enqueue:
	for i := range pending {
		select {
		case <-ctx.Done():
			break enqueue
		case tasks <- i:
		}
	}
	close(tasks)
	workers.Wait()
	for i, idol := range pending {
		if retries[i].IsZero() {
			delete(job.retryAt, idol.ID)
		} else {
			job.retryAt[idol.ID] = retries[i]
		}
	}
	return ctx.Err()
}
