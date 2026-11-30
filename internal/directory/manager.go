package directory

import (
	"context"
	"sync"
	"time"
)

type Options struct {
	CoverDir string
}

// Manager coordinates directory tasks and owns their shared progress and cancellation state.
type Manager struct {
	coverDir string
	ctx      context.Context

	dirScanMu                 sync.Mutex
	dirScanActive             map[int64]*directoryScanSession
	automaticScanNotBefore    map[int64]time.Time
	directoryProcessingMu     sync.Mutex
	directoryProcessingStatus map[int64]string
}

func New(options Options) *Manager {
	return &Manager{
		ctx:                       context.Background(),
		coverDir:                  options.CoverDir,
		dirScanActive:             make(map[int64]*directoryScanSession),
		automaticScanNotBefore:    make(map[int64]time.Time),
		directoryProcessingStatus: make(map[int64]string),
	}
}
