// Package task 管理影片刮削。每个文件位置有自己的关联任务，指向同一影片的文件共享补全任务。
//
// 目录扫描由 internal/directory/video_location_jav_linker.go 调度，主要分为五步。
//  1. Start 创建批次，Queue 为每个文件位置登记任务。
//  2. Link 识别番号，查找或创建影片，再把文件位置关联到影片。见 file_link.go 和 file_resolve.go。
//  3. 关联成功后，封面协程调用 PrepareCover，处理完封面就把后续工作交给元数据队列。
//  4. 元数据协程处理厂商、系列、系列厂商关联和演员，最后保存文件结果。
//  5. 扫描器依次排空关联、封面和元数据队列，再调用 Finish 记录批次结果。
//
// 重试时每个文件通过 Run 串行执行 Link 和 Complete。
// 共享查询和取消逻辑见 shared.go，步骤状态记录见 steps.go。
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

// Batch 表示一次目录扫描或手动刮削。批次内可复用已经结束的查询结果。
type Batch struct {
	SkipExistingEnrichment bool // 由目录扫描器在启动工作协程前设置。
	row                    db.ScrapeScan
	ctx                    context.Context
	cancel                 context.CancelFunc
	store                  *db.Store
	cache                  map[string]*flight // 读写时持有 coordinator 锁
}

type activeBatch struct {
	stop             context.CancelFunc
	retryDirectoryID int64
}

// coordinator 统一保护跨批次共享的任务和运行中的批次。
var coordinator = struct {
	sync.Mutex
	running map[string]*flight
	batches map[int64]activeBatch
}{
	running: make(map[string]*flight),
	batches: make(map[int64]activeBatch),
}

var revision atomic.Uint64

// Revision 返回任务进度版本号，调用方据此判断是否需要刷新。
func Revision() uint64 { return revision.Load() }

// NotifyLocationPathsChanged 目录整理批量移动文件后，通知任务列表刷新路径和搜索结果。
func NotifyLocationPathsChanged() { revision.Add(1) }

func now() int64 { return time.Now().UnixMilli() }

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

// 即使多个批次在同一微秒启动，也要保证新批次的 ID 更大。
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
	var active activeBatch
	if trigger == "retry" {
		// 全部重试只在运行期间关联目录，不覆盖目录的扫描进度。
		active.retryDirectoryID = directoryID
		directoryID = 0
	}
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
	if err := batch.store.SaveScan(batch.row); err != nil {
		return nil, progress(err)
	}
	batch.ctx, batch.cancel = context.WithCancel(ctx)
	if stop == nil {
		stop = batch.cancel
	}
	active.stop = stop
	coordinator.Lock()
	coordinator.batches[batch.row.ID] = active
	coordinator.Unlock()
	revision.Add(1)
	return batch, nil
}

func (batch *Batch) ID() int64 { return batch.row.ID }

// RetryingDirectory reports whether a bulk retry is active for this directory.
func RetryingDirectory(directoryID int64) bool {
	coordinator.Lock()
	defer coordinator.Unlock()
	for _, active := range coordinator.batches {
		if directoryID > 0 && active.retryDirectoryID == directoryID {
			return true
		}
	}
	return false
}

// Cancel 发出停止请求，批次的最终状态由 Finish 写入。
func Cancel(scanID int64) bool {
	coordinator.Lock()
	cancel := coordinator.batches[scanID].stop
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
