package directory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/models"
	"javboss/internal/util"
	"javboss/internal/video/screenshot"
)

// FileEntry 表示扫描过程中发现的一个视频文件及其可持久化元数据。
type FileEntry struct {
	DirectoryID   int64
	DirectoryPath string
	RelativePath  string
	AbsolutePath  string
	Filename      string
	Size          int64
	ModifiedAt    time.Time
	Fingerprint   string
	PathKey       string
	DurationSec   int64
	MediaInfo     models.MediaInfo
	CloudScanMode bool
}

// Summary 汇总一次目录扫描产生的文件与目录变更数量。
type Summary struct {
	FilesSeen   int
	Inserted    int
	Updated     int
	Removed     int
	Duration    time.Duration
	Directories int
	ReadErrors  int
}

// 每层只保留尚未匹配的位置和子目录，已完成的子目录从父级移除。
type syncState struct {
	pendingFiles map[string]*models.VideoLocation
	subdirs      map[string]*syncState
	javLinks     *javLinkBatch
}

func (state *syncState) subdirectory(name string) *syncState {
	if child := state.subdirs[name]; child != nil {
		return child
	}
	if state.subdirs == nil {
		state.subdirs = make(map[string]*syncState)
	}
	child := &syncState{javLinks: state.javLinks}
	state.subdirs[name] = child
	return child
}

// loadDirectorySyncState 按数据库中使用的斜杠相对路径，将已有位置分到所属目录。
func loadDirectorySyncState(ctx context.Context, directoryID int64, javLinks *javLinkBatch) (*syncState, error) {
	locations, err := db.Default().VideoLocationsByDirectory(ctx, directoryID)
	if err != nil {
		return nil, err
	}
	root := &syncState{javLinks: javLinks}
	for i := range locations {
		loc := &locations[i]
		state := root
		remaining := loc.RelativePath
		for {
			name, rest, found := strings.Cut(remaining, "/")
			if !found {
				break
			}
			state = state.subdirectory(name)
			remaining = rest
		}
		if state.pendingFiles == nil {
			state.pendingFiles = make(map[string]*models.VideoLocation)
		}
		state.pendingFiles[loc.RelativePath] = loc
	}
	return root, nil
}

// ScanDirectory 同步扫描一个目录并与数据库对账，同时等待本次 JAV 关联队列处理完成。
func (m *Manager) ScanDirectory(ctx context.Context, directory models.Directory) (*Summary, error) {
	return m.scanDirectory(ctx, directory, false)
}

func (m *Manager) scanDirectory(ctx context.Context, directory models.Directory, skipExistingEnrichment bool) (*Summary, error) {
	if directory.ID == 0 || directory.IsDelete {
		return &Summary{}, nil
	}
	scanCtx, finish, err := m.acquireDirectoryScanSession(ctx, directory.ID)
	if err != nil {
		return nil, err
	}
	defer finish()

	return m.runScan(scanCtx, directory, "scan", skipExistingEnrichment)
}

