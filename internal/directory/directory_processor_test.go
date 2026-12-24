package directory

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/task"
	"javboss/internal/models"
)

func waitForDirectoryProcessing(t *testing.T, manager *Manager, id int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for manager.DirectoryWorkStatus(id) != DirectoryWorkIdle {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for directory processing")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func createProcessingVideo(t *testing.T, deps *testDependencies, linked bool) (models.Directory, models.Jav, models.VideoLocation) {
	t.Helper()
	dir := models.Directory{Path: t.TempDir()}
	movie := models.Jav{Code: "ABC-123"}
	const relativePath = "incoming/ABC-123.mp4"
	path := filepath.Join(dir.Path, relativePath)
	// 占位文件不能被 ffprobe 解析。移动后再次探测会导致原位置记录丢失。
	writeTestFile(t, path, []byte("video"))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	video := models.Video{Fingerprint: "organized", Size: info.Size(), DurationSec: 1800}
	for _, row := range []any{&dir, &movie, &video} {
		if err := deps.database.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	location := models.VideoLocation{
		DirectoryID: dir.ID, VideoID: video.ID,
		RelativePath: relativePath, Filename: info.Name(), ModifiedAt: info.ModTime().UTC(),
	}
	if linked {
		location.JavID = &movie.ID
	}
	if err := deps.database.Create(&location).Error; err != nil {
		t.Fatal(err)
	}
	return dir, movie, location
}

func TestDirectoryProcessingScansOnlyBeforeOrganizing(t *testing.T) {
	for _, mode := range []string{DirectoryProcessOrganize, DirectoryProcessOrganizeWithSidecar, DirectoryProcessSidecar} {
		t.Run(mode, func(t *testing.T) {
			deps := newCleanupTestDependencies(t)
			// 整理模式必须先扫描并建立关联，单独生成 NFO 只使用已有数据。
			dir, movie, location := createProcessingVideo(t, deps, mode == DirectoryProcessSidecar)
			previous := models.JavScrapeMovieTask{
				JavID: movie.ID, Status: "partial", Finished: 20,
				Steps: []models.JavScrapeStep{{Name: "series", Status: "failed"}},
			}
			if err := db.Default().SaveMovieTask(&previous); err != nil {
				t.Fatal(err)
			}
			options := ProcessOptions{Mode: mode, Layout: DirectoryProcessLayoutCode, MoveAttachments: true}
			if err := deps.StartDirectoryProcessing(t.Context(), dir, options); err != nil {
				t.Fatal(err)
			}
			waitForDirectoryProcessing(t, deps.Manager, dir.ID)
			task, err := db.Default().MovieTask(t.Context(), movie.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := deps.database.First(&dir, dir.ID).Error; err != nil {
				t.Fatal(err)
			}
			if mode == DirectoryProcessSidecar {
				if task.Finished != previous.Finished || dir.LastScanID != 0 {
					t.Fatal("sidecar generation ran a scan")
				}
				if _, err := os.Stat(filepath.Join(dir.Path, "incoming/ABC-123.nfo")); err != nil {
					t.Fatal(err)
				}
				return
			}
			const target = "JAV/ABC-123/ABC-123.mp4"
			if _, err := os.Stat(filepath.Join(dir.Path, target)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir.Path, location.RelativePath)); !os.IsNotExist(err) {
				t.Fatalf("original video still present: %v", err)
			}
			if dir.LastScanID == 0 || dir.LastScanSummary.FilesSeen != 1 || dir.LastScanSummary.Removed != 0 {
				t.Fatalf("unexpected scan: %+v", dir.LastScanSummary)
			}
			var saved models.VideoLocation
			if err := deps.database.First(&saved, location.ID).Error; err != nil || saved.RelativePath != target ||
				saved.VideoID != location.VideoID || saved.JavID == nil || *saved.JavID != movie.ID || !saved.ModifiedAt.Equal(location.ModifiedAt) {
				t.Fatalf("location changed: %+v, err=%v", saved, err)
			}
			for _, step := range task.Steps {
				if step.Name == "series" && step.Reused && step.Status == "failed" {
					return
				}
			}
			t.Fatalf("expected reuse of previous failure, got %+v", task.Steps)
		})
	}
}

func TestOrganizeSkipsLocationsMissingFromPreparationScan(t *testing.T) {
	for _, test := range []struct {
		name     string
		readable bool
	}{
		{name: "no verified locations"},
		{name: "partially readable library", readable: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			deps := newCleanupTestDependencies(t)
			dir, movie, location := createProcessingVideo(t, deps, true)
			// 允许按已知路径移动文件，但扫描无法列出该目录。
			source := filepath.Join(dir.Path, "incoming")
			if err := os.Chmod(source, 0300); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(source, 0700) })
			if _, err := os.ReadDir(source); err == nil {
				t.Skip("environment permits reading directories without permission")
			}
			if test.readable {
				addProcessingLocation(t, deps, dir, location, "ABC-123-CD2.mp4")
				if err := db.Default().SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "success", Finished: 20}); err != nil {
					t.Fatal(err)
				}
			}
			options := ProcessOptions{Mode: DirectoryProcessOrganizeWithSidecar, Layout: DirectoryProcessLayoutCode}
			if err := deps.StartDirectoryProcessing(t.Context(), dir, options); err != nil {
				t.Fatal(err)
			}
			waitForDirectoryProcessing(t, deps.Manager, dir.ID)
			if _, err := os.Stat(filepath.Join(dir.Path, location.RelativePath)); err != nil {
				t.Fatalf("unverified video was moved: %v", err)
			}
			if test.readable {
				if _, err := os.Stat(filepath.Join(dir.Path, "JAV/ABC-123/ABC-123-CD2.mp4")); err != nil {
					t.Fatalf("verified video was not organized: %v", err)
				}
			}
			report, err := os.ReadFile(filepath.Join(dir.Path, directoryProcessReportName))
			if err != nil || !strings.Contains(string(report), location.RelativePath) || !strings.Contains(string(report), "本次扫描未能确认") {
				t.Fatalf("missing skipped location in report: %s, %v", report, err)
			}
		})
	}
}

