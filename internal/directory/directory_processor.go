package directory

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

const (
	DirectoryProcessSidecar             = "sidecar"
	DirectoryProcessOrganize            = "organize"
	DirectoryProcessOrganizeWithSidecar = "organize_with_sidecar"
	DirectoryProcessLayoutPrefix        = "prefix"
	DirectoryProcessLayoutCode          = "code"
	DirectoryProcessLayoutIdol          = "idol"
	directoryOrganizeParent             = "JAV"
	directoryUnknownIdol                = "未知女优"
	directoryMultipleIdols              = "多女优"
	directoryMaxJoinedIdols             = 3
	directoryProcessReportName          = "JavBoss-整理报告.txt"
)

var (
	ErrInvalidDirectoryProcessMode   = errors.New("invalid directory process mode")
	ErrInvalidDirectoryProcessLayout = errors.New("invalid directory process layout")
	ErrInvalidDirectoryTargetFolder  = errors.New("invalid directory target folder")
	ErrDirectoryWorkInProgress       = errors.New("directory work in progress")
	errMediaRollback                 = errors.New("media move rollback failed")
)

// ProcessOptions controls file organization and NFO and cover generation.
type ProcessOptions struct {
	Mode            string `json:"mode"`
	Layout          string `json:"layout"`
	TargetFolder    string `json:"target_folder"`
	MoveAttachments bool   `json:"move_attachments"`
	OverwriteNFO    bool   `json:"overwrite_nfo"`
	ExportFanart    bool   `json:"export_fanart"`

	// 仅整理前的扫描设置。空集合表示没有确认任何位置，不能回退到数据库中的旧记录。
	scannedLocations map[int64]struct{}
}

// DirectoryProcessSummary records the result of one directory processing job.
type DirectoryProcessSummary struct {
	Locations                int
	Moved                    int
	AlreadyOrganized         int
	Sidecars                 int
	Skipped                  int
	Failed                   int
	EmptyDirectoriesRemoved  int
	MoveFailures             []DirectoryProcessIssue
	SkippedItems             []DirectoryProcessIssue
	SidecarFailures          []DirectoryProcessIssue
	DirectoryCleanupFailures []DirectoryProcessIssue
	emptyDirectoryCandidates []string
}

// DirectoryProcessIssue describes one file that was not fully processed.
type DirectoryProcessIssue struct {
	Code       string
	SourcePath string
	TargetPath string
	Reason     string
}

func directoryProcessMode(raw string) (mode string, status string, ok bool) {
	mode = strings.TrimSpace(raw)
	switch mode {
	case DirectoryProcessSidecar:
		return mode, DirectoryWorkGeneratingSidecar, true
	case DirectoryProcessOrganize:
		return mode, DirectoryWorkOrganizing, true
	case DirectoryProcessOrganizeWithSidecar:
		return mode, DirectoryWorkOrganizingWithSidecar, true
	default:
		return "", "", false
	}
}

func (m *Manager) activeDirectoryProcessingStatus(id int64) string {
	m.directoryProcessingMu.Lock()
	defer m.directoryProcessingMu.Unlock()
	return m.directoryProcessingStatus[id]
}

func (m *Manager) setDirectoryProcessingStatus(id int64, status string) {
	m.directoryProcessingMu.Lock()
	defer m.directoryProcessingMu.Unlock()
	if status == "" {
		delete(m.directoryProcessingStatus, id)
		return
	}
	m.directoryProcessingStatus[id] = status
}

func (options *ProcessOptions) normalize(root string) (string, error) {
	mode, status, ok := directoryProcessMode(options.Mode)
	if !ok {
		return "", ErrInvalidDirectoryProcessMode
	}
	options.Mode = mode
	options.Layout, ok = directoryProcessLayout(options.Layout)
	if !ok {
		return "", ErrInvalidDirectoryProcessLayout
	}
	if mode != DirectoryProcessSidecar {
		options.TargetFolder, ok = directoryProcessTargetFolder(root, options.TargetFolder)
		if !ok {
			return "", ErrInvalidDirectoryTargetFolder
		}
	}
	return status, nil
}