// runDirectoryScanWithSession 在已取得目录扫描会话的前提下执行文件对账、等待 JAV 关联，最后保存扫描摘要。
func runDirectoryScanWithSession(scanCtx context.Context, directory models.Directory, javLinks *javLinkBatch) (*Summary, error) {
	start := time.Now()
	summary := &Summary{}
	javLinksFinished := false
	defer func() {
		if !javLinksFinished {
			javLinks.Wait()
		}
	}()
	logging.Info("sync directory start: id=%d path=%s", directory.ID, directory.Path)

	state, err := loadDirectorySyncState(scanCtx, directory.ID, javLinks)
	if err != nil {
		return nil, err
	}
	scanned, err := reconcileDirectoryContents(scanCtx, directory, state, summary)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			logging.Info("sync directory canceled: id=%d path=%s", directory.ID, directory.Path)
		} else {
			logging.Error("sync directory failed: id=%d path=%s err=%v", directory.ID, directory.Path, err)
		}
		return nil, err
	}
	if scanned {
		summary.Directories = 1
	}

	// JAV 关联属于本次目录扫描的一部分。必须等待该目录自己的批次完成后，
	// 才记录完成时间并允许外层释放扫描会话。
	javLinks.Wait()
	javLinksFinished = true
	if err := scanCtx.Err(); err != nil {
		return nil, err
	}
	summary.Duration = time.Since(start)
	if scanned {
		lastScanSummary := models.DirectoryScanSummary{
			FilesSeen:        summary.FilesSeen,
			Inserted:         summary.Inserted,
			Updated:          summary.Updated,
			Removed:          summary.Removed,
			DurationMS:       summary.Duration.Milliseconds(),
			FinishedAtUnixMS: time.Now().UnixMilli(),
		}
		if err := db.Default().UpdateDirectoryLastScanSummary(scanCtx, directory.ID, lastScanSummary); err != nil {
			return nil, err
		}
	}
	logging.Info(
		"sync directory summary: id=%d path=%s scanned=%t files_seen=%d inserted=%d updated=%d removed=%d read_errors=%d duration=%s",
		directory.ID,
		directory.Path,
		scanned,
		summary.FilesSeen,
		summary.Inserted,
		summary.Updated,
		summary.Removed,
		summary.ReadErrors,
		summary.Duration,
	)
	return summary, nil
}

// StartManualDirectoryScan 先占用目录扫描会话，再异步执行一次手动扫描。
// 在返回前完成会话占用，可确保并发手动请求得到确定的冲突响应。
func (m *Manager) StartManualDirectoryScan(directory models.Directory, skipExistingEnrichment bool) error {
	if directory.ID <= 0 || directory.IsDelete {
		return errors.New("invalid directory")
	}

	scanCtx, finish, err := m.acquireDirectoryScanSession(m.ctx, directory.ID)
	if err != nil {
		return err
	}
	go func() {
		defer finish()
		_, scanErr := m.runScan(scanCtx, directory, "manual", skipExistingEnrichment)
		if scanErr != nil && !errors.Is(scanErr, context.Canceled) {
			logging.Error("manual directory scan failed: id=%d path=%s err=%v", directory.ID, directory.Path, scanErr)
		}
	}()
	return nil
}

// reconcileDirectoryContents 校验目录可用性，并将磁盘内容与数据库文件位置进行对账。
func reconcileDirectoryContents(ctx context.Context, dir models.Directory, state *syncState, summary *Summary) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	info, statErr := os.Stat(dir.Path)
	if statErr != nil {
		if util.IsPathUnavailable(statErr) {
			if err := db.Default().SetDirectoryMissing(ctx, dir.ID, true); err != nil {
				logging.Error("mark directory missing failed id=%d path=%s err=%v", dir.ID, dir.Path, err)
			}
			return false, nil
		}
		return false, fmt.Errorf("stat directory %s: %w", dir.Path, statErr)
	}
	if !info.IsDir() {
		if err := db.Default().SetDirectoryMissing(ctx, dir.ID, true); err != nil {
			logging.Error("mark directory missing failed id=%d path=%s err=%v", dir.ID, dir.Path, err)
		}
		return false, nil
	}
	if dir.Missing {
		if err := db.Default().SetDirectoryMissing(ctx, dir.ID, false); err != nil {
			logging.Error("clear directory missing failed id=%d path=%s err=%v", dir.ID, dir.Path, err)
		}
	}

	if err := walkAndReconcileVideoFiles(ctx, dir, state, summary); err != nil {
		return false, err
	}
	return true, nil
}

// walkAndReconcileVideoFiles 按名称深度优先扫描，仅清理完整读取的目录。
func walkAndReconcileVideoFiles(ctx context.Context, directory models.Directory, state *syncState, summary *Summary) error {
	return walkVideoTree(ctx, directory, state, summary, os.ReadDir)
}

