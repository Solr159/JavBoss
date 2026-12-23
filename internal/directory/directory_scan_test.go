package directory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"javboss/internal/db"
	"javboss/internal/models"

	"gorm.io/gorm"
)

func TestDeleteUnprocessedVideoLocations(t *testing.T) {
	deps := newTestDependencies()
	for _, tc := range []struct {
		name       string
		rootAbsent bool
		wantErr    bool
		wantCount  int64
		readErrors int
		canceled   bool
	}{
		{name: "only processed locations remain", wantCount: 1},
		{name: "no root reprobe after traversal", rootAbsent: true, wantCount: 1},
		{name: "errors in other directories do not block cleanup", readErrors: 1, wantCount: 1},
		{name: "cancellation prevents cleanup", canceled: true, wantErr: true, wantCount: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gdb, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
			if err != nil {
				t.Fatal(err)
			}

			deps.database = gdb
			deps.bindDatabase(t)
			t.Cleanup(func() {

				if sqlDB, err := gdb.DB(); err == nil {
					sqlDB.Close()
				}
			})
			directory := models.Directory{Path: t.TempDir()}
			video := models.Video{Fingerprint: "retained-history", WatchedMS: 4321, PlayCount: 2}
			for _, row := range []any{&directory, &video} {
				if err := gdb.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"missing.mp4", "unprocessed.mp4", "processed.mp4"} {
				loc := models.VideoLocation{VideoID: video.ID, DirectoryID: directory.ID, RelativePath: name}
				if err := gdb.Create(&loc).Error; err != nil {
					t.Fatal(err)
				}
			}
			state, err := loadDirectorySyncState(t.Context(), directory.ID, nil)
			if err != nil {
				t.Fatal(err)
			}
			delete(state.pendingFiles, "processed.mp4")
			if tc.rootAbsent {
				if err := os.Remove(directory.Path); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(filepath.Join(directory.Path, "unprocessed.mp4"), []byte("failed probe"), 0600); err != nil {
				t.Fatal(err)
			}
			summary := &Summary{ReadErrors: tc.readErrors}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			err = state.deleteUnprocessedVideoLocations(ctx, summary)
			if (err != nil) != tc.wantErr {
				t.Fatalf("cleanup error = %v, want error=%t", err, tc.wantErr)
			}
			var count int64
			if err := gdb.Model(&models.VideoLocation{}).Count(&count).Error; err != nil || count != tc.wantCount {
				t.Fatalf("remaining locations = %d, err=%v, want %d", count, err, tc.wantCount)
			}
			if int64(summary.Removed) != 3-tc.wantCount {
				t.Fatalf("removed count = %d", summary.Removed)
			}
			if err := gdb.First(&video, video.ID).Error; err != nil || video.WatchedMS != 4321 || video.PlayCount != 2 {
				t.Fatalf("video history changed: %+v, err=%v", video, err)
			}
			if !tc.canceled {
				var remaining models.VideoLocation
				if err := gdb.First(&remaining).Error; err != nil || remaining.RelativePath != "processed.mp4" {
					t.Fatalf("remaining location = %+v, err=%v", remaining, err)
				}
			}
			if !tc.rootAbsent {
				if _, err := os.Stat(filepath.Join(directory.Path, "unprocessed.mp4")); err != nil {
					t.Fatalf("cleanup must not delete files: %v", err)
				}
			}
		})
	}
}