func addProcessingLocation(t *testing.T, deps *testDependencies, dir models.Directory, location models.VideoLocation, name string) {
	t.Helper()
	path := filepath.Join(dir.Path, name)
	writeTestFile(t, path, []byte("video"))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	location.ID = 0
	location.RelativePath = name
	location.Filename = info.Name()
	location.ModifiedAt = info.ModTime().UTC()
	if err := deps.database.Create(&location).Error; err != nil {
		t.Fatal(err)
	}
}

func TestOrganizeNotifiesScrapeTasksOnceAfterMoves(t *testing.T) {
	deps := newCleanupTestDependencies(t)
	dir, _, location := createProcessingVideo(t, deps, true)
	addProcessingLocation(t, deps, dir, location, "ABC-123-CD2.mp4")
	addProcessingLocation(t, deps, dir, location, "ABC-123-CD3.mp4")
	// 第三个文件目标冲突，前两个文件的移动仍需通知任务列表。
	writeTestFile(t, filepath.Join(dir.Path, "JAV/ABC-123/ABC-123-CD3.mp4"), []byte("existing"))
	options := ProcessOptions{Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutCode}
	before := task.Revision()
	summary, err := ProcessDirectory(t.Context(), "", dir, options)
	if err != nil || summary.Moved != 2 || summary.Failed != 1 || task.Revision() != before+1 {
		t.Fatalf("expected one notification after partial success: %+v err=%v revision change=%d", summary, err, task.Revision()-before)
	}
	page, err := db.Default().ScrapePage(t.Context(), dir.ID, "", "JAV/", 0)
	if err != nil || page.Total != 2 {
		t.Fatalf("unexpected task results after moves: %+v, %v", page, err)
	}
	summary, err = ProcessDirectory(t.Context(), "", dir, options)
	if err != nil || summary.Moved != 0 || task.Revision() != before+1 {
		t.Fatalf("unexpected notification without moves: %+v err=%v revision change=%d", summary, err, task.Revision()-before)
	}
}