func walkVideoTree(ctx context.Context, directory models.Directory, state *syncState, summary *Summary, readDir func(string) ([]fs.DirEntry, error)) error {
	directory.Path = filepath.Clean(directory.Path)
	progress, _ := ctx.Value(directoryScanProgressKey{}).(*directoryScanProgress)
	var walk func(string, *syncState) error
	walk = func(dirPath string, current *syncState) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := readDir(dirPath)
		if readErr != nil {
			summary.ReadErrors++
			logging.Info("warning: incomplete directory read, skipping cleanup: path=%s err=%v", dirPath, readErr)
			if dirPath == directory.Path && len(entries) == 0 {
				return fmt.Errorf("read directory %s: %w", dirPath, readErr)
			}
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			candidatePath := filepath.Join(dirPath, entry.Name())
			if entry.IsDir() {
				if err := walk(candidatePath, current.subdirectory(entry.Name())); err != nil {
					return err
				}
				// 子目录自行决定是否清理，父目录不能再次处理它的记录。
				delete(current.subdirs, entry.Name())
				continue
			}
			progress.recordFile()
			if err := reconcileVideoFile(ctx, directory, current, summary, candidatePath, entry); err != nil {
				return err
			}
		}
		// 读取不完整时无法确定未列出的文件或整个子目录是否已被删除。
		if readErr != nil {
			return ctx.Err()
		}
		return current.deleteUnprocessedVideoLocations(ctx, summary)
	}
	return walk(directory.Path, state)
}

func reconcileVideoFile(ctx context.Context, directory models.Directory, state *syncState, summary *Summary, candidatePath string, entry fs.DirEntry) error {
	if !util.IsVideoCandidate(candidatePath) {
		return nil
	}

	info, err := entry.Info()
	if err != nil {
		summary.ReadErrors++
		logging.Error("skip unreadable video file: path=%s err=%v", candidatePath, err)
		return nil
	}

	// 计算相对路径，确保只处理目录内的文件（防止符号链接等越界）
	relativePath, err := filepath.Rel(directory.Path, candidatePath)
	if err != nil {
		return err
	}
	if !filepath.IsLocal(relativePath) {
		return nil
	}

	relativePath = filepath.ToSlash(relativePath)
	modTime := info.ModTime().UTC()
	summary.FilesSeen++

	// If file unchanged (size + mtime), skip probe and DB touches but mark as seen.
	if existingLoc, ok := state.pendingFiles[relativePath]; ok {
		existingVideo := &existingLoc.Video
		if existingVideo.ID != 0 && existingVideo.Size == info.Size() && existingLoc.ModifiedAt.Equal(modTime) {
			delete(state.pendingFiles, relativePath)
			if err := state.javLinks.Enqueue(existingLoc); err != nil {
				return err
			}
			if directory.CloudScanMode {
				screenshot.EnqueueCloudThumbnail(existingVideo, existingLoc)
			}
			return nil
		}
	}

	logging.Info("scan file: root=%s path=%s size=%d", directory.Path, relativePath, info.Size())

	meta, err := util.ProbeVideoContext(ctx, candidatePath)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		logging.Error("probe video metadata error: %v", err)
		return nil
	}
	fingerprint := meta.FingerprintV2(info.Size())
	durationSec := int64(math.Round(meta.DurationSeconds))

	fileEntry := &FileEntry{
		DirectoryID:   directory.ID,
		DirectoryPath: directory.Path,
		RelativePath:  relativePath,
		AbsolutePath:  candidatePath,
		Filename:      info.Name(),
		Size:          info.Size(),
		ModifiedAt:    modTime,
		Fingerprint:   fingerprint,
		DurationSec:   durationSec,
		MediaInfo:     *meta,
		CloudScanMode: directory.CloudScanMode,
	}

	return upsertVideo(ctx, fileEntry, state, summary)
}

