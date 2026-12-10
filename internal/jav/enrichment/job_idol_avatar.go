package enrichment

import (
	"context"
	"sync"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/avatar"
	"javboss/internal/jav/scrape/gfriends"
	"javboss/internal/util"
)

const (
	idolAvatarRetryDelay = time.Hour
	idolAvatarMissDelay  = 24 * time.Hour
	idolAvatarWorkers    = 2
)

type idolAvatarJob struct {
	dir           string
	loadIndex     func(context.Context) (gfriends.Index, error)
	download      func(context.Context, int64, string) (string, error)
	now           func() time.Time
	mu            sync.Mutex
	retryAt       map[int64]time.Time
	sourceRetryAt time.Time
}

// StartIdolAvatarEnrichment downloads missing portraits independently of profile
// enrichment. Retries are in memory; restarting the server permits another try.
func StartIdolAvatarEnrichment(ctx context.Context, dir string, interval time.Duration) {
	client := util.NewHTTPClient(30 * time.Second)
	job := &idolAvatarJob{
		dir:       dir,
		loadIndex: gfriends.NewClient(client).Load,
		download: func(ctx context.Context, id int64, imageURL string) (string, error) {
			return avatar.Download(ctx, client, dir, id, imageURL)
		},
		now:     time.Now,
		retryAt: make(map[int64]time.Time),
	}
	startPeriodicJob(ctx, interval, "idol avatar", job.run)
}

func (job *idolAvatarJob) run(ctx context.Context) error {
	// A complete pass finishes before the next begins; IDs cannot be queued twice.
	job.mu.Lock()
	defer job.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if job.now().Before(job.sourceRetryAt) {
		return nil
	}
	idols, err := db.Default().ListIdolAvatarCandidates(ctx)
	if err != nil {
		return err
	}
	pending := make([]db.JavIdolAvatarCandidate, 0, len(idols))
	live := make(map[int64]bool, len(idols))
	for _, idol := range idols {
		live[idol.ID] = true
		if job.now().Before(job.retryAt[idol.ID]) {
			continue
		}
		if _, ok := avatar.FindPath(job.dir, idol.ID); ok {
			delete(job.retryAt, idol.ID)
			continue
		}
		pending = append(pending, idol)
	}
	for id := range job.retryAt {
		if !live[id] {
			delete(job.retryAt, id)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	index, err := job.loadIndex(ctx)
	if err != nil {
		if ctx.Err() == nil {
			job.sourceRetryAt = job.now().Add(idolAvatarRetryDelay)
		}
		return err
	}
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
				imageURL, ok := index.Lookup(idol.Names...)
				if !ok {
					retries[i] = job.now().Add(idolAvatarMissDelay)
					continue
				}
				taskCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				_, err := job.download(taskCtx, idol.ID, imageURL)
				cancel()
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					retries[i] = job.now().Add(idolAvatarRetryDelay)
					logging.Error("download idol avatar failed idol=%d err=%v", idol.ID, err)
				} else {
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
