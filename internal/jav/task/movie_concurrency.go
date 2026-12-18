package task

import (
	"context"

	"javboss/internal/models"
)

// 旧任务取消后可能还在保存最终状态。按影片 ID 串行写入，防止旧结果覆盖新任务。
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
			// 前一个任务已释放锁，回到循环重新竞争执行权。
		}
	}
}

const CoverConcurrency = 3
const MetadataConcurrency = 8

// 封面和元数据分别限制并发。不同影片可以同时处于不同阶段。
var coverSlots = make(chan struct{}, CoverConcurrency)
var metadataSlots = make(chan struct{}, MetadataConcurrency)

// 每个共享影片任务只占一个名额。只有真正需要排队时才保存 pending，取得名额后由调用方负责释放。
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
