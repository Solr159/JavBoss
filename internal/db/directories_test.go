package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"javboss/internal/models"
)

func TestListDirectoriesIncludesCurrentVideoCounts(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	directories := []models.Directory{
		{Path: "/media/one"},
		{Path: "/media/two"},
	}
	if err := gdb.Create(&directories).Error; err != nil {
		t.Fatalf("create directories: %v", err)
	}
	javRec := models.Jav{Code: "COUNT-001", Title: "Counted scrape"}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	videos := []models.Video{
		{Fingerprint: "directory-count-one"},
		{Fingerprint: "directory-count-two"},
		{Fingerprint: "directory-count-hidden"},
		{Fingerprint: "directory-count-other"},
	}
	if err := gdb.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	first, err := deps.store.UpsertVideoLocation(ctx, videos[0].ID, directories[0].ID, "one.mp4", now)
	if err != nil {
		t.Fatalf("create first location: %v", err)
	}
	if _, err := deps.store.UpsertVideoLocation(ctx, videos[1].ID, directories[0].ID, "two.mp4", now); err != nil {
		t.Fatalf("create second location: %v", err)
	}
	hidden, err := deps.store.UpsertVideoLocation(ctx, videos[2].ID, directories[0].ID, "hidden.mp4", now)
	if err != nil {
		t.Fatalf("create hidden location: %v", err)
	}
	other, err := deps.store.UpsertVideoLocation(ctx, videos[3].ID, directories[1].ID, "other.mp4", now)
	if err != nil {
		t.Fatalf("create other location: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).
		Where("id IN ?", []int64{first.ID, other.ID}).
		Update("jav_id", javRec.ID).Error; err != nil {
		t.Fatalf("mark locations scraped: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).
		Where("id = ?", hidden.ID).
		Delete(&models.VideoLocation{}).Error; err != nil {
		t.Fatalf("hide location: %v", err)
	}

	got, err := deps.store.ListDirectories(ctx)
	if err != nil {
		t.Fatalf("list directories: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("directory count = %d, want 2", len(got))
	}
	if got[0].ScannedVideoCount != 2 || got[0].ScrapedVideoCount != 1 {
		t.Fatalf("first directory counts = scanned %d scraped %d, want 2 and 1", got[0].ScannedVideoCount, got[0].ScrapedVideoCount)
	}
	if got[1].ScannedVideoCount != 1 || got[1].ScrapedVideoCount != 1 {
		t.Fatalf("second directory counts = scanned %d scraped %d, want 1 and 1", got[1].ScannedVideoCount, got[1].ScrapedVideoCount)
	}
}

func TestUpdateDirectoryLastScanSummary(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	dir := models.Directory{Path: "/media/scan-summary"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	want := models.DirectoryScanSummary{
		FilesSeen:        20,
		Inserted:         5,
		Updated:          4,
		Removed:          3,
		DurationMS:       2345,
		FinishedAtUnixMS: 1720000000123,
	}
	if err := deps.store.UpdateDirectoryLastScanSummary(ctx, dir.ID, want); err != nil {
		t.Fatalf("update directory scan summary: %v", err)
	}

	items, err := deps.store.ListDirectories(ctx)
	if err != nil {
		t.Fatalf("list directories: %v", err)
	}
	if len(items) != 1 || items[0].LastScanSummary != want {
		t.Fatalf("last scan summary = %+v, want %+v", items, want)
	}
}

func TestDirectorySchemaIncludesLastScanSummary(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	assertTableColumns(t, gdb, "directory", []string{
		"id", "path", "missing", "is_delete", "created_at", "updated_at", "last_scan_summary",
		"auto_scan_enabled", "auto_scan_interval_minutes", "enabled", "cloud_scan_mode",
		"last_scan_id", "scrape_status", "scrape_started", "scrape_finished", "scrape_error",
	})
}

func TestDirectoryEnabledDefaultsTrueAndCanBeUpdated(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	dir := models.Directory{Path: "/media/enabled-setting"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if !dir.Enabled {
		t.Fatal("new directory should be enabled by default")
	}

	enabled := false
	updated, err := deps.store.UpdateDirectory(ctx, dir.ID, nil, nil, &enabled)
	if err != nil {
		t.Fatalf("disable directory: %v", err)
	}
	if updated == nil || updated.Enabled {
		t.Fatalf("updated directory = %#v, want disabled", updated)
	}
}

func TestDisabledDirectoryContentsAreNotVisible(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	dir := models.Directory{Path: "/media/disabled-contents"}
	video := models.Video{Fingerprint: "disabled-directory-content"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	if _, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "movie.mp4", time.Now()); err != nil {
		t.Fatalf("create video location: %v", err)
	}

	items, err := deps.store.ListVideos(ctx, 10, 0, nil, "", "recent", nil, nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("enabled directory videos = %#v, err = %v", items, err)
	}
	enabled := false
	if _, err := deps.store.UpdateDirectory(ctx, dir.ID, nil, nil, &enabled); err != nil {
		t.Fatalf("disable directory: %v", err)
	}
	items, err = deps.store.ListVideos(ctx, 10, 0, nil, "", "recent", nil, nil)
	if err != nil {
		t.Fatalf("list videos after disabling directory: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("disabled directory videos should be hidden: %#v", items)
	}
}

func TestDisabledDirectoryLocationsAreExcludedFromActiveReads(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	disabledDir := models.Directory{Path: "/media/disabled-location"}
	enabledDir := models.Directory{Path: "/media/enabled-location"}
	if err := gdb.Create(&disabledDir).Error; err != nil {
		t.Fatalf("create disabled directory: %v", err)
	}
	if err := gdb.Create(&enabledDir).Error; err != nil {
		t.Fatalf("create enabled directory: %v", err)
	}
	video := models.Video{Fingerprint: "mixed-directory-visibility"}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	disabledLoc, err := deps.store.UpsertVideoLocation(ctx, video.ID, disabledDir.ID, "disabled.mp4", now)
	if err != nil {
		t.Fatalf("create disabled location: %v", err)
	}
	enabledLoc, err := deps.store.UpsertVideoLocation(ctx, video.ID, enabledDir.ID, "enabled.mp4", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("create enabled location: %v", err)
	}

	enabled := false
	if _, err := deps.store.UpdateDirectory(ctx, disabledDir.ID, nil, nil, &enabled); err != nil {
		t.Fatalf("disable directory: %v", err)
	}

	got, err := deps.store.GetVideo(ctx, video.ID)
	if err != nil {
		t.Fatalf("get video: %v", err)
	}
	if got == nil || got.LocationID != enabledLoc.ID {
		t.Fatalf("primary location = %#v, want enabled location %d", got, enabledLoc.ID)
	}
	if len(got.Locations) != 1 || got.Locations[0].ID != enabledLoc.ID {
		t.Fatalf("preloaded locations = %#v, want only enabled location", got.Locations)
	}

	primary, err := deps.store.GetPrimaryVideoLocation(ctx, video.ID)
	if err != nil {
		t.Fatalf("get primary location: %v", err)
	}
	if primary == nil || primary.ID != enabledLoc.ID {
		t.Fatalf("primary location = %#v, want enabled location %d", primary, enabledLoc.ID)
	}
	disabled, err := deps.store.GetActiveVideoLocation(ctx, video.ID, disabledLoc.ID)
	if err != nil {
		t.Fatalf("get disabled location: %v", err)
	}
	if disabled != nil {
		t.Fatalf("disabled location should not be active: %#v", disabled)
	}
	active, err := deps.store.GetActiveVideoLocation(ctx, video.ID, enabledLoc.ID)
	if err != nil {
		t.Fatalf("get enabled location: %v", err)
	}
	if active == nil || active.ID != enabledLoc.ID {
		t.Fatalf("enabled location = %#v, want %d", active, enabledLoc.ID)
	}

	disabledVideoID, err := deps.store.GetVideoIDByPath(ctx, disabledDir.Path, disabledLoc.RelativePath)
	if err != nil {
		t.Fatalf("get video ID from disabled path: %v", err)
	}
	if disabledVideoID != 0 {
		t.Fatalf("disabled path resolved video ID %d, want 0", disabledVideoID)
	}
	enabledVideoID, err := deps.store.GetVideoIDByPath(ctx, enabledDir.Path, enabledLoc.RelativePath)
	if err != nil {
		t.Fatalf("get video ID from enabled path: %v", err)
	}
	if enabledVideoID != video.ID {
		t.Fatalf("enabled path resolved video ID %d, want %d", enabledVideoID, video.ID)
	}
}

func TestDirectoryAutoScanSettingsDefaultAndUpdate(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	dir := models.Directory{Path: "/media/auto-scan-settings"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if !dir.AutoScanEnabled || dir.AutoScanIntervalMinutes != 1 {
		t.Fatalf("default auto scan settings = enabled %t interval %d, want true and 1", dir.AutoScanEnabled, dir.AutoScanIntervalMinutes)
	}

	enabled := false
	intervalMinutes := 30
	wantSummary := models.DirectoryScanSummary{
		FilesSeen:        12,
		FinishedAtUnixMS: 1750000000000,
	}
	if err := deps.store.UpdateDirectoryLastScanSummary(ctx, dir.ID, wantSummary); err != nil {
		t.Fatalf("set directory scan summary: %v", err)
	}
	updated, err := deps.store.UpdateDirectoryScanSettings(ctx, dir.ID, &enabled, &intervalMinutes, nil)
	if err != nil {
		t.Fatalf("update directory auto scan settings: %v", err)
	}
	if updated == nil || updated.AutoScanEnabled || updated.AutoScanIntervalMinutes != intervalMinutes {
		t.Fatalf("updated auto scan settings = %#v, want disabled and %d minutes", updated, intervalMinutes)
	}
	if updated.LastScanSummary != wantSummary {
		t.Fatalf("scan settings update changed last scan summary: got %+v want %+v", updated.LastScanSummary, wantSummary)
	}
}

func TestMissingDirectoryContentsRemainVisible(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/offline/media", Missing: true}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create missing directory: %v", err)
	}
	video := models.Video{
		Fingerprint: "missing-directory-video",
		Size:        1024,
		DurationSec: 120,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	javRec := models.Jav{Code: "OFFLINE-001", Title: "Offline video"}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	loc, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "OFFLINE-001.mp4", now)
	if err != nil {
		t.Fatalf("upsert video location: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).
		Where("id = ?", loc.ID).
		Update("jav_id", javRec.ID).Error; err != nil {
		t.Fatalf("link jav: %v", err)
	}

	items, err := deps.store.ListVideos(ctx, 20, 0, nil, "", "recent", nil, []int64{dir.ID})
	if err != nil {
		t.Fatalf("list videos: %v", err)
	}
	if len(items) != 1 || items[0].LocationID != loc.ID || !items[0].DirectoryRef.Missing {
		t.Fatalf("missing directory video should remain visible: %#v", items)
	}
	count, err := deps.store.CountVideos(ctx, nil, "", []int64{dir.ID})
	if err != nil {
		t.Fatalf("count videos: %v", err)
	}
	if count != 1 {
		t.Fatalf("missing directory video should be counted: got %d want 1", count)
	}
	got, err := deps.store.GetVideo(ctx, video.ID)
	if err != nil {
		t.Fatalf("get video: %v", err)
	}
	if got == nil || len(got.Locations) != 1 || !got.Locations[0].DirectoryRef.Missing {
		t.Fatalf("missing directory video details should remain visible: %#v", got)
	}

	javItems, total, err := deps.store.SearchJav(ctx, nil, nil, "", "recent", 20, 0, nil, []int64{dir.ID})
	if err != nil {
		t.Fatalf("search jav: %v", err)
	}
	if total != 1 || len(javItems) != 1 || javItems[0].ID != javRec.ID {
		t.Fatalf("missing directory jav should remain visible: total=%d items=%#v", total, javItems)
	}
}

func TestUpdateDirectoryPathDeletesExistingVideoLocations(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	oldRoot := t.TempDir()
	newRoot := t.TempDir()
	dir := models.Directory{Path: oldRoot}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "movie.mp4",
		Filename:    "movie.mp4",
		Fingerprint: "movie-fingerprint",
		Size:        1024,
		DurationSec: 120,
		ModifiedAt:  now,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	loc, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "movie.mp4", now)
	if err != nil {
		t.Fatalf("upsert video location: %v", err)
	}

	updated, err := deps.store.UpdateDirectory(ctx, dir.ID, &newRoot, nil, nil)
	if err != nil {
		t.Fatalf("update directory path: %v", err)
	}
	if updated == nil {
		t.Fatal("updated directory is nil")
	}
	if updated.Path != filepath.Clean(newRoot) {
		t.Fatalf("unexpected updated path: got %q want %q", updated.Path, filepath.Clean(newRoot))
	}

	var remaining int64
	if err := gdb.Model(&models.VideoLocation{}).Where("id = ?", loc.ID).Count(&remaining).Error; err != nil || remaining != 0 {
		t.Fatalf("old location must be removed: count=%d, err=%v", remaining, err)
	}

	items, err := deps.store.ListVideos(ctx, 20, 0, nil, "", "recent", nil, []int64{dir.ID})
	if err != nil {
		t.Fatalf("list videos after hiding locations: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("hidden locations should not be listed before rescan: %#v", items)
	}

	recovered, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "movie.mp4", now)
	if err != nil {
		t.Fatalf("restore video location: %v", err)
	}
	if recovered.ID == loc.ID || recovered.VideoID != video.ID {
		t.Fatalf("expected new location reusing original video: %+v", recovered)
	}
}