// StartDirectoryProcessing reserves the directory and starts an asynchronous filesystem job.
func (m *Manager) StartDirectoryProcessing(ctx context.Context, directory models.Directory, options ProcessOptions) error {
	if err := m.ctx.Err(); err != nil {
		return err
	}
	status, err := options.normalize(directory.Path)
	if err != nil {
		return err
	}
	if directory.ID <= 0 || directory.IsDelete {
		return errors.New("invalid directory")
	}
	m.directoryProcessingMu.Lock()
	if m.directoryProcessingStatus[directory.ID] != "" {
		m.directoryProcessingMu.Unlock()
		return ErrDirectoryWorkInProgress
	}
	m.directoryProcessingStatus[directory.ID] = status
	m.directoryProcessingMu.Unlock()
	release, err := m.CancelAndReserveDirectoryScan(ctx, directory.ID)
	if err != nil {
		m.setDirectoryProcessingStatus(directory.ID, "")
		return err
	}

	var scanCtx context.Context
	if options.Mode != DirectoryProcessSidecar {
		m.dirScanMu.Lock()
		scanCtx = m.dirScanActive[directory.ID].start(m.ctx)
		m.dirScanMu.Unlock()
		m.setDirectoryProcessingStatus(directory.ID, DirectoryWorkScanning)
	}
	go func() {
		defer m.setDirectoryProcessingStatus(directory.ID, "")
		defer release()

		startedAt := time.Now()
		var summary *DirectoryProcessSummary
		var processErr error
		if scanCtx != nil {
			options.scannedLocations, processErr = m.scanBeforeOrganizing(scanCtx, directory)
		}
		if processErr == nil {
			m.setDirectoryProcessingStatus(directory.ID, status)
			summary, processErr = ProcessDirectory(m.ctx, m.coverDir, directory, options)
		}
		finishedAt := time.Now()
		if processErr != nil {
			logging.Error("directory processing failed id=%d mode=%s err=%v", directory.ID, options.Mode, processErr)
		} else {
			logging.Info(
				"directory processing complete id=%d mode=%s locations=%d moved=%d already_organized=%d sidecars=%d skipped=%d failed=%d empty_directories_removed=%d cleanup_failed=%d",
				directory.ID,
				options.Mode,
				summary.Locations,
				summary.Moved,
				summary.AlreadyOrganized,
				summary.Sidecars,
				summary.Skipped,
				summary.Failed,
				summary.EmptyDirectoriesRemoved,
				len(summary.DirectoryCleanupFailures),
			)
		}
		if err := writeDirectoryProcessReport(
			directory.Path,
			options.Mode,
			options.Layout,
			summary,
			processErr,
			startedAt,
			finishedAt,
			options.TargetFolder,
		); err != nil {
			logging.Error("write directory processing report failed id=%d path=%s err=%v", directory.ID, directory.Path, err)
		}
	}()
	return nil
}

func (m *Manager) scanBeforeOrganizing(ctx context.Context, directory models.Directory) (map[int64]struct{}, error) {
	summary, seen, err := m.runScan(ctx, directory, "scan", true)

	// 与停止请求互斥，切换到文件操作时不释放目录，避免其他扫描或目录更新插入。
	m.dirScanMu.Lock()
	session := m.dirScanActive[directory.ID]
	session.reserve = true
	stopped := ctx.Err()
	session.cancel()
	m.dirScanMu.Unlock()
	if stopped != nil {
		return nil, stopped
	}
	if err != nil {
		return nil, fmt.Errorf("scan before organizing: %w", err)
	}
	if summary.Directories == 0 {
		return nil, errors.New("directory unavailable during scan")
	}
	return seen, nil
}

// directoryProcessTargetFolder accepts a folder name inside the selected directory.
func directoryProcessTargetFolder(root, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = directoryOrganizeParent
	}
	if value == "." || value == ".." || strings.HasSuffix(value, ".") ||
		strings.ContainsAny(value, `<>:"/\|?*`) || strings.ContainsFunc(value, unicode.IsControl) {
		return "", false
	}
	// Windows device names are invalid even with an extension.
	base, _, _ := strings.Cut(strings.ToUpper(value), ".")
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "", false
	}
	info, err := os.Lstat(filepath.Join(root, value))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err == nil && !info.IsDir() {
		return "", false
	}
	return value, true
}

