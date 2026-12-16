// Package task 管理影片刮削。每个文件位置有自己的关联任务，指向同一影片的文件共享补全任务。
//
// 目录扫描由 internal/directory/video_location_jav_linker.go 调度，主要分为五步。
//  1. Start 创建批次，Queue 为每个文件位置登记任务。
//  2. Link 识别番号，查找或创建影片，再把文件位置关联到影片。见 file_link.go 和 file_resolve.go。
//  3. 关联成功后，扫描器把任务交给另一组工作协程执行 Complete，文件队列可以继续处理下一个文件。
//  4. Complete 进入 movie.go 的 enrich，依次处理封面、厂商、系列、系列厂商关联和演员。
//  5. 扫描器等待两个队列处理完毕后调用 Finish，记录批次结果。
//
// 单文件重试通过 Run 串行执行 Link 和 Complete。媒体库补全从已有影片直接进入 enrich。
// 两种入口都在 maintenance.go。共享查询和取消逻辑见 shared.go，步骤状态记录见 steps.go。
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

// Batch 表示一次扫描、重试或媒体库补全。批次内可复用已经结束的查询结果。
type Batch struct {
	row      db.ScrapeScan
	ctx      context.Context
	cancel   context.CancelFunc
	store    *db.Store
	cache    map[string]*flight // 读写时持有 coordinator 锁
	sequence atomic.Int64
}

type activeFile struct {
	scanID int64
	cancel context.CancelFunc
}

// coordinator 统一保护跨批次共享的任务、文件执行权和批次取消函数。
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

// Revision 返回任务进度版本号，调用方据此判断是否需要刷新。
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

// 即使多个批次在同一微秒启动，也要保证新批次的 ID 更大，便于识别过期任务。
func scanID() int64 {
	for {
		last := lastID.Load()
		next := max(time.Now().UnixMicro(), last+1)
		if lastID.CompareAndSwap(last, next) {
			return next
		}
	}
}

// Start 创建批次并登记取消入口。目录扫描传入自己的停止函数，以便同时停止目录遍历。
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

// Cancel 发出停止请求，批次的最终状态由 Finish 写入。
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

// Finish 结束批次并移除取消入口。目录扫描的 completed 只表示扫描结束，单项结果要查看任务记录。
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
		batch.row.Status = "completed"
	default:
		batch.row.Status = "success"
	}
	batch.row.Finished = now()
	return progress(batch.store.SaveScan(batch.row))
}
