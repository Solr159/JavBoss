package task

import (
	"context"
	"errors"
	"sync"

	"javboss/internal/models"
)

// HasActiveMovieWork 只检查正在查询或补全的影片，不包括单纯的目录遍历。
func HasActiveMovieWork() bool {
	coordinator.Lock()
	defer coordinator.Unlock()
	return len(coordinator.running) != 0
}

type movieWork func(context.Context, *models.JavScrapeMovieTask, *flight) error

// flight 表示一次可被多个文件等待的查询或补全。mu 保护进度快照和监听器，
// coordinator 保护订阅计数和任务归属。等待方在 done 关闭后读取最终结果。
type flight struct {
	mu              sync.Mutex
	snapshot        []models.JavScrapeStep
	listeners       map[*models.JavScrapeFileTask]func([]models.JavScrapeStep) error
	done            chan struct{}
	coverStarted    chan struct{}
	metadataReady   chan struct{}
	metadataStarted chan struct{}
	startMetadata   func()
	cancel          context.CancelFunc
	subscribers     map[<-chan struct{}]int
	abandoned       bool
	result          models.JavScrapeMovieTask
	err             error
}

// 影片尚未确定时，把查询步骤同步到每个等待中的文件。发送和退订共用一把锁，避免退订后继续写入。
func (shared *flight) publish(rows []models.JavScrapeStep) error {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.snapshot = append([]models.JavScrapeStep(nil), rows...)
	for _, update := range shared.listeners {
		update(shared.snapshot)
	}
	return nil
}

// shared 按候选番号共享查询并同步文件进度。影片补全通过 prepareCover 独立订阅。
// 跨批次只复用正在执行的任务，同一批次还可以直接读取已完成的结果。
func (batch *Batch) shared(ctx context.Context, key string, job models.JavScrapeMovieTask, file *models.JavScrapeFileTask, run movieWork) (models.JavScrapeMovieTask, error) {
	if err := ctx.Err(); err != nil {
		return job, err
	}
	shared := batch.subscribe(ctx, key, &job, run)
	defer batch.unsubscribe(ctx, key, shared)

	if file != nil {
		defer shared.stopUpdates(file)
		if err := batch.followLookup(shared, file); err != nil {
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
		// 共享任务保留请求上下文中的值，取消权交给最后一个退出的订阅者。
		workCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		shared = &flight{
			listeners:   make(map[*models.JavScrapeFileTask]func([]models.JavScrapeStep) error),
			subscribers: make(map[<-chan struct{}]int),
			done:        make(chan struct{}),
			cancel:      cancel,
		}
		coordinator.running[key] = shared
		if job.JavID != 0 {
			shared.coverStarted = make(chan struct{})
			shared.metadataReady = make(chan struct{})
			shared.metadataStarted = make(chan struct{})
			go batch.prepareMovie(workCtx, key, *job, shared)
		} else {
			job.Started = now()
			job.Status = "running"
			go batch.runShared(workCtx, key, *job, shared, run)
		}
	}
	batch.cache[key] = shared
	shared.subscribers[ctx.Done()]++
	return shared
}

// 取消信号可能先于文件协程退订到达。发布影片结果前检查是否仍有文件需要它。
func (shared *flight) checkSubscribers(key string) error {
	coordinator.Lock()
	defer coordinator.Unlock()
	for done := range shared.subscribers {
		select {
		case <-done:
		default:
			return nil
		}
	}
	if coordinator.running[key] == shared {
		delete(coordinator.running, key)
		shared.abandoned = true
	}
	return context.Canceled
}

// 只有最后一个等待方离开时才取消仍在运行的任务。先解锁再等待结束，避免阻塞结果发布。
func (batch *Batch) unsubscribe(ctx context.Context, key string, shared *flight) {
	coordinator.Lock()
	done := ctx.Done()
	shared.subscribers[done]--
	if shared.subscribers[done] == 0 {
		delete(shared.subscribers, done)
	}
	last := len(shared.subscribers) == 0
	if last && coordinator.running[key] == shared {
		delete(coordinator.running, key)
		delete(batch.cache, key)
		shared.abandoned = true
		shared.cancel()
	}
	coordinator.Unlock()
	if last {
		// 最后一个订阅者可能在封面阶段取消，仍需保存取消状态并释放影片锁。
		select {
		case <-shared.metadataReady:
			shared.startMetadata()
			<-shared.done
		case <-shared.done:
		}
	}
}

func (batch *Batch) followLookup(shared *flight, file *models.JavScrapeFileTask) error {
	// 保留文件自己的检查、识别等步骤，每次只替换后面的共享查询进度。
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

// runShared 执行番号查询，影片补全由 prepareMovie 分阶段执行。
func (batch *Batch) runShared(ctx context.Context, key string, job models.JavScrapeMovieTask, shared *flight, run movieWork) {
	defer shared.cancel()
	err := run(ctx, &job, shared)
	finishMovie(&job, err)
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
	// 缓存只保留结果摘要。查询步骤从快照读取，影片补全步骤从数据库读取。
	job.Steps = nil
	shared.result, shared.err = job, err
	if coordinator.running[key] == shared {
		delete(coordinator.running, key)
	}
	close(shared.done)
}