// upsertVideo 根据文件指纹复用或创建视频，并写入当前目录中的文件位置。
func upsertVideo(ctx context.Context, entry *FileEntry, state *syncState, summary *Summary) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	// 已存在：检测元信息/文件是否变化，必要时更新
	var video *models.Video
	if entry.Fingerprint != "" {
		existingVideo, err := db.Default().GetVideoByFingerprint(ctx, entry.Fingerprint)
		if err != nil {
			logging.Error("lookup video by fingerprint failed, skip: path=%s err=%v", entry.AbsolutePath, err)
			return nil
		}
		video = existingVideo
	}

	if video != nil {
		if err := upsertLocationForEntry(ctx, video, entry, state); err != nil {
			logging.Error("save video location failed, skip: path=%s err=%v", entry.AbsolutePath, err)
			return nil
		}
		return nil
	}

	video = &models.Video{
		DirectoryID: entry.DirectoryID,
		Size:        entry.Size,
		Fingerprint: entry.Fingerprint,
		DurationSec: entry.DurationSec,
		MediaInfo:   entry.MediaInfo,
	}

	if err := db.Default().CreateVideo(ctx, video); err != nil {
		// Another directory scan may have inserted the same globally unique fingerprint between
		// our lookup and create. Reuse that row so this directory's location is not skipped.
		existingVideo, lookupErr := db.Default().GetVideoByFingerprint(ctx, entry.Fingerprint)
		if lookupErr != nil || existingVideo == nil {
			logging.Error("create video failed, skip: path=%s err=%v", entry.AbsolutePath, err)
			return nil
		}
		video = existingVideo
		if err := upsertLocationForEntry(ctx, video, entry, state); err != nil {
			logging.Error("save video location after concurrent insert failed, skip: path=%s err=%v", entry.AbsolutePath, err)
		}
		return nil
	}
	summary.Inserted++
	if err := upsertLocationForEntry(ctx, video, entry, state); err != nil {
		logging.Error("save video location failed, skip: path=%s err=%v", entry.AbsolutePath, err)
		return nil
	}
	if !entry.CloudScanMode {
		video.ModifiedAt = entry.ModifiedAt
		screenshot.EnqueueThumbnailContext(ctx, video)
	}
	return nil
}

// upsertLocationForEntry 保存视频文件位置，并加入本次 JAV 关联队列。
func upsertLocationForEntry(ctx context.Context, video *models.Video, entry *FileEntry, state *syncState) error {
	if entry.MediaInfo.Complete() && !video.MediaInfo.Complete() {
		if _, err := db.Default().FillVideoMediaInfo(ctx, video.ID, entry.MediaInfo); err != nil {
			return err
		}
		video.MediaInfo = entry.MediaInfo
	}
	loc, err := db.Default().UpsertVideoLocation(ctx, video.ID, entry.DirectoryID, entry.RelativePath, entry.ModifiedAt)
	if err != nil {
		return err
	}
	if loc != nil {
		delete(state.pendingFiles, loc.RelativePath)
		if err := state.javLinks.Enqueue(loc); err != nil {
			return err
		}
		if entry.CloudScanMode {
			screenshot.EnqueueCloudThumbnail(video, loc)
		}
	}
	return nil
}

// 已遍历的子目录均已移除，剩余子树对应本次未读到的目录。
func (state *syncState) appendStaleIDs(ids []int64) []int64 {
	for _, loc := range state.pendingFiles {
		ids = append(ids, loc.ID)
	}
	for _, child := range state.subdirs {
		ids = child.appendStaleIDs(ids)
	}
	return ids
}

func (state *syncState) deleteUnprocessedVideoLocations(ctx context.Context, summary *Summary) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	staleIDs := state.appendStaleIDs(nil)
	if len(staleIDs) == 0 {
		return nil
	}

	logging.Info("deleting stale video locations: count=%d", len(staleIDs))
	if err := db.Default().DeleteVideoLocationsByIDs(ctx, staleIDs); err != nil {
		return err
	}
	summary.Removed += len(staleIDs)
	return nil
}