func directoryProcessLayout(layout string) (string, bool) {
	switch strings.TrimSpace(layout) {
	case "", DirectoryProcessLayoutPrefix:
		return DirectoryProcessLayoutPrefix, true
	case DirectoryProcessLayoutCode:
		return DirectoryProcessLayoutCode, true
	case DirectoryProcessLayoutIdol:
		return DirectoryProcessLayoutIdol, true
	default:
		return "", false
	}
}

// ProcessDirectory organizes and/or writes Sidecar files for scraped locations.
func ProcessDirectory(ctx context.Context, coverDir string, directory models.Directory, options ProcessOptions) (*DirectoryProcessSummary, error) {
	if _, err := options.normalize(directory.Path); err != nil {
		return nil, err
	}
	if strings.TrimSpace(directory.Path) == "" {
		return nil, errors.New("directory path is empty")
	}

	items, err := db.Default().ListJavsForDirectoryProcessing(ctx, directory.ID)
	if err != nil {
		return nil, err
	}

	summary := &DirectoryProcessSummary{}
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		processJavItem(ctx, directory.Path, &items[i], options, coverDir, summary)
	}
	if summary.Moved > 0 {
		task.NotifyLocationPathsChanged()
	}
	cleanupEmptySourceDirectories(directory.Path, summary)
	return summary, ctx.Err()
}

func processJavItem(
	ctx context.Context,
	root string,
	item *models.Jav,
	options ProcessOptions,
	coverDir string,
	summary *DirectoryProcessSummary,
) {
	if item == nil || summary == nil {
		return
	}
	summary.Locations += len(item.Videos)
	code, prefix, ok := organizeCodeParts(item.Code)
	if !ok {
		summary.Skipped += len(item.Videos)
		for i := range item.Videos {
			summary.SkippedItems = append(summary.SkippedItems, DirectoryProcessIssue{
				Code:       strings.TrimSpace(item.Code),
				SourcePath: reportRelativePath(root, item.Videos[i].Path),
				Reason:     "番号为空或无法生成安全的目录名",
			})
		}
		return
	}

	for i := range item.Videos {
		if err := ctx.Err(); err != nil {
			return
		}
		video := &item.Videos[i]
		if _, seen := options.scannedLocations[video.LocationID]; options.scannedLocations != nil && !seen {
			summary.Skipped++
			summary.SkippedItems = append(summary.SkippedItems, DirectoryProcessIssue{
				Code:       code,
				SourcePath: reportRelativePath(root, video.Path),
				Reason:     "本次扫描未能确认该文件，已跳过整理",
			})
			continue
		}
		source, err := safeDirectoryFilePath(root, video.Path)
		if err != nil {
			summary.Failed++
			summary.MoveFailures = append(summary.MoveFailures, DirectoryProcessIssue{
				Code:       code,
				SourcePath: reportRelativePath(root, video.Path),
				Reason:     directoryProcessFailureReason(err),
			})
			logging.Error("resolve directory processing source failed path=%s err=%v", video.Path, err)
			continue
		}
		target := source
		if options.Mode != DirectoryProcessSidecar {
			group := prefix
			if options.Layout == DirectoryProcessLayoutCode {
				target, err = safeDirectoryFilePath(
					root,
					filepath.Join(options.TargetFolder, code, filepath.Base(source)),
				)
			} else {
				if options.Layout == DirectoryProcessLayoutIdol {
					group = organizeIdolComponent(item.Idols)
				}
				target, err = safeDirectoryFilePath(
					root,
					filepath.Join(options.TargetFolder, group, code, filepath.Base(source)),
				)
			}
			if err != nil {
				summary.Failed++
				summary.MoveFailures = append(summary.MoveFailures, DirectoryProcessIssue{
					Code:       code,
					SourcePath: reportRelativePath(root, source),
					Reason:     directoryProcessFailureReason(err),
				})
				logging.Error("resolve directory processing target failed path=%s err=%v", video.Path, err)
				continue
			}
			moved, moveErr := moveMediaGroup(ctx, root, video, source, target, options.MoveAttachments)
			if moveErr != nil {
				summary.Failed++
				summary.MoveFailures = append(summary.MoveFailures, DirectoryProcessIssue{
					Code:       code,
					SourcePath: reportRelativePath(root, source),
					TargetPath: reportRelativePath(root, target),
					Reason:     directoryProcessFailureReason(moveErr),
				})
				logging.Error("move directory media failed source=%s target=%s err=%v", source, target, moveErr)
				continue
			}
			if moved {
				summary.Moved++
				summary.emptyDirectoryCandidates = append(
					summary.emptyDirectoryCandidates,
					filepath.Dir(source),
				)
			} else {
				summary.AlreadyOrganized++
			}
		}

		if options.Mode == DirectoryProcessSidecar || options.Mode == DirectoryProcessOrganizeWithSidecar {
			if err := writeJavSidecars(target, item, coverDir, options.OverwriteNFO, options.ExportFanart); err != nil {
				summary.Failed++
				summary.SidecarFailures = append(summary.SidecarFailures, DirectoryProcessIssue{
					Code:       code,
					SourcePath: reportRelativePath(root, target),
					Reason:     directoryProcessFailureReason(err),
				})
				logging.Error("write JAV Sidecar failed path=%s code=%s err=%v", target, item.Code, err)
				continue
			}
			summary.Sidecars++
		}
	}
}