func TestCanceledPreparationRetainsStoppingProgressUntilRelease(t *testing.T) {
	deps := newCleanupTestDependencies(t)
	dir, _, _ := createProcessingVideo(t, deps, true)
	release, err := deps.CancelAndReserveDirectoryScan(t.Context(), dir.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	session := deps.dirScanActive[dir.ID]
	ctx := session.start(t.Context())
	deps.setDirectoryProcessingStatus(dir.ID, DirectoryWorkScanning)
	session.progress.recordFile()
	if !deps.StopDirectoryScan(dir) {
		t.Fatal("could not stop preparation scan")
	}
	if _, err := deps.scanBeforeOrganizing(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled preparation: %v", err)
	}
	// 此时扫描已退出，整理报告尚未写完。
	status, progress := deps.DirectoryWorkSnapshot(dir.ID)
	if status != DirectoryWorkStopping || progress == nil || progress.ScannedFileCount != 1 {
		t.Fatalf("lost stopping progress: %s %+v", status, progress)
	}
}

func TestStopScanCancelsOrganizing(t *testing.T) {
	deps := newCleanupTestDependencies(t)
	dir, _, location := createProcessingVideo(t, deps, true)
	path := filepath.Join(dir.Path, location.RelativePath)
	// 占用唯一连接，确保停止请求发生在扫描完成之前。
	pool, err := deps.database.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	conn, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := deps.StartDirectoryProcessing(t.Context(), dir, ProcessOptions{Mode: DirectoryProcessOrganize}); err != nil {
		t.Fatal(err)
	}
	if deps.DirectoryWorkStatus(dir.ID) != DirectoryWorkScanning || !deps.StopDirectoryScan(dir) {
		t.Error("preparation scan should be visible and stoppable")
	}
	conn.Close()
	waitForDirectoryProcessing(t, deps.Manager, dir.ID)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	report, err := os.ReadFile(filepath.Join(dir.Path, directoryProcessReportName))
	if err != nil || !strings.Contains(string(report), "任务已取消") {
		t.Fatalf("missing cancellation report: %s, %v", report, err)
	}
}

func TestFailedScanSkipsOrganizing(t *testing.T) {
	deps := newCleanupTestDependencies(t)
	dir, _, location := createProcessingVideo(t, deps, true)
	if err := deps.database.Exec("CREATE TRIGGER reject_scan BEFORE UPDATE OF last_scan_summary ON directory BEGIN SELECT RAISE(ABORT, 'reject scan'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := deps.StartDirectoryProcessing(t.Context(), dir, ProcessOptions{Mode: DirectoryProcessOrganize}); err != nil {
		t.Fatal(err)
	}
	waitForDirectoryProcessing(t, deps.Manager, dir.ID)
	if _, err := os.Stat(filepath.Join(dir.Path, location.RelativePath)); err != nil {
		t.Fatal(err)
	}
	report, err := os.ReadFile(filepath.Join(dir.Path, directoryProcessReportName))
	if err != nil || !strings.Contains(string(report), "reject scan") {
		t.Fatalf("missing scan error: %s, %v", report, err)
	}
}

func TestOrganizeRollsBackMediaGroupOnLocationUpdateFailure(t *testing.T) {
	deps := newCleanupTestDependencies(t)
	dir, _, location := createProcessingVideo(t, deps, true)
	source := filepath.Join(dir.Path, "incoming")
	target := filepath.Join(dir.Path, "JAV/ABC-123")
	files := []string{location.Filename, "ABC-123.zh.srt", "ABC-123.nfo"}
	for _, name := range files[1:] {
		writeTestFile(t, filepath.Join(source, name), []byte("video"))
	}
	writeTestFile(t, filepath.Join(target, "ABC-123-poster.jpg"), []byte("existing"))
	if err := deps.database.Exec("CREATE TRIGGER reject_move BEFORE UPDATE OF relative_path ON video_location BEGIN SELECT RAISE(ABORT, 'reject move'); END").Error; err != nil {
		t.Fatal(err)
	}
	options := ProcessOptions{Mode: DirectoryProcessOrganizeWithSidecar, Layout: DirectoryProcessLayoutCode, MoveAttachments: true}
	summary, err := ProcessDirectory(t.Context(), "", dir, options)
	if err != nil || summary.Moved != 0 || summary.Failed != 1 || len(summary.MoveFailures) != 1 || !strings.Contains(summary.MoveFailures[0].Reason, "reject move") {
		t.Fatalf("unexpected result: %+v, %v", summary, err)
	}
	for _, name := range files {
		if data, err := os.ReadFile(filepath.Join(source, name)); err != nil || string(data) != "video" {
			t.Fatalf("original %s not restored: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(target, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected target %s: %v", name, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(target, "ABC-123-poster.jpg")); err != nil || string(data) != "existing" {
		t.Fatalf("unrelated poster changed: %v", err)
	}
}

func TestOrganizeCodePartsUsesUppercaseDirectories(t *testing.T) {
	code, prefix, ok := organizeCodeParts(" ipx-001 ")
	if !ok {
		t.Fatal("expected valid code")
	}
	if code != "IPX-001" || prefix != "IPX" {
		t.Fatalf("code parts = %q/%q, want IPX/IPX-001", prefix, code)
	}
}

func TestDirectoryProcessModeNormalizesWhitespace(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantMode   string
		wantStatus string
		wantOK     bool
	}{
		{
			name:       "sidecar",
			input:      " sidecar ",
			wantMode:   DirectoryProcessSidecar,
			wantStatus: DirectoryWorkGeneratingSidecar,
			wantOK:     true,
		},
		{
			name:       "organize",
			input:      "\torganize\n",
			wantMode:   DirectoryProcessOrganize,
			wantStatus: DirectoryWorkOrganizing,
			wantOK:     true,
		},
		{
			name:       "organize with sidecar",
			input:      " organize_with_sidecar ",
			wantMode:   DirectoryProcessOrganizeWithSidecar,
			wantStatus: DirectoryWorkOrganizingWithSidecar,
			wantOK:     true,
		},
		{
			name:   "invalid",
			input:  "unknown",
			wantOK: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mode, status, ok := directoryProcessMode(test.input)
			if mode != test.wantMode || status != test.wantStatus || ok != test.wantOK {
				t.Fatalf(
					"directoryProcessMode(%q) = %q, %q, %t; want %q, %q, %t",
					test.input,
					mode,
					status,
					ok,
					test.wantMode,
					test.wantStatus,
					test.wantOK,
				)
			}
		})
	}
}

func TestProcessJavItemOrganizesMediaWithoutRenaming(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "incoming")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatalf("create source directory: %v", err)
	}
	videoName := "ipx001_ch.mp4"
	subtitleName := "ipx001_ch.zh.ass"
	writeTestFile(t, filepath.Join(sourceDir, videoName), []byte("video"))
	writeTestFile(t, filepath.Join(sourceDir, subtitleName), []byte("subtitle"))

	item := models.Jav{
		Code: "ipx-001",
		Videos: []models.Video{{
			Path: filepath.ToSlash(filepath.Join("incoming", videoName)),
		}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutPrefix,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, "", summary)

	targetDir := filepath.Join(root, "JAV", "IPX", "IPX-001")
	if _, err := os.Stat(filepath.Join(targetDir, videoName)); err != nil {
		t.Fatalf("organized video missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, subtitleName)); err != nil {
		t.Fatalf("organized subtitle missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sourceDir, videoName)); !os.IsNotExist(err) {
		t.Fatalf("source video still exists or stat failed unexpectedly: %v", err)
	}
	if summary.Moved != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v, want one move and no failures", summary)
	}
}

func TestProcessJavItemOrganizesByCompleteCode(t *testing.T) {
	root := t.TempDir()
	videoName := "original-name.mp4"
	writeTestFile(t, filepath.Join(root, videoName), []byte("video"))

	item := models.Jav{
		Code:   "ipx-001",
		Videos: []models.Video{{Path: videoName}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutCode,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, "", summary)

	target := filepath.Join(root, "JAV", "IPX-001", videoName)
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("complete-code organized video missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "JAV", "IPX")); !os.IsNotExist(err) {
		t.Fatalf("prefix directory unexpectedly exists: %v", err)
	}
	if summary.Moved != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v, want one move and no failures", summary)
	}
}

func TestProcessJavItemOrganizesAndWritesJellyfinSidecars(t *testing.T) {
	root := t.TempDir()
	coverDir := t.TempDir()
	videoName := "original-name.mkv"
	writeTestFile(t, filepath.Join(root, videoName), []byte("video"))
	writePortraitTestCover(t, coverDir, ".jpg")

	uncensored := true
	item := models.Jav{
		Code:         "IPX-001",
		Title:        "测试标题",
		ReleaseUnix:  time.Date(2025, time.January, 2, 0, 0, 0, 0, time.UTC).Unix(),
		DurationMin:  123,
		IsUncensored: &uncensored,
		Studio:       &models.JavStudio{Name: "测试厂商"},
		Series:       &models.JavSeries{Name: "测试系列"},
		Tags:         []models.JavTag{{Name: "剧情"}},
		Idols:        []models.JavIdol{{Name: "Japanese Name", ChineseName: "中文女优"}},
		Videos:       []models.Video{{Path: videoName}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganizeWithSidecar, Layout: DirectoryProcessLayoutPrefix,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, coverDir, summary)

	targetDir := filepath.Join(root, "JAV", "IPX", "IPX-001")
	targetVideo := filepath.Join(targetDir, videoName)
	nfoData, err := os.ReadFile(strings.TrimSuffix(targetVideo, ".mkv") + ".nfo")
	if err != nil {
		t.Fatalf("read generated NFO: %v", err)
	}
	nfo := string(nfoData)
	for _, expected := range []string{
		"<generator>JavBoss</generator>",
		"<title>IPX-001 测试标题</title>",
		"<premiered>2025-01-02</premiered>",
		"<runtime>123</runtime>",
		"<studio>测试厂商</studio>",
		"<name>测试系列</name>",
		"<genre>剧情</genre>",
		"<tag>无码</tag>",
		"<name>中文女优</name>",
	} {
		if !strings.Contains(nfo, expected) {
			t.Fatalf("generated NFO missing %q:\n%s", expected, nfo)
		}
	}
	if _, err := os.Stat(strings.TrimSuffix(targetVideo, ".mkv") + "-poster.jpg"); err != nil {
		t.Fatalf("generated poster missing: %v", err)
	}
	if summary.Moved != 1 || summary.Sidecars != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v, want one move, one Sidecar, and no failures", summary)
	}
}

func TestProcessJavItemOrganizesBySortedIdols(t *testing.T) {
	root := t.TempDir()
	videoName := "original-name.mp4"
	writeTestFile(t, filepath.Join(root, videoName), []byte("video"))

	item := models.Jav{
		Code: "ipx-001",
		Idols: []models.JavIdol{
			{Name: "Third Idol", ChineseName: "女优3"},
			{Name: "First Idol", ChineseName: "女优1"},
			{Name: "Second Idol", ChineseName: "女优2"},
		},
		Videos: []models.Video{{Path: videoName}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutIdol,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, "", summary)

	target := filepath.Join(root, "JAV", "女优1，女优2，女优3", "IPX-001", videoName)
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("idol-organized video missing: %v", err)
	}
	if summary.Moved != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v, want one move and no failures", summary)
	}
}

