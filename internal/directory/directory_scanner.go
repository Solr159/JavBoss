package directory

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"javboss/internal/models"
)

var ErrDirectoryScanInProgress = errors.New("directory scan in progress")

// directoryScanSession 表示一个正在运行或被目录更新操作暂时占用的扫描会话。
type directoryScanSession struct {
	cancel    context.CancelFunc
	done      chan struct{}
	reserve   bool
	startedAt time.Time
	progress  *directoryScanProgress
	stopping  bool
}

// DirectoryScanProgress reports elapsed time and file/video counts for one scan.
type DirectoryScanProgress struct {
	ElapsedMS         int64
	ScannedFileCount  int64
	ScannedVideoCount int64
	ScrapedVideoCount int64
}

type directoryScanProgress struct {
	mu sync.Mutex
	DirectoryScanProgress
}

type directoryScanProgressKey struct{}

func (p *directoryScanProgress) recordFile() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ScannedFileCount++
}

func (p *directoryScanProgress) record(scraped bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if scraped {
		p.ScrapedVideoCount++
	} else {
		p.ScannedVideoCount++
	}
}

const (
	DirectoryWorkIdle                  = "idle"
	DirectoryWorkScanning              = "scanning"
	DirectoryWorkStopping              = "stopping"
	DirectoryWorkOrganizing            = "organizing"
	DirectoryWorkGeneratingSidecar     = "generating_sidecar"
	DirectoryWorkOrganizingWithSidecar = "organizing_with_sidecar"
)

// IsDirectoryScanning 判断指定目录是否正在执行文件扫描；目录更新使用的临时占用不算扫描中。
func (m *Manager) IsDirectoryScanning(id int64) bool {
	if id <= 0 {
		return false
	}
	m.dirScanMu.Lock()
	defer m.dirScanMu.Unlock()
	session := m.dirScanActive[id]
	return session != nil && !session.reserve
}

// DirectoryWorkStatus 返回目录当前的处理任务、扫描任务或空闲状态。
func (m *Manager) DirectoryWorkStatus(id int64) string {
	status, _ := m.DirectoryWorkSnapshot(id)
	return status
}

// DirectoryWorkSnapshot returns a consistent scan status and its current counters.
// Only the scan phase of an organization job exposes scan counters.
func (m *Manager) DirectoryWorkSnapshot(id int64) (string, *DirectoryScanProgress) {
	status := m.activeDirectoryProcessingStatus(id)
	if status != "" && status != DirectoryWorkScanning {
		return status, nil
	}
	m.dirScanMu.Lock()
	defer m.dirScanMu.Unlock()
	// 取消整理后，写报告期间仍占用目录并保留最后的扫描进度。
	if session := m.dirScanActive[id]; session != nil && (!session.reserve || session.stopping) {
		session.progress.mu.Lock()
		progress := session.progress.DirectoryScanProgress
		session.progress.mu.Unlock()
		progress.ElapsedMS = time.Since(session.startedAt).Milliseconds()
		if session.stopping {
			return DirectoryWorkStopping, &progress
		}
		return DirectoryWorkScanning, &progress
	}
	// Keep the directory busy during the handoff between scanning and organizing.
	if status == DirectoryWorkScanning {
		return status, &DirectoryScanProgress{}
	}
	return DirectoryWorkIdle, nil
}

// 调用方持有 dirScanMu。整理前的扫描复用已占用的会话。
func (session *directoryScanSession) start(ctx context.Context) context.Context {
	scanCtx, cancel := context.WithCancel(ctx)
	session.cancel = cancel
	session.reserve = false
	session.startedAt = time.Now()
	session.progress = &directoryScanProgress{}
	return context.WithValue(scanCtx, directoryScanProgressKey{}, session.progress)
}

// acquireDirectoryScanSession 获取单目录扫描会话，保证同一目录同一时间只运行一个扫描任务。
func (m *Manager) acquireDirectoryScanSession(ctx context.Context, id int64) (context.Context, func(), error) {
	if id <= 0 {
		return nil, nil, errors.New("directory id cannot be zero")
	}
	if ctx == nil {
		ctx = m.ctx
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	m.dirScanMu.Lock()
	defer m.dirScanMu.Unlock()
	if _, ok := m.dirScanActive[id]; ok {
		return nil, nil, ErrDirectoryScanInProgress
	}
	session := &directoryScanSession{done: make(chan struct{})}
	scanCtx := session.start(ctx)
	m.dirScanActive[id] = session
	var finishOnce sync.Once
	finish := func() {
		finishOnce.Do(func() {
			session.cancel()
			m.dirScanMu.Lock()
			if m.dirScanActive[id] == session {
				delete(m.dirScanActive, id)
			}
			close(session.done)
			m.dirScanMu.Unlock()
		})
	}
	return scanCtx, finish, nil
}

// StopDirectoryScan requests cancellation without waiting for filesystem I/O to
// return. The session remains occupied until all scan workers have exited.
func (m *Manager) StopDirectoryScan(dir models.Directory) bool {
	m.dirScanMu.Lock()
	defer m.dirScanMu.Unlock()
	session := m.dirScanActive[dir.ID]
	if session == nil || session.reserve {
		return false
	}
	if !session.stopping {
		session.stopping = true
		session.cancel()
	}
	return true
}

// CancelAndReserveDirectoryScan 取消并等待指定目录的活动扫描结束，然后占用扫描会话；
// 调用返回的 release 函数后，其他扫描任务才可再次进入。
func (m *Manager) CancelAndReserveDirectoryScan(ctx context.Context, id int64) (func(), error) {
	if id <= 0 {
		return nil, errors.New("directory id cannot be zero")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	for {
		m.dirScanMu.Lock()
		session := m.dirScanActive[id]
		if session == nil {
			reservation := &directoryScanSession{done: make(chan struct{}), reserve: true}
			m.dirScanActive[id] = reservation
			m.dirScanMu.Unlock()
			var releaseOnce sync.Once
			return func() {
				releaseOnce.Do(func() {
					m.dirScanMu.Lock()
					if m.dirScanActive[id] == reservation {
						delete(m.dirScanActive, id)
					}
					close(reservation.done)
					m.dirScanMu.Unlock()
				})
			}, nil
		}
		if session.reserve {
			m.dirScanMu.Unlock()
			return nil, ErrDirectoryScanInProgress
		}
		session.cancel()
		done := session.done
		m.dirScanMu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil, fmt.Errorf("cancel directory scan: %w", ctx.Err())
		}
	}
}