func organizeIdolComponent(idols []models.JavIdol) string {
	names := make([]string, 0, len(idols))
	seen := make(map[string]struct{}, len(idols))
	for i := range idols {
		name := firstNonEmptyString(
			idols[i].ChineseName,
			idols[i].Name,
			idols[i].RomanName,
		)
		name = sanitizeOrganizeComponent(name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, name)
	}
	if len(names) == 0 {
		return directoryUnknownIdol
	}
	if len(names) > directoryMaxJoinedIdols {
		return directoryMultipleIdols
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return strings.Join(names, "，")
}

func organizeCodeParts(raw string) (code string, prefix string, ok bool) {
	code = sanitizeOrganizeComponent(strings.ToUpper(strings.TrimSpace(raw)))
	if code == "" {
		return "", "", false
	}
	if index := strings.IndexAny(code, "-_"); index > 0 {
		prefix = code[:index]
	} else {
		prefix = "OTHER"
	}
	prefix = sanitizeOrganizeComponent(prefix)
	return code, prefix, prefix != ""
}

func sanitizeOrganizeComponent(value string) string {
	var builder strings.Builder
	lastSeparator := false
	for _, r := range value {
		allowed := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.'
		if allowed {
			builder.WriteRune(r)
			lastSeparator = false
			continue
		}
		if !lastSeparator {
			builder.WriteByte('_')
			lastSeparator = true
		}
	}
	return strings.Trim(builder.String(), " ._-")
}

func reportRelativePath(root, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "（未知）"
	}
	cleaned := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(cleaned) {
		if relative, err := filepath.Rel(filepath.Clean(root), cleaned); err == nil &&
			relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			cleaned = relative
		}
	}
	return filepath.ToSlash(cleaned)
}