func TestScanCommitsCleanupBeforeVisitingNextDirectory(t *testing.T) {
	for _, cancelSecond := range []bool{false, true} {
		t.Run(map[bool]string{false: "complete", true: "cancel during second directory"}[cancelSecond], func(t *testing.T) {
			conn, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := conn.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			deps := newTestDependencies()
			deps.database = conn
			deps.bindDatabase(t)
			dir := models.Directory{Path: t.TempDir()}
			video := models.Video{Fingerprint: "moved", WatchedMS: 1234}
			for _, row := range []any{&dir, &video} {
				if err := conn.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"A", "AA", "B"} {
				writeTestFile(t, filepath.Join(dir.Path, name, "cover.jpg"), nil)
			}
			paths := []string{"A/old.mp4", "A/gone/nested/movie.mp4", "AA/old.mp4", "B/old.mp4", "gone/movie.mp4", "root.mp4"}
			for _, name := range paths {
				loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: name}
				if err := conn.Create(&loc).Error; err != nil {
					t.Fatal(err)
				}
			}
			state, err := loadDirectorySyncState(t.Context(), dir.ID, nil)
			if err != nil {
				t.Fatal(err)
			}
			progress := &directoryScanProgress{}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), directoryScanProgressKey{}, progress))
			defer cancel()
			// Each cover marks entry into a sibling. Interrupt the second transaction
			// to verify the first one has committed, including the vanished subtree.
			var filesAtDelete []int64
			err = conn.Callback().Delete().Before("gorm:delete").Register("test:observe_cleanup", func(tx *gorm.DB) {
				filesAtDelete = append(filesAtDelete, progress.ScannedFileCount)
				if cancelSecond && len(filesAtDelete) == 2 {
					cancel()
					tx.AddError(ctx.Err())
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			summary := &Summary{}
			err = walkAndReconcileVideoFiles(ctx, dir, state, summary)
			wantProgress := []int64{1, 2, 3, 3}
			wantRemoved := len(paths)
			if cancelSecond {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("scan error = %v, want cancellation", err)
				}
				wantProgress = []int64{1, 2}
				wantRemoved = 2
			} else if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(filesAtDelete, wantProgress) || summary.Removed != wantRemoved {
				t.Fatalf("cleanup at %v, removed %d, want %v and %d", filesAtDelete, summary.Removed, wantProgress, wantRemoved)
			}
			var remaining []string
			if err := conn.Model(&models.VideoLocation{}).Order("id").Pluck("relative_path", &remaining).Error; err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(remaining, paths[wantRemoved:]) {
				t.Fatalf("remaining paths = %v, want %v", remaining, paths[wantRemoved:])
			}
		})
	}
}