func TestCleanupEmptySourceDirectoriesOnlyRemovesMovedSourceAncestors(t *testing.T) {
	root := t.TempDir()
	removeSource := filepath.Join(root, "remove", "leaf", "first.mp4")
	keepSource := filepath.Join(root, "keep", "leaf", "second.mp4")
	unrelatedEmpty := filepath.Join(root, "unrelated-empty")
	writeTestFile(t, removeSource, []byte("first"))
	writeTestFile(t, keepSource, []byte("second"))
	writeTestFile(t, filepath.Join(root, "keep", "leaf", ".DS_Store"), []byte("keep"))
	if err := os.MkdirAll(unrelatedEmpty, 0o755); err != nil {
		t.Fatalf("create unrelated empty directory: %v", err)
	}

	summary := &DirectoryProcessSummary{}
	for _, item := range []models.Jav{
		{Code: "IPX-001", Videos: []models.Video{{Path: "remove/leaf/first.mp4"}}},
		{Code: "IPX-002", Videos: []models.Video{{Path: "keep/leaf/second.mp4"}}},
	} {
		processJavItem(t.Context(), root, &item, ProcessOptions{
			Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutPrefix,
			TargetFolder: directoryOrganizeParent, MoveAttachments: true,
		}, "", summary)
	}
	cleanupEmptySourceDirectories(root, summary)

	if summary.EmptyDirectoriesRemoved != 2 || len(summary.DirectoryCleanupFailures) != 0 {
		t.Fatalf("cleanup summary = %+v, want two removed directories and no failures", summary)
	}
	if _, err := os.Stat(filepath.Join(root, "remove")); !os.IsNotExist(err) {
		t.Fatalf("empty moved-source ancestors should be removed: %v", err)
	}
	for _, path := range []string{
		root,
		filepath.Join(root, "keep", "leaf"),
		unrelatedEmpty,
	} {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			t.Fatalf("directory should remain %s: info=%v err=%v", path, info, err)
		}
	}
}

func TestCleanupEmptySourceDirectoriesDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	externalRoot := t.TempDir()
	externalLeaf := filepath.Join(externalRoot, "leaf")
	if err := os.MkdirAll(externalLeaf, 0o755); err != nil {
		t.Fatalf("create external directory: %v", err)
	}
	link := filepath.Join(root, "linked")
	if err := os.Symlink(externalRoot, link); err != nil {
		t.Skipf("create directory symlink: %v", err)
	}

	summary := &DirectoryProcessSummary{
		emptyDirectoryCandidates: []string{filepath.Join(link, "leaf")},
	}
	cleanupEmptySourceDirectories(root, summary)

	if summary.EmptyDirectoriesRemoved != 0 || len(summary.DirectoryCleanupFailures) == 0 {
		t.Fatalf("cleanup summary = %+v, want a recorded symlink safety skip", summary)
	}
	if info, err := os.Stat(externalLeaf); err != nil || !info.IsDir() {
		t.Fatalf("external directory should remain: info=%v err=%v", info, err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("source symlink should remain: info=%v err=%v", info, err)
	}
}

func TestOrganizeIdolComponentFallsBackToUnknownIdol(t *testing.T) {
	if got := organizeIdolComponent(nil); got != directoryUnknownIdol {
		t.Fatalf("organizeIdolComponent(nil) = %q, want %q", got, directoryUnknownIdol)
	}
	if got := organizeIdolComponent([]models.JavIdol{{Name: " ../ "}}); got != directoryUnknownIdol {
		t.Fatalf("unsafe idol component = %q, want %q", got, directoryUnknownIdol)
	}
}

func TestOrganizeIdolComponentDeduplicatesNames(t *testing.T) {
	idols := []models.JavIdol{
		{Name: "Idol B"},
		{Name: "idol b"},
		{Name: "Idol A"},
	}
	if got := organizeIdolComponent(idols); got != "Idol_A，Idol_B" {
		t.Fatalf("organizeIdolComponent() = %q, want %q", got, "Idol_A，Idol_B")
	}
}

func TestOrganizeIdolComponentGroupsMoreThanThreeIdols(t *testing.T) {
	tests := []struct {
		name  string
		idols []models.JavIdol
		want  string
	}{
		{
			name: "three names remain joined",
			idols: []models.JavIdol{
				{Name: "Idol C"},
				{Name: "Idol A"},
				{Name: "Idol B"},
			},
			want: "Idol_A，Idol_B，Idol_C",
		},
		{
			name: "four names use shared folder",
			idols: []models.JavIdol{
				{Name: "Idol D"},
				{Name: "Idol B"},
				{Name: "Idol A"},
				{Name: "Idol C"},
			},
			want: directoryMultipleIdols,
		},
		{
			name: "duplicate names do not exceed limit",
			idols: []models.JavIdol{
				{Name: "Idol C"},
				{Name: "Idol B"},
				{Name: "Idol A"},
				{Name: "idol a"},
			},
			want: "Idol_A，Idol_B，Idol_C",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := organizeIdolComponent(test.idols); got != test.want {
				t.Fatalf("organizeIdolComponent() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestWriteJavSidecarsDoesNotOverwriteUserNFO(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "movie.mp4")
	nfoPath := filepath.Join(root, "movie.nfo")
	writeTestFile(t, videoPath, []byte("video"))
	const original = "<movie><title>User metadata</title></movie>"
	writeTestFile(t, nfoPath, []byte(original))

	err := writeJavSidecars(videoPath, &models.Jav{Code: "IPX-001"}, "", false, false)
	if err == nil {
		t.Fatal("expected existing user NFO conflict")
	}
	data, readErr := os.ReadFile(nfoPath)
	if readErr != nil {
		t.Fatalf("read user NFO: %v", readErr)
	}
	if string(data) != original {
		t.Fatalf("user NFO was modified: %s", data)
	}
}

func TestDirectoryProcessTargetFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "existing"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "file"), []byte("keep"))
	for _, tc := range []struct {
		input string
		want  string
		valid bool
	}{
		{"", "JAV", true}, {"  ", "JAV", true}, {"JAV", "JAV", true},
		{"..archive", "..archive", true},
		{" 媒体库 ", "媒体库", true}, {"My Videos", "My Videos", true}, {"existing", "existing", true},
		{".", "", false}, {"..", "", false}, {"../outside", "", false}, {`..\outside`, "", false},
		{"/outside", "", false}, {`C:\Videos`, "", false}, {"a/b", "", false}, {"a\nb", "", false},
		{"a?b", "", false}, {"trailing.", "", false}, {"CON", "", false}, {"nul.txt", "", false},
		{"file", "", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, valid := directoryProcessTargetFolder(root, tc.input)
			if got != tc.want || valid != tc.valid {
				t.Fatalf("got %q, %v; want %q, %v", got, valid, tc.want, tc.valid)
			}
		})
	}
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink(t.TempDir(), filepath.Join(root, "linked")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if _, valid := directoryProcessTargetFolder(root, "linked"); valid {
			t.Fatal("symbolic link must not be used as the target folder")
		}
	})
}