func pathWithinDirectory(root, path string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func addDirectoryCleanupFailure(
	root string,
	path string,
	reason string,
	summary *DirectoryProcessSummary,
) {
	if summary == nil {
		return
	}
	summary.DirectoryCleanupFailures = append(
		summary.DirectoryCleanupFailures,
		DirectoryProcessIssue{
			SourcePath: reportRelativePath(root, path),
			Reason:     reason,
		},
	)
}

func cleanupEmptySourceDirectories(root string, summary *DirectoryProcessSummary) {
	if summary == nil || len(summary.emptyDirectoryCandidates) == 0 {
		return
	}
	root = filepath.Clean(strings.TrimSpace(root))
	if !filepath.IsAbs(root) {
		addDirectoryCleanupFailure(root, root, "所选目录不是有效的绝对路径", summary)
		return
	}

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		addDirectoryCleanupFailure(root, root, directoryProcessFailureReason(err), summary)
		return
	}

	candidates := make(map[string]struct{})
	for _, candidate := range summary.emptyDirectoryCandidates {
		current := filepath.Clean(candidate)
		for current != root && pathWithinDirectory(root, current) {
			candidates[current] = struct{}{}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
	}
	paths := make([]string, 0, len(candidates))
	for path := range candidates {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool {
		return len(paths[i]) > len(paths[j])
	})

	for _, path := range paths {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			addDirectoryCleanupFailure(root, path, directoryProcessFailureReason(err), summary)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			addDirectoryCleanupFailure(root, path, "为避免越过符号链接，未自动删除此目录", summary)
			continue
		}
		if !info.IsDir() {
			continue
		}

		realPath, err := filepath.EvalSymlinks(path)
		if err != nil {
			addDirectoryCleanupFailure(root, path, directoryProcessFailureReason(err), summary)
			continue
		}
		relativePath, err := filepath.Rel(root, path)
		if err != nil {
			addDirectoryCleanupFailure(root, path, directoryProcessFailureReason(err), summary)
			continue
		}
		expectedRealPath := filepath.Join(realRoot, relativePath)
		if !pathWithinDirectory(realRoot, realPath) ||
			filepath.Clean(realPath) != filepath.Clean(expectedRealPath) {
			addDirectoryCleanupFailure(root, path, "为避免越过符号链接，未自动删除此目录", summary)
			continue
		}

		entries, err := os.ReadDir(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			addDirectoryCleanupFailure(root, path, directoryProcessFailureReason(err), summary)
			continue
		}
		if len(entries) != 0 {
			continue
		}
		if err := os.Remove(path); err != nil {
			addDirectoryCleanupFailure(root, path, directoryProcessFailureReason(err), summary)
			logging.Error("remove empty source directory failed path=%s err=%v", path, err)
			continue
		}
		summary.EmptyDirectoriesRemoved++
	}
	summary.emptyDirectoryCandidates = nil
}

func directoryProcessFailureReason(err error) string {
	if err == nil {
		return "未知错误"
	}
	message := err.Error()
	switch {
	case errors.Is(err, errMediaRollback):
		return "移动失败且未能完全还原，请检查源文件和目标文件后重新扫描。 " + message
	case errors.Is(err, context.Canceled):
		return "任务已取消"
	case errors.Is(err, db.ErrVideoLocationPathConflict):
		return "目标路径已有视频记录"
	case strings.Contains(message, "target already exists"):
		return "目标位置已存在同名文件"
	case strings.Contains(message, "existing NFO is not managed by JavBoss"):
		return "已有非 JavBoss 管理的 NFO，未覆盖该文件"
	case errors.Is(err, os.ErrPermission):
		return "没有足够的文件或目录访问权限"
	case errors.Is(err, os.ErrNotExist):
		return "源文件或相关目录不存在"
	default:
		return message
	}
}

func directoryProcessModeDisplay(mode string) string {
	switch mode {
	case DirectoryProcessSidecar:
		return "仅生成 NFO 和封面"
	case DirectoryProcessOrganize:
		return "仅整理目录"
	case DirectoryProcessOrganizeWithSidecar:
		return "整理目录并生成 NFO 和封面"
	default:
		return mode
	}
}

func directoryProcessLayoutDisplay(layout, targetFolder string) string {
	switch layout {
	case DirectoryProcessLayoutCode:
		return fmt.Sprintf("按完整番号（%s/番号）", targetFolder)
	case DirectoryProcessLayoutIdol:
		return fmt.Sprintf("按女优（%s/女优/番号）", targetFolder)
	default:
		return fmt.Sprintf("按番号前缀（%s/前缀/番号）", targetFolder)
	}
}

func reportLineValue(value string) string {
	return strings.NewReplacer("\r", `\r`, "\n", `\n`, "\t", `\t`).Replace(value)
}

func writeDirectoryProcessIssueSection(
	builder *strings.Builder,
	title string,
	sourceLabel string,
	items []DirectoryProcessIssue,
) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(builder, "\n【%s】\n", title)
	for i := range items {
		issue := items[i]
		label := strings.TrimSpace(issue.Code)
		if label == "" {
			label = filepath.Base(filepath.FromSlash(issue.SourcePath))
		}
		fmt.Fprintf(builder, "\n%d. %s\n", i+1, reportLineValue(label))
		fmt.Fprintf(builder, "%s：%s\n", sourceLabel, reportLineValue(issue.SourcePath))
		if issue.TargetPath != "" {
			fmt.Fprintf(builder, "目标文件：%s\n", reportLineValue(issue.TargetPath))
		}
		fmt.Fprintf(builder, "原因：%s\n", reportLineValue(issue.Reason))
	}
}

