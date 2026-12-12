package directory

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
	"javboss/internal/util"
)

const (
	javLinkWorkerCount = 4 // 增加worker数可能会导致首次扫描目录时jav相关查询接口严重阻塞
	javLinkQueueSize   = 4096
)

type javLinkBatch struct {
	ctx     context.Context
	tasks   chan int64
	seen    map[int64]struct{}
	mu      sync.Mutex
	closed  bool
	workers sync.WaitGroup
}

func newJavLinkBatch(ctx context.Context) *javLinkBatch {
	if ctx == nil {
		ctx = context.Background()
	}
	batch := &javLinkBatch{
		ctx:   ctx,
		tasks: make(chan int64, javLinkQueueSize),
		seen:  make(map[int64]struct{}),
	}
	for i := 0; i < javLinkWorkerCount; i++ {
		batch.workers.Add(1)
		go batch.worker()
	}
	return batch
}

func (b *javLinkBatch) Enqueue(locationID int64) {
	if b == nil || locationID <= 0 {
		return
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	if _, ok := b.seen[locationID]; ok {
		b.mu.Unlock()
		return
	}
	b.seen[locationID] = struct{}{}
	progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress)
	progress.record(false)
	b.mu.Unlock()

	select {
	case b.tasks <- locationID:
	case <-b.ctx.Done():
	}
}

func (b *javLinkBatch) Wait() {
	if b == nil {
		return
	}

	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.tasks)
	}
	b.mu.Unlock()
	b.workers.Wait()
}

func (b *javLinkBatch) worker() {
	defer b.workers.Done()
	for locationID := range b.tasks {
		if err := b.ctx.Err(); err != nil {
			return
		}
		if err := processVideoLocationJavLink(b.ctx, locationID); err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			logging.Error("video location jav link failed location=%d err=%v", locationID, err)
		}
		if progress, _ := b.ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress); progress != nil {
			// Read the persisted result: skipped/unmatched work is not a successful scrape,
			// while files whose metadata was already linked still count in this scan.
			v, err := db.Default().GetVideoForJavScan(b.ctx, locationID)
			if err != nil {
				if b.ctx.Err() == nil {
					logging.Error("read directory scrape progress failed location=%d err=%v", locationID, err)
				}
			} else if v != nil && v.JavID != nil {
				progress.record(true)
			}
		}
	}
}

func finishJavLinkBatch(batch *javLinkBatch) {
	batch.Wait()
}

func processVideoLocationJavLink(ctx context.Context, locationID int64) error {
	v, err := db.Default().GetVideoForJavScan(ctx, locationID)
	if err != nil || v == nil {
		return err
	}

	if strings.EqualFold(strings.TrimSpace(v.JavScrapeOverride), models.JavScrapeOverrideSkip) {
		return nil
	}

	filename := filepath.Base(filepath.FromSlash(v.Filename))
	forcedCode := forcedJavScrapeCode(v.JavScrapeOverride)
	if forcedCode == "" {
		if v.JavID != nil {
			return nil
		}
		if v.DurationSec > 0 && v.DurationSec < 900 {
			return nil
		}
	} else if v.JavID != nil {
		if matchesForcedJavCode(v.JavCode, forcedCode) {
			return nil
		}
		if err := db.Default().ClearVideoLocationJavIDForVideo(ctx, v.LocationID, v.VideoID, v.UpdatedAt); err != nil {
			logging.Error("clear video location jav before forced scrape failed location=%d code=%s err=%v", v.LocationID, forcedCode, err)
			return err
		}
		v.JavID = nil
		v.JavCode = ""
	}

	candidates := javScrapeCodesForVideo(filename, forcedCode)
	localCodes := candidates.All()
	if len(localCodes) == 0 {
		return nil
	}
	// Manual records retain the entered spelling even when the provider uses a canonical code.
	if forcedCode != "" && forcedCode != localCodes[0] {
		localCodes = append([]string{forcedCode}, localCodes...)
	}
	if linked := linkExistingJav(ctx, v, localCodes); linked {
		return nil
	}

	info, err := scrape.ResolveJavByCodes(ctx, candidates)
	if errors.Is(err, scrape.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := db.Default().SaveJavInfoAndLinkLocationForVideo(ctx, info, v.LocationID, v.VideoID, v.UpdatedAt); err != nil {
		logging.Error("link video location->jav failed provider=%s location=%s code=%s err=%v", info.Provider.String(), filename, info.Code, err)
	} else {
		logging.Info("link video location->jav success provider=%s location=%s code=%s", info.Provider.String(), filename, info.Code)
		enqueueCover(info.Code)
	}
	return nil
}

func linkExistingJav(ctx context.Context, v *db.JavScanVideo, possibleCodes []string) bool {
	for _, code := range possibleCodes {
		existJav, err := db.Default().GetJavByCode(ctx, code)
		if err != nil {
			logging.Error("jav lookup existing failed location=%d code=%s err=%v", v.LocationID, code, err)
			continue
		}
		if existJav == nil {
			continue
		}
		if err := db.Default().SetVideoLocationJavIDForVideo(ctx, v.LocationID, v.VideoID, existJav.ID, v.UpdatedAt); err != nil {
			logging.Error("set video location jav failed location=%d code=%s err=%v", v.LocationID, code, err)
		} else {
			enqueueCover(existJav.Code)
		}
		return true
	}
	return false
}

func matchesForcedJavCode(linked, forced string) bool {
	if strings.EqualFold(strings.TrimSpace(linked), forced) {
		return true
	}
	fc2, ok := util.NormalizeFC2Code(forced)
	if !ok {
		return false
	}
	current, ok := util.NormalizeFC2Code(linked)
	return ok && current == fc2
}

func javScrapeCodesForVideo(filename, forcedCode string) util.JavCodeCandidates {
	forcedCode = strings.TrimSpace(forcedCode)
	if fc2, ok := util.NormalizeFC2Code(forcedCode); ok {
		return util.JavCodeCandidates{FC2: []string{fc2}}
	}
	if forcedCode != "" {
		return util.JavCodeCandidates{Censored: []string{forcedCode}, Uncensored: []string{forcedCode}}
	}
	return util.ExtractJavCodeCandidates(filename)
}

func forcedJavScrapeCode(override string) string {
	override = util.NormalizeJavScrapeOverride(override)
	if override == "" || override == models.JavScrapeOverrideSkip {
		return ""
	}
	return strings.TrimPrefix(override, models.JavScrapeOverrideManualPrefix)
}

func enqueueCover(code string) {
	code = strings.TrimSpace(code)
	if code == "" {
		return
	}
	cover.Enqueue(code)
}

// enqueueMissingCoversForDirectory 只补充指定目录中已关联 JAV 的缺失封面。
func enqueueMissingCoversForDirectory(ctx context.Context, directoryID int64) error {
	if !cover.Enabled() {
		return nil
	}
	codes, err := db.Default().ListJavCodesForDirectory(ctx, directoryID)
	if err != nil {
		return err
	}
	for _, c := range codes {
		code := strings.TrimSpace(c)
		if code == "" {
			continue
		}
		if cover.Exists(code) {
			continue
		}
		cover.Enqueue(code)
	}
	return nil
}
