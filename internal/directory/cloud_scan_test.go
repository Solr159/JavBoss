package directory

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/models"
	"javboss/internal/util"
	"javboss/internal/video/screenshot"
)

func TestCloudScanCompletesBeforeBackgroundThumbnails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX executable")
	}
	// Tool lookup is cached with sync.Once. Isolate fake executables so repeated
	// runs and other tests cannot inherit a path that t.TempDir has removed.
	if os.Getenv("JAVBOSS_TEST_CLOUD_SCAN_CHILD") != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), executable, "-test.run=^TestCloudScanCompletesBeforeBackgroundThumbnails$")
		cmd.Env = append(os.Environ(), "JAVBOSS_TEST_CLOUD_SCAN_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cloud scan subprocess: %v\n%s", err, out)
		}
		return
	}
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("JAVBOSS_CONTAINER", "0")
	t.Setenv("JAVBOSS_BUILD_MODE", "")
	// Stand in for both MPV and FFmpeg, retaining their actual command execution,
	// cancellation, source selection and output-file handling.
	script := `#!/bin/sh
source_path=
output_path=
previous=
for arg do
  if [ "$previous" = "-i" ]; then source_path="$arg"; fi
  case "$arg" in --vo-image-outdir=*) output_path="${arg#*=}/00000001.jpg";; esac
  previous="$arg"
done
if [ -z "$source_path" ]; then source_path="$arg"; else output_path="$arg"; fi
printf '%s\n' "$source_path" >> "$JAVBOSS_TEST_CAPTURE_LOG"
while [ ! -f "$JAVBOSS_TEST_CAPTURE_RELEASE" ]; do sleep 0.02; done
printf '%s' "$source_path" > "$output_path"
`
	mpv := filepath.Join(root, "mpv")
	ffmpeg := filepath.Join(root, util.FFmpegToolRelativePath())
	for _, path := range []string{mpv, ffmpeg} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MPV_PATH", mpv)
	logPath := filepath.Join(root, "captures.log")
	t.Setenv("JAVBOSS_TEST_CAPTURE_LOG", logPath)
	releasePath := filepath.Join(root, "release")
	t.Setenv("JAVBOSS_TEST_CAPTURE_RELEASE", releasePath)
	deps := newTestDependencies()
	conn, err := db.Open(filepath.Join(root, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	deps.database = conn
	deps.bindDatabase(t)
	local := models.Directory{Path: t.TempDir()}
	cloud := models.Directory{Path: t.TempDir(), CloudScanMode: true}
	for _, dir := range []*models.Directory{&local, &cloud} {
		if err := conn.Create(dir).Error; err != nil {
			t.Fatal(err)
		}
	}
	var videos []models.Video
	for _, name := range []string{"a.mp4", "b.mp4"} {
		path := filepath.Join(cloud.Path, name)
		if err := os.WriteFile(path, []byte("unchanged video"), 0600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		video := models.Video{Fingerprint: name, Size: info.Size(), DurationSec: 300}
		if err := conn.Create(&video).Error; err != nil {
			t.Fatal(err)
		}
		// The primary DB location points elsewhere. Background capture must still use cloud.Path.
		for _, dir := range []models.Directory{local, cloud} {
			if _, err := db.Default().UpsertVideoLocation(t.Context(), video.ID, dir.ID, name, info.ModTime()); err != nil {
				t.Fatal(err)
			}
		}
		videos = append(videos, video)
	}
	ctx, cancel := context.WithCancel(t.Context())
	screenshot.Start(ctx, root)
	t.Cleanup(func() { cancel(); screenshot.Start(context.Background(), "") })

	waitFor := func(check func() bool) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for !check() {
			select {
			case <-deadline:
				t.Fatal("timed out waiting for background screenshots")
			case <-ticker.C:
			}
		}
	}
	scanCtx, cancelScan := context.WithCancel(t.Context())
	defer cancelScan()
	scanDone := make(chan error, 1)
	go func() {
		summary, err := deps.ScanDirectory(scanCtx, cloud)
		if err == nil && (summary.FilesSeen != 2 || summary.Removed != 0 || summary.Inserted != 0) {
			err = fmt.Errorf("unexpected summary: %+v", summary)
		}
		scanDone <- err
	}()
	select {
	case err := <-scanDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("scan waited for the blocked screenshot")
	}
	cancelScan() // Queued work belongs to the application, not the completed scan.
	firstPath := filepath.Join(cloud.Path, "a.mp4")
	waitFor(func() bool { data, _ := os.ReadFile(logPath); return string(data) == firstPath+"\n" })
	imagePath := func(video models.Video) string {
		return filepath.Join(root, "video", strconv.FormatInt(video.ID, 10), "screenshot", "128.jpg")
	}
	if _, err := os.Stat(imagePath(videos[0])); !os.IsNotExist(err) {
		t.Fatalf("blocked capture produced an image: %v", err)
	}
	if err := os.WriteFile(releasePath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, video := range videos {
		waitFor(func() bool {
			data, _ := os.ReadFile(imagePath(video))
			return string(data) == filepath.Join(cloud.Path, video.Fingerprint)
		})
	}
	// Subsequent scans reuse cached images rather than adding more cloud I/O.
	if _, err := deps.ScanDirectory(t.Context(), cloud); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(logPath)
	want := firstPath + "\n" + filepath.Join(cloud.Path, "b.mp4") + "\n"
	if err != nil || string(log) != want {
		t.Fatalf("background sources = %q, %v", log, err)
	}
	// Newly indexed files also enter the cloud queue from the upsert path. A later
	// upsert of existing content must be able to refill a missing image as well.
	newPath := filepath.Join(cloud.Path, "new.mp4")
	if err := os.WriteFile(newPath, []byte("new video"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(newPath)
	if err != nil {
		t.Fatal(err)
	}
	state, err := loadDirectorySyncState(t.Context(), cloud.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := &FileEntry{DirectoryID: cloud.ID, RelativePath: "new.mp4", AbsolutePath: newPath,
		Size: info.Size(), ModifiedAt: info.ModTime(), DurationSec: 300, Fingerprint: "new-cloud-video", CloudScanMode: true}
	for _, inserted := range []int{1, 0} {
		summary := &Summary{}
		if err := upsertVideo(t.Context(), entry, state, summary); err != nil {
			t.Fatal(err)
		}
		if summary.Inserted != inserted {
			t.Fatalf("inserted = %d, want %d", summary.Inserted, inserted)
		}
		video, err := db.Default().GetVideoByFingerprint(t.Context(), entry.Fingerprint)
		if err != nil || video == nil {
			t.Fatalf("find indexed video: video=%v err=%v", video, err)
		}
		path := imagePath(*video)
		waitFor(func() bool { data, _ := os.ReadFile(path); return string(data) == newPath })
		if inserted == 1 {
			// Wait for the worker to finish its task before simulating a later retry.
			// A fresh queue models restarting the app with a missing cached image.
			cancel()
			screenshot.Start(t.Context(), root)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
	}
}