func writeDirectoryProcessReport(
	root string,
	mode string,
	layout string,
	summary *DirectoryProcessSummary,
	processErr error,
	startedAt time.Time,
	finishedAt time.Time,
	targetFolder string,
) error {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" || !filepath.IsAbs(root) {
		return errors.New("directory report root must be absolute")
	}
	if summary == nil {
		summary = &DirectoryProcessSummary{}
	}

	var builder strings.Builder
	builder.WriteString("JavBoss 目录整理报告\n\n")
	fmt.Fprintf(&builder, "开始时间：%s\n", startedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&builder, "完成时间：%s\n", finishedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&builder, "处理模式：%s\n", directoryProcessModeDisplay(mode))
	if mode != DirectoryProcessSidecar {
		fmt.Fprintf(&builder, "整理方式：%s\n", directoryProcessLayoutDisplay(layout, targetFolder))
	}
	if processErr != nil {
		fmt.Fprintf(&builder, "任务结果：未完成（%s）\n", reportLineValue(directoryProcessFailureReason(processErr)))
	} else {
		builder.WriteString("任务结果：已完成\n")
	}
	fmt.Fprintf(&builder, "\n参与处理视频：%d\n", summary.Locations)
	fmt.Fprintf(&builder, "成功移动：%d\n", summary.Moved)
	fmt.Fprintf(&builder, "已经位于目标位置：%d\n", summary.AlreadyOrganized)
	fmt.Fprintf(&builder, "未满足整理条件：%d\n", summary.Skipped)
	fmt.Fprintf(&builder, "移动失败：%d\n", len(summary.MoveFailures))
	fmt.Fprintf(&builder, "NFO/封面生成成功：%d\n", summary.Sidecars)
	fmt.Fprintf(&builder, "NFO/封面生成失败：%d\n", len(summary.SidecarFailures))
	fmt.Fprintf(&builder, "已删除空目录：%d\n", summary.EmptyDirectoriesRemoved)
	fmt.Fprintf(&builder, "空目录清理失败：%d\n", len(summary.DirectoryCleanupFailures))

	writeDirectoryProcessIssueSection(&builder, "移动失败", "源文件", summary.MoveFailures)
	writeDirectoryProcessIssueSection(&builder, "未满足整理条件", "源文件", summary.SkippedItems)
	writeDirectoryProcessIssueSection(&builder, "NFO/封面生成失败", "源文件", summary.SidecarFailures)
	writeDirectoryProcessIssueSection(
		&builder,
		"空目录清理失败",
		"目录",
		summary.DirectoryCleanupFailures,
	)

	reportPath := filepath.Join(root, directoryProcessReportName)
	if err := writeFileAtomically(reportPath, strings.NewReader(builder.String()), 0o644); err != nil {
		return fmt.Errorf("write processing report: %w", err)
	}
	return nil
}

func safeDirectoryFilePath(root, relative string) (string, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" || !filepath.IsAbs(root) {
		return "", errors.New("directory root must be absolute")
	}
	relative = filepath.Clean(filepath.FromSlash(strings.TrimSpace(relative)))
	if relative == "" || relative == "." || filepath.IsAbs(relative) {
		return "", errors.New("relative file path is invalid")
	}
	target := filepath.Clean(filepath.Join(root, relative))
	check, err := filepath.Rel(root, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", errors.New("file path escapes directory root")
	}
	return target, nil
}

var attachmentExtensions = map[string]struct{}{
	".aac":  {},
	".ass":  {},
	".flac": {},
	".jpg":  {},
	".jpeg": {},
	".mka":  {},
	".mp3":  {},
	".nfo":  {},
	".png":  {},
	".ssa":  {},
	".srt":  {},
	".vtt":  {},
	".webp": {},
}

