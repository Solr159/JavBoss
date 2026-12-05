package directory

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"javboss/internal/db"
	"javboss/internal/models"
)

func TestRefreshDirectoryAvailability(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "availability.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	store := db.NewStore(database)
	for _, tc := range []struct {
		name        string
		kind        string
		missing     bool
		deleted     bool
		canceled    bool
		wantStatErr bool
		wantMissing bool
	}{
		{name: "restored directory", kind: "directory", missing: true},
		{name: "available directory", kind: "directory"},
		{name: "missing directory", kind: "absent", wantMissing: true},
		{name: "still missing", kind: "absent", missing: true, wantMissing: true},
		{name: "replaced by file", kind: "file", wantMissing: true},
		{name: "deleted directory ignored", kind: "absent", deleted: true},
		{name: "canceled check", kind: "directory", missing: true, canceled: true, wantMissing: true},
		{name: "permission error preserves available", kind: "inaccessible", wantStatErr: true},
		{name: "permission error preserves missing", kind: "inaccessible", missing: true, wantStatErr: true, wantMissing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "root")
			switch tc.kind {
			case "directory", "inaccessible":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				if tc.kind == "inaccessible" {
					parent := filepath.Dir(path)
					if err := os.Chmod(parent, 0000); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(parent, 0700) })
					if _, err := os.Stat(path); !errors.Is(err, os.ErrPermission) {
						t.Skip("filesystem or user does not enforce directory permissions")
					}
				}
			case "file":
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			dir := models.Directory{
				Path: path, Missing: tc.missing, IsDelete: tc.deleted,
				LastScanSummary: models.DirectoryScanSummary{FilesSeen: 7, FinishedAtUnixMS: 12345},
			}
			if err := database.Create(&dir).Error; err != nil {
				t.Fatal(err)
			}
			// GORM applies true defaults on insert; explicitly disable both settings.
			if err := database.Model(&dir).Updates(map[string]any{"enabled": false, "auto_scan_enabled": false}).Error; err != nil {
				t.Fatal(err)
			}
			dir.Enabled, dir.AutoScanEnabled = false, false
			video := models.Video{Fingerprint: tc.name}
			if err := database.Create(&video).Error; err != nil {
				t.Fatal(err)
			}
			location := models.VideoLocation{DirectoryID: dir.ID, VideoID: video.ID, RelativePath: "retained.mp4"}
			if err := database.Create(&location).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			err := RefreshDirectoryAvailability(ctx, store, dir)
			var wantErr error
			if tc.canceled {
				wantErr = context.Canceled
			} else if tc.wantStatErr {
				wantErr = os.ErrPermission
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("refresh availability: %v", err)
			}
			stored, err := store.GetDirectory(t.Context(), dir.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.Missing != tc.wantMissing {
				t.Fatalf("missing = %t, want %t", stored.Missing, tc.wantMissing)
			}
			if stored.Enabled || stored.AutoScanEnabled || stored.IsDelete != dir.IsDelete || stored.LastScanSummary != dir.LastScanSummary {
				t.Fatalf("availability check changed directory settings or scan summary: %+v", stored)
			}
			if err := database.First(&location, location.ID).Error; err != nil {
				t.Fatalf("availability check removed indexed location: %v", err)
			}
		})
	}
}