func TestProcessJavItemUsesTargetFolder(t *testing.T) {
	for _, mode := range []string{DirectoryProcessOrganize, DirectoryProcessOrganizeWithSidecar} {
		for _, layout := range []string{DirectoryProcessLayoutPrefix, DirectoryProcessLayoutCode, DirectoryProcessLayoutIdol} {
			t.Run(mode+"/"+layout, func(t *testing.T) {
				root, coverDir := t.TempDir(), t.TempDir()
				writeTestFile(t, filepath.Join(root, "incoming", "video.mp4"), []byte("video"))
				writeTestFile(t, filepath.Join(root, "incoming", "video.zh.srt"), []byte("subtitle"))
				writeTestFile(t, filepath.Join(root, "incoming", "other.txt"), []byte("keep"))
				writePortraitTestCover(t, coverDir, ".jpg")
				item := models.Jav{Code: "IPX-001", Videos: []models.Video{{Path: "incoming/video.mp4"}}}
				summary := &DirectoryProcessSummary{}
				processJavItem(t.Context(), root, &item, ProcessOptions{
					Mode: mode, Layout: layout, TargetFolder: "媒体库", MoveAttachments: true,
				}, coverDir, summary)
				group := "IPX"
				if layout == DirectoryProcessLayoutCode {
					group = ""
				} else if layout == DirectoryProcessLayoutIdol {
					group = directoryUnknownIdol
				}
				target := filepath.Join(root, "媒体库", group, "IPX-001")
				for name, want := range map[string]string{"video.mp4": "video", "video.zh.srt": "subtitle"} {
					data, err := os.ReadFile(filepath.Join(target, name))
					if err != nil || string(data) != want {
						t.Fatalf("moved %s: %q, %v", name, data, err)
					}
				}
				if summary.Moved != 1 || summary.Failed != 0 {
					t.Fatalf("unexpected summary: %+v", summary)
				}
				if _, err := os.Stat(filepath.Join(root, "JAV")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("default target unexpectedly exists: %v", err)
				}
				if _, err := os.Stat(filepath.Join(root, "incoming", "video.mp4")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("source was not moved: %v", err)
				}
				if _, err := os.Stat(filepath.Join(root, "incoming", "other.txt")); err != nil {
					t.Fatal(err)
				}
				if mode == DirectoryProcessOrganizeWithSidecar && summary.Sidecars != 1 {
					t.Fatal("NFO and cover were not generated at the target")
				}
				if err := writeDirectoryProcessReport(root, mode, layout, summary, nil, time.Now(), time.Now(), "媒体库"); err != nil {
					t.Fatal(err)
				}
				report, err := os.ReadFile(filepath.Join(root, directoryProcessReportName))
				if err != nil || !strings.Contains(string(report), "（媒体库/") || strings.Contains(string(report), "（JAV/") {
					t.Fatalf("report uses wrong target: %s, %v", report, err)
				}
			})
		}
	}
}

func TestProcessJavItemNFOOverwriteChoice(t *testing.T) {
	for _, mode := range []string{DirectoryProcessSidecar, DirectoryProcessOrganize, DirectoryProcessOrganizeWithSidecar} {
		for _, overwrite := range []bool{false, true} {
			name := mode + "/preserve"
			if overwrite {
				name = mode + "/overwrite"
			}
			t.Run(name, func(t *testing.T) {
				root, coverDir := t.TempDir(), t.TempDir()
				const original = "<movie><title>User metadata</title></movie>"
				writeTestFile(t, filepath.Join(root, "video.mp4"), []byte("video"))
				writeTestFile(t, filepath.Join(root, "video.nfo"), []byte(original))
				writeTestFile(t, filepath.Join(root, "movie.nfo"), []byte("other NFO"))
				writeTestFile(t, filepath.Join(root, "video-fanart.jpg"), []byte("existing fanart"))
				writePortraitTestCover(t, coverDir, ".jpg")
				item := models.Jav{Code: "IPX-001", Title: "Updated title", Videos: []models.Video{{Path: "video.mp4"}}}
				summary := &DirectoryProcessSummary{}
				processJavItem(t.Context(), root, &item, ProcessOptions{
					Mode: mode, Layout: DirectoryProcessLayoutCode, TargetFolder: directoryOrganizeParent, MoveAttachments: true, OverwriteNFO: overwrite,
				}, coverDir, summary)
				targetDir := root
				if mode != DirectoryProcessSidecar {
					targetDir = filepath.Join(root, "JAV", "IPX-001")
				}
				data, err := os.ReadFile(filepath.Join(targetDir, "video.nfo"))
				if err != nil {
					t.Fatal(err)
				}
				if mode == DirectoryProcessOrganize || !overwrite {
					if string(data) != original {
						t.Fatalf("NFO should be preserved: %s", data)
					}
				} else if !strings.Contains(string(data), "<generator>JavBoss</generator>") || !strings.Contains(string(data), "Updated title") || summary.Sidecars != 1 || summary.Failed != 0 {
					t.Fatalf("NFO not replaced: %s summary=%+v", data, summary)
				}
				poster, err := os.ReadFile(filepath.Join(targetDir, "video-fanart.jpg"))
				if err != nil || string(poster) != "existing fanart" {
					t.Fatalf("unmanaged fanart changed: %s %v", poster, err)
				}
				other, err := os.ReadFile(filepath.Join(root, "movie.nfo"))
				if err != nil || string(other) != "other NFO" {
					t.Fatalf("other NFO changed: %s %v", other, err)
				}
			})
		}
	}
}