func moveMediaGroup(ctx context.Context, root string, video *models.Video, source, target string, moveAttachments bool) (bool, error) {
	source = filepath.Clean(source)
	target = filepath.Clean(target)
	info, err := os.Lstat(source)
	if err != nil {
		return false, fmt.Errorf("inspect source: %w", err)
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("source is not a regular file")
	}
	if video.LocationID > 0 && (video.Size != info.Size() || !video.ModifiedAt.Equal(info.ModTime())) {
		return false, errors.New("视频在扫描后发生变化，请重新扫描")
	}
	if source == target {
		return false, nil
	}
	relativePath, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(relativePath) {
		return false, errors.New("invalid target path")
	}

	files := []string{source}
	if moveAttachments {
		sourceDir := filepath.Dir(source)
		stem := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
		entries, err := os.ReadDir(sourceDir)
		if err != nil {
			return false, fmt.Errorf("read source directory: %w", err)
		}
		for _, entry := range entries {
			if entry.IsDir() || entry.Name() == filepath.Base(source) {
				continue
			}
			name := entry.Name()
			if !strings.HasPrefix(name, stem+".") && !strings.HasPrefix(name, stem+"-") {
				continue
			}
			if _, ok := attachmentExtensions[strings.ToLower(filepath.Ext(name))]; !ok {
				continue
			}
			candidate := filepath.Join(sourceDir, name)
			candidateInfo, err := os.Lstat(candidate)
			if err != nil || !candidateInfo.Mode().IsRegular() {
				continue
			}
			files = append(files, candidate)
		}
	}

	targetDir := filepath.Dir(target)
	for _, file := range files {
		next := filepath.Join(targetDir, filepath.Base(file))
		if _, err := os.Lstat(next); err == nil {
			return false, fmt.Errorf("target already exists: %s", next)
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, fmt.Errorf("inspect target %s: %w", next, err)
		}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return false, fmt.Errorf("create target directory: %w", err)
	}

	moved := make([][2]string, 0, len(files))
	// 只还原本次实际移动的文件，不能把目标目录中原有的附属文件也移回去。
	rollback := func(cause error) (bool, error) {
		for i := len(moved) - 1; i >= 0; i-- {
			from, to := moved[i][1], moved[i][0]
			_, err := os.Lstat(to)
			if errors.Is(err, os.ErrNotExist) {
				err = os.Rename(from, to)
			} else if err == nil {
				err = os.ErrExist
			}
			if err != nil {
				cause = errors.Join(cause, fmt.Errorf("%w: %s -> %s: %w", errMediaRollback, from, to, err))
			}
		}
		return false, cause
	}
	for _, file := range files {
		next := filepath.Join(targetDir, filepath.Base(file))
		if err := os.Rename(file, next); err != nil {
			return rollback(fmt.Errorf("move %s: %w", file, err))
		}
		moved = append(moved, [2]string{file, next})
	}
	if video.LocationID > 0 {
		if _, err := db.Default().UpdateVideoLocationPath(ctx, video.LocationID, filepath.ToSlash(relativePath), video.ModifiedAt); err != nil {
			return rollback(err)
		}
	}
	return true, nil
}

type jellyfinNFO struct {
	XMLName       xml.Name        `xml:"movie"`
	Generator     string          `xml:"generator"`
	Title         string          `xml:"title"`
	OriginalTitle string          `xml:"originaltitle,omitempty"`
	SortTitle     string          `xml:"sorttitle,omitempty"`
	UniqueID      jellyfinUnique  `xml:"uniqueid"`
	Premiered     string          `xml:"premiered,omitempty"`
	Year          int             `xml:"year,omitempty"`
	Runtime       int             `xml:"runtime,omitempty"`
	Studio        string          `xml:"studio,omitempty"`
	Set           *jellyfinSet    `xml:"set,omitempty"`
	Genres        []string        `xml:"genre,omitempty"`
	Tags          []string        `xml:"tag,omitempty"`
	Actors        []jellyfinActor `xml:"actor,omitempty"`
}

type jellyfinUnique struct {
	Type    string `xml:"type,attr"`
	Default bool   `xml:"default,attr"`
	Value   string `xml:",chardata"`
}

type jellyfinSet struct {
	Name string `xml:"name"`
}

type jellyfinActor struct {
	Name string `xml:"name"`
}