func TestPartialDirectoryListingPreservesUnseenLocations(t *testing.T) {
	for _, tc := range []struct{ name, folder string }{
		{"root", ""},
		{"subdirectory", "nested"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := conn.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			deps := newTestDependencies()
			deps.database = conn
			deps.bindDatabase(t)
			dir := models.Directory{Path: t.TempDir()}
			video := models.Video{Fingerprint: "partial", Size: 1}
			for _, row := range []any{&dir, &video} {
				if err := conn.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			partial := filepath.Join(dir.Path, tc.folder)
			// Only the first two entries are returned. The readable child is empty.
			writeTestFile(t, filepath.Join(partial, "a.mp4"), []byte{1})
			if err := os.Mkdir(filepath.Join(partial, "b"), 0700); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(partial, "c.mp4"), []byte{1})
			writeTestFile(t, filepath.Join(partial, "d", "nested.mp4"), []byte{1})
			info, err := os.Stat(filepath.Join(partial, "a.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, name := range []string{"a.mp4", "b/stale.mp4", "c.mp4", "d/nested.mp4"} {
				loc := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: path.Join(tc.folder, name), ModifiedAt: info.ModTime()}
				if err := conn.Create(&loc).Error; err != nil {
					t.Fatal(err)
				}
				if name != "b/stale.mp4" {
					want = append(want, loc.RelativePath)
				}
				if name == "d/nested.mp4" {
					if err := conn.Model(&models.JavScrapeFileTask{}).Where("location_id=?", loc.ID).Update("status", "success").Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			state, err := loadDirectorySyncState(t.Context(), dir.ID, nil)
			if err != nil {
				t.Fatal(err)
			}
			readDir := func(name string) ([]os.DirEntry, error) {
				entries, err := os.ReadDir(name)
				if name == partial && err == nil {
					return entries[:2], &os.PathError{Op: "readdir", Path: name, Err: syscall.EIO}
				}
				return entries, err
			}
			summary := &Summary{}
			if err := walkVideoTree(t.Context(), dir, state, summary, readDir); err != nil {
				t.Fatal(err)
			}
			if summary.ReadErrors != 1 || summary.FilesSeen != 1 || summary.Removed != 1 {
				t.Fatalf("partial listing summary = %+v", summary)
			}
			var remaining []string
			if err := conn.Model(&models.VideoLocation{}).Order("id").Pluck("relative_path", &remaining).Error; err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(remaining, want) {
				t.Fatalf("remaining paths = %v, want %v", remaining, want)
			}
			var tasks int64
			if err := conn.Model(&models.JavScrapeFileTask{}).Where("status='success'").Count(&tasks).Error; err != nil || tasks != 1 {
				t.Fatalf("remaining scrape tasks = %d, err=%v", tasks, err)
			}
		})
	}
}

func TestScanDirectoryContinuesAfterUnreadableSubdirectory(t *testing.T) {
	for _, mode := range []os.FileMode{0100, 0000} {
		t.Run(fmt.Sprintf("mode_%04o", mode), func(t *testing.T) {
			testScanDirectoryWithUnreadableSubdirectory(t, mode)
		})
	}
}

func TestScanDirectoryCleanupAfterScanOutcome(t *testing.T) {
	for _, scenario := range []string{"probe failure", "missing root", "unreadable root", "canceled scan"} {
		t.Run(scenario, func(t *testing.T) {
			deps := newTestDependencies()
			gdb, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
			if err != nil {
				t.Fatal(err)
			}
			deps.database = gdb
			deps.bindDatabase(t)
			t.Cleanup(func() {
				if sqlDB, err := gdb.DB(); err == nil {
					_ = sqlDB.Close()
				}
			})
			dir := models.Directory{Path: t.TempDir()}
			video := models.Video{Fingerprint: "retained"}
			for _, row := range []any{&dir, &video} {
				if err := gdb.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			location := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: "observed.mp4"}
			if err := gdb.Create(&location).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch scenario {
			case "probe failure":
				if err := os.WriteFile(filepath.Join(dir.Path, location.RelativePath), []byte("not a video"), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing root":
				if err := os.Remove(dir.Path); err != nil {
					t.Fatal(err)
				}
			case "unreadable root":
				if err := os.Chmod(dir.Path, 0000); err != nil {
					t.Skipf("cannot change directory permissions: %v", err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir.Path, 0700) })
				if _, err := os.ReadDir(dir.Path); !errors.Is(err, os.ErrPermission) {
					t.Skip("environment does not enforce directory read permissions")
				}
			case "canceled scan":
				cancel()
			}
			summary, err := deps.ScanDirectory(ctx, dir)
			if scenario == "canceled scan" {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("scan error = %v, want cancellation", err)
				}
			} else if scenario == "unreadable root" {
				if !errors.Is(err, os.ErrPermission) {
					t.Fatalf("scan error = %v, want permission denied", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if scenario == "probe failure" && (summary.FilesSeen != 1 || summary.Removed != 1) {
				t.Fatalf("unprocessed location was not removed: %+v", summary)
			}
			wantCount := int64(1)
			if scenario == "probe failure" {
				wantCount = 0
			}
			var count int64
			if err := gdb.Model(&models.VideoLocation{}).Where("id = ?", location.ID).Count(&count).Error; err != nil || count != wantCount {
				t.Fatalf("remaining locations = %d, want %d; err=%v", count, wantCount, err)
			}
			if err := gdb.First(&dir, dir.ID).Error; err != nil {
				t.Fatal(err)
			}
			if scenario != "probe failure" && dir.LastScanSummary.FinishedAtUnixMS != 0 {
				t.Fatalf("unscanned directory marked complete: %+v", dir.LastScanSummary)
			}
		})
	}
}

func testScanDirectoryWithUnreadableSubdirectory(t *testing.T, mode os.FileMode) {
	t.Helper()
	deps := newTestDependencies()
	directory := models.Directory{Path: t.TempDir()}
	unreadable := filepath.Join(directory.Path, "a-unreadable")
	if err := os.Mkdir(unreadable, 0700); err != nil {
		t.Fatal(err)
	}
	// The unreadable subtree must be preserved even when it can be searched.
	if err := os.Chmod(unreadable, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0700) })
	if _, err := os.ReadDir(unreadable); err == nil {
		t.Skip("environment permits reading directories without permission")
	}

	gdb, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
	if err != nil {
		t.Fatal(err)
	}

	deps.database = gdb
	deps.bindDatabase(t)
	t.Cleanup(func() {

		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	video := models.Video{Fingerprint: "readable-video", Size: 1, DurationSec: 1}
	for _, row := range []any{&directory, &video} {
		if err := gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Lexical ordering ensures this video is reached after the unreadable subtree.
	path := filepath.Join(directory.Path, "z-readable.mp4")
	if err := os.WriteFile(path, []byte{0}, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"z-readable.mp4", "a-unreadable/missing.mp4", "missing.mp4"} {
		loc := models.VideoLocation{VideoID: video.ID, DirectoryID: directory.ID, RelativePath: name, ModifiedAt: info.ModTime().UTC()}
		if err := gdb.Create(&loc).Error; err != nil {
			t.Fatal(err)
		}
	}
	summary, err := deps.ScanDirectory(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ReadErrors != 1 || summary.FilesSeen != 1 || summary.Removed != 1 {
		t.Fatalf("partial scan summary = %+v", summary)
	}
	var completed models.Directory
	if err := gdb.First(&completed, directory.ID).Error; err != nil {
		t.Fatal(err)
	}
	if completed.LastScanSummary.FinishedAtUnixMS == 0 || completed.LastScanSummary.Removed != 1 {
		t.Fatalf("scan summary was not saved: %+v", completed.LastScanSummary)
	}
	var count int64
	if err := gdb.Model(&models.VideoLocation{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("partial scan retained %d locations, err=%v", count, err)
	}

	// The deferred cleanup runs once the subtree can be listed completely.
	if err := os.Chmod(unreadable, 0700); err != nil {
		t.Fatal(err)
	}
	summary, err = deps.ScanDirectory(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ReadErrors != 0 || summary.FilesSeen != 1 || summary.Removed != 1 {
		t.Fatalf("recovered scan summary = %+v", summary)
	}
	if err := gdb.Model(&models.VideoLocation{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("recovered scan retained %d locations, err=%v", count, err)
	}
}

func TestWalkAndReconcileVideoFilesHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	directory := models.Directory{Path: t.TempDir()}
	if err := walkAndReconcileVideoFiles(ctx, directory, &syncState{}, &Summary{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("walk error = %v, want context canceled", err)
	}
}

func TestScanDirectoryRetainsVideosWithDoubleDotPrefixes(t *testing.T) {
	deps := newTestDependencies()
	gdb, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
	if err != nil {
		t.Fatal(err)
	}
	deps.database = gdb
	deps.bindDatabase(t)
	conn, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	dir := models.Directory{Path: t.TempDir()}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatal(err)
	}
	names := []string{"..archive/video.mp4", "..movie.mp4", "nested/..archive/video.mp4"}
	for _, name := range names {
		fullPath := filepath.Join(dir.Path, filepath.FromSlash(name))
		writeTestFile(t, fullPath, []byte("unchanged video"))
		info, err := os.Stat(fullPath)
		if err != nil {
			t.Fatal(err)
		}
		video := models.Video{Fingerprint: name, Size: info.Size()}
		if err := gdb.Create(&video).Error; err != nil {
			t.Fatal(err)
		}
		location := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: name, ModifiedAt: info.ModTime().UTC()}
		if err := gdb.Create(&location).Error; err != nil {
			t.Fatal(err)
		}
	}
	summary, err := deps.ScanDirectory(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if summary.FilesSeen != len(names) || summary.Removed != 0 || summary.ReadErrors != 0 {
		t.Fatalf("legitimate double-dot names were skipped: %+v", summary)
	}
	for _, name := range names {
		var count int64
		if err := gdb.Model(&models.VideoLocation{}).Where("directory_id = ? AND relative_path = ?", dir.ID, name).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("location %q missing after scan: count=%d, err=%v", name, count, err)
		}
	}
}

func TestWalkAndReconcileVideoFilesReturnsTraversalError(t *testing.T) {
	// A missing root deterministically exercises a directory read error on every platform.

	directory := models.Directory{Path: filepath.Join(t.TempDir(), "unavailable")}
	if err := walkAndReconcileVideoFiles(t.Context(), directory, &syncState{}, &Summary{}); err == nil {
		t.Fatal("incomplete traversal must fail before stale locations can be deleted")
	}
}