func TestWriteJavSidecarsUpdatesManagedNFOWithoutOptIn(t *testing.T) {
	root, coverDir := t.TempDir(), t.TempDir()
	video := filepath.Join(root, "video.mp4")
	writeTestFile(t, video, []byte("video"))
	writeTestFile(t, filepath.Join(root, "video.nfo"), []byte("<movie><generator>JavBoss</generator><title>Old</title></movie>"))
	writePortraitTestCover(t, coverDir, ".jpg")
	if err := writeJavSidecars(video, &models.Jav{Code: "IPX-001", Title: "New title"}, coverDir, false, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "video.nfo"))
	if err != nil || !strings.Contains(string(data), "New title") {
		t.Fatalf("managed NFO not updated: %s %v", data, err)
	}
}

func TestOrganizeWithoutMovingAttachments(t *testing.T) {
	coverDir := t.TempDir()
	writePortraitTestCover(t, coverDir, ".jpg")
	for _, mode := range []string{DirectoryProcessOrganize, DirectoryProcessOrganizeWithSidecar} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "incoming")
			target := filepath.Join(root, "JAV", "IPX-001")
			writeTestFile(t, filepath.Join(source, "video.mp4"), []byte("video"))
			attachments := []string{"video.zh.srt", "video-poster.jpg", "video.nfo", "video.mka"}
			for _, name := range attachments {
				writeTestFile(t, filepath.Join(source, name), []byte("original"))
			}
			// An unrelated subtitle at the destination must not block the video move.
			writeTestFile(t, filepath.Join(target, "video.zh.srt"), []byte("existing"))
			item := models.Jav{Code: "IPX-001", Videos: []models.Video{{Path: "incoming/video.mp4"}}}
			summary := &DirectoryProcessSummary{}
			processJavItem(t.Context(), root, &item, ProcessOptions{
				Mode: mode, Layout: DirectoryProcessLayoutCode,
				TargetFolder: directoryOrganizeParent, MoveAttachments: false,
			}, coverDir, summary)
			cleanupEmptySourceDirectories(root, summary)
			if summary.Moved != 1 || summary.Failed != 0 {
				t.Fatalf("unexpected result: %+v", summary)
			}
			for _, name := range attachments {
				if data, err := os.ReadFile(filepath.Join(source, name)); err != nil || string(data) != "original" {
					t.Fatalf("source %s changed: %q, %v", name, data, err)
				}
			}
			for name, want := range map[string]string{"video.mp4": "video", "video.zh.srt": "existing"} {
				if data, err := os.ReadFile(filepath.Join(target, name)); err != nil || string(data) != want {
					t.Fatalf("target %s = %q, %v", name, data, err)
				}
			}
			for _, name := range []string{"video.mka", "video.nfo", "video-poster.jpg"} {
				data, err := os.ReadFile(filepath.Join(target, name))
				if mode == DirectoryProcessOrganizeWithSidecar && name != "video.mka" {
					if err != nil || len(data) == 0 || string(data) == "original" {
						t.Fatalf("expected a new %s: %v", name, err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("unexpected attachment %s: %v", name, err)
				}
			}
		})
	}
}

func TestMoveMediaGroupSelectsAttachmentsByNameAndExtension(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "movie.mp4")
	target := filepath.Join(root, "organized", "movie.mp4")
	writeTestFile(t, source, []byte("video"))
	// Even video-like contents in an attachment do not require content inspection.
	attachment := []byte("RIFF0000AVI LIST")
	writeTestFile(t, filepath.Join(root, "movie-poster.jpg"), attachment)
	for _, name := range []string{"movie-extra.mkv", "movie.txt", "other.jpg"} {
		writeTestFile(t, filepath.Join(root, name), []byte("keep"))
	}
	if moved, err := moveMediaGroup(t.Context(), root, &models.Video{}, source, target, true); err != nil || !moved {
		t.Fatalf("move media group = %t, %v", moved, err)
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(target), "movie-poster.jpg"))
	if err != nil || string(data) != string(attachment) {
		t.Fatalf("moved attachment = %q, %v", data, err)
	}
	for _, name := range []string{"movie-extra.mkv", "movie.txt", "other.jpg"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("unrelated file %q was moved: %v", name, err)
		}
	}
}

func TestMoveMediaGroupSkipsExistingTargetWithoutChangingSource(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "incoming", "same.mp4")
	target := filepath.Join(root, "JAV", "IPX", "IPX-001", "same.mp4")
	writeTestFile(t, source, []byte("source"))
	writeTestFile(t, target, []byte("target"))

	moved, err := moveMediaGroup(t.Context(), root, &models.Video{}, source, target, true)
	if err == nil {
		t.Fatal("expected target conflict")
	}
	if moved {
		t.Fatal("conflicting source should not move")
	}
	sourceData, readErr := os.ReadFile(source)
	if readErr != nil || string(sourceData) != "source" {
		t.Fatalf("source changed after conflict: data=%q err=%v", sourceData, readErr)
	}
	targetData, readErr := os.ReadFile(target)
	if readErr != nil || string(targetData) != "target" {
		t.Fatalf("target changed after conflict: data=%q err=%v", targetData, readErr)
	}
}