func makeJellyfinNFO(item *models.Jav) jellyfinNFO {
	code := strings.ToUpper(strings.TrimSpace(item.Code))
	originalTitle := strings.TrimSpace(item.Title)
	title := code
	if originalTitle != "" {
		title = strings.TrimSpace(code + " " + originalTitle)
	}
	result := jellyfinNFO{
		Generator:     "JavBoss",
		Title:         title,
		OriginalTitle: originalTitle,
		SortTitle:     code,
		UniqueID: jellyfinUnique{
			Type:    "javboss",
			Default: true,
			Value:   code,
		},
		Runtime: item.DurationMin,
	}
	if item.ReleaseUnix > 0 {
		released := time.Unix(item.ReleaseUnix, 0).UTC()
		result.Premiered = released.Format("2006-01-02")
		result.Year, _ = strconv.Atoi(released.Format("2006"))
	}
	if item.Studio != nil {
		result.Studio = strings.TrimSpace(item.Studio.Name)
	}
	if item.Series != nil && strings.TrimSpace(item.Series.Name) != "" {
		result.Set = &jellyfinSet{Name: strings.TrimSpace(item.Series.Name)}
	}

	seen := map[string]struct{}{}
	for _, tag := range item.Tags {
		name := strings.TrimSpace(tag.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result.Genres = append(result.Genres, name)
	}
	if item.IsUncensored != nil {
		if *item.IsUncensored {
			result.Tags = append(result.Tags, "无码")
		} else {
			result.Tags = append(result.Tags, "有码")
		}
	}
	for _, idol := range item.Idols {
		name := firstNonEmptyString(idol.ChineseName, idol.Name, idol.RomanName)
		if name != "" {
			result.Actors = append(result.Actors, jellyfinActor{Name: name})
		}
	}
	return result
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func writeJavSidecars(videoPath string, item *models.Jav, coverDir string, overwriteNFO, exportFanart bool) error {
	info, err := os.Stat(videoPath)
	if err != nil {
		return fmt.Errorf("inspect video: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("video is not a regular file")
	}

	base := strings.TrimSuffix(videoPath, filepath.Ext(videoPath))
	nfoPath := base + ".nfo"
	owned, err := canWriteJavBossNFO(nfoPath, overwriteNFO)
	if err != nil {
		return err
	}
	if err := writeNFOFile(nfoPath, makeJellyfinNFO(item)); err != nil {
		return err
	}

	if coverPath, ok := cover.FindPath(coverDir, item.Code); ok {
		portraitPath := base + "-poster.jpg"
		writePortrait, err := canWriteSidecarImage(portraitPath, owned)
		if err != nil {
			return err
		}
		if writePortrait {
			if err := writePortraitSidecar(coverPath, portraitPath, item.CoverCropPosition); err != nil {
				return fmt.Errorf("write portrait: %w", err)
			}
		}
		if exportFanart {
			fanartPath := base + "-fanart" + strings.ToLower(filepath.Ext(coverPath))
			writeFanart, err := canWriteSidecarImage(fanartPath, owned)
			if err != nil {
				return err
			}
			if writeFanart {
				if err := copyFileAtomically(coverPath, fanartPath); err != nil {
					return fmt.Errorf("write fanart: %w", err)
				}
			}
		}
	}
	return nil
}

func canWriteSidecarImage(path string, owned bool) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect sidecar image: %w", err)
	}
	return owned, nil
}

func canWriteJavBossNFO(path string, overwriteNFO bool) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read existing NFO: %w", err)
	}
	owned := strings.Contains(string(data), "<generator>JavBoss</generator>")
	if !owned && !overwriteNFO {
		return false, errors.New("existing NFO is not managed by JavBoss")
	}
	return owned, nil
}

func writeNFOFile(path string, value jellyfinNFO) error {
	var builder strings.Builder
	builder.WriteString(xml.Header)
	encoder := xml.NewEncoder(&builder)
	encoder.Indent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode NFO: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("finish NFO: %w", err)
	}
	return writeFileAtomically(path, strings.NewReader(builder.String()), 0o644)
}

func copyFileAtomically(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	return writeFileAtomically(target, input, 0o644)
}

func writeFileAtomically(target string, input io.Reader, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(target), ".javboss-sidecar-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if _, err := io.Copy(temp, input); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	renameErr := os.Rename(tempPath, target)
	if renameErr == nil {
		return nil
	}
	if _, err := os.Stat(target); err != nil {
		return renameErr
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(tempPath, target)
}