func TestProcessJavItemRecordsMoveFailureThatRemainsAtSource(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "incoming", "same.mp4")
	target := filepath.Join(root, "JAV", "IPX", "IPX-001", "same.mp4")
	writeTestFile(t, source, []byte("source"))
	writeTestFile(t, target, []byte("target"))

	item := models.Jav{
		Code:   "IPX-001",
		Videos: []models.Video{{Path: "incoming/same.mp4"}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganize, Layout: DirectoryProcessLayoutPrefix,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, "", summary)

	if summary.Failed != 1 || len(summary.MoveFailures) != 1 || len(summary.SidecarFailures) != 0 {
		t.Fatalf("summary = %+v, want one move failure only", summary)
	}
	failure := summary.MoveFailures[0]
	if failure.Code != "IPX-001" || failure.SourcePath != "incoming/same.mp4" ||
		failure.TargetPath != "JAV/IPX/IPX-001/same.mp4" ||
		failure.Reason != "目标位置已存在同名文件" {
		t.Fatalf("move failure = %+v", failure)
	}
	if data, err := os.ReadFile(source); err != nil || string(data) != "source" {
		t.Fatalf("failed source should remain unchanged: data=%q err=%v", data, err)
	}
}

func TestProcessJavItemSeparatesSidecarFailureFromMoveFailure(t *testing.T) {
	root := t.TempDir()
	videoName := "movie.mp4"
	writeTestFile(t, filepath.Join(root, "incoming", videoName), []byte("video"))
	writeTestFile(
		t,
		filepath.Join(root, "incoming", "movie.nfo"),
		[]byte("<movie><title>User metadata</title></movie>"),
	)

	item := models.Jav{
		Code:   "IPX-001",
		Videos: []models.Video{{Path: filepath.ToSlash(filepath.Join("incoming", videoName))}},
	}
	summary := &DirectoryProcessSummary{}
	processJavItem(t.Context(), root, &item, ProcessOptions{
		Mode: DirectoryProcessOrganizeWithSidecar, Layout: DirectoryProcessLayoutPrefix,
		TargetFolder: directoryOrganizeParent, MoveAttachments: true,
	}, "", summary)

	if summary.Moved != 1 || summary.Failed != 1 || len(summary.MoveFailures) != 0 ||
		len(summary.SidecarFailures) != 1 {
		t.Fatalf("summary = %+v, want a successful move and one Sidecar failure", summary)
	}
	failure := summary.SidecarFailures[0]
	if failure.SourcePath != "JAV/IPX/IPX-001/movie.mp4" ||
		failure.Reason != "已有非 JavBoss 管理的 NFO，未覆盖该文件" {
		t.Fatalf("Sidecar failure = %+v", failure)
	}
	if _, err := os.Stat(filepath.Join(root, "JAV", "IPX", "IPX-001", videoName)); err != nil {
		t.Fatalf("video should have moved before Sidecar failure: %v", err)
	}
}

func TestWriteDirectoryProcessReportOverwritesPreviousReport(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, directoryProcessReportName)
	writeTestFile(t, reportPath, []byte("stale failure"))

	startedAt := time.Date(2026, time.September, 2, 14, 30, 0, 0, time.Local)
	finishedAt := startedAt.Add(18 * time.Second)
	summary := &DirectoryProcessSummary{
		Locations:               5,
		Moved:                   2,
		AlreadyOrganized:        1,
		Sidecars:                1,
		Skipped:                 1,
		Failed:                  2,
		EmptyDirectoriesRemoved: 2,
		MoveFailures: []DirectoryProcessIssue{{
			Code:       "IPX-001",
			SourcePath: "incoming/IPX-001.mp4",
			TargetPath: "JAV/IPX/IPX-001/IPX-001.mp4",
			Reason:     "目标位置已存在同名文件",
		}},
		SkippedItems: []DirectoryProcessIssue{{
			SourcePath: "incoming/unknown.mp4",
			Reason:     "番号为空或无法生成安全的目录名",
		}},
		SidecarFailures: []DirectoryProcessIssue{{
			Code:       "IPX-002",
			SourcePath: "JAV/IPX/IPX-002/IPX-002.mp4",
			Reason:     "已有非 JavBoss 管理的 NFO，未覆盖该文件",
		}},
		DirectoryCleanupFailures: []DirectoryProcessIssue{{
			SourcePath: "incoming/locked",
			Reason:     "没有足够的文件或目录访问权限",
		}},
	}

	if err := writeDirectoryProcessReport(
		root,
		DirectoryProcessOrganizeWithSidecar,
		DirectoryProcessLayoutPrefix,
		summary,
		nil,
		startedAt,
		finishedAt,
		directoryOrganizeParent,
	); err != nil {
		t.Fatalf("write directory processing report: %v", err)
	}

	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read directory processing report: %v", err)
	}
	report := string(data)
	for _, expected := range []string{
		"JavBoss 目录整理报告",
		"开始时间：2026-09-02 14:30:00",
		"完成时间：2026-09-02 14:30:18",
		"处理模式：整理目录并生成 NFO 和封面",
		"整理方式：按番号前缀（JAV/前缀/番号）",
		"参与处理视频：5",
		"成功移动：2",
		"已经位于目标位置：1",
		"未满足整理条件：1",
		"移动失败：1",
		"NFO/封面生成失败：1",
		"已删除空目录：2",
		"空目录清理失败：1",
		"源文件：incoming/IPX-001.mp4",
		"目标文件：JAV/IPX/IPX-001/IPX-001.mp4",
		"源文件：incoming/unknown.mp4",
		"源文件：JAV/IPX/IPX-002/IPX-002.mp4",
		"目录：incoming/locked",
	} {
		if !strings.Contains(report, expected) {
			t.Fatalf("processing report missing %q:\n%s", expected, report)
		}
	}
	if strings.Contains(report, "stale failure") {
		t.Fatalf("previous report content was not replaced:\n%s", report)
	}
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create test parent directory: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write test file %s: %v", path, err)
	}
}
