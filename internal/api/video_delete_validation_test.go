package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	dbpkg "javboss/internal/db"
	"javboss/internal/models"
)

func videoDeletionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "deletion.db"))
	if err != nil {
		t.Fatal(err)
	}
	deps.database = database
	deps.bindDatabase(t)
	t.Cleanup(func() {
		if conn, err := database.DB(); err == nil {
			_ = conn.Close()
		}
	})
	return database
}

func TestDeleteVideoLocationRetainedCopy(t *testing.T) {
	database := videoDeletionTestDB(t)
	router := gin.New()
	router.DELETE("/videos/:id/locations/:location_id", deleteVideoLocation)
	for _, tc := range []struct {
		name   string
		status int
	}{
		{"exists", 200}, {"disabled directory", 200}, {"missing file", 409},
		{"changed size", 409}, {"changed timestamp", 409}, {"directory instead of file", 409},
		{"wrong video", 409}, {"missing directory flag", 409}, {"missing directory", 409},
		{"same physical path", 409}, {"same location", 400}, {"invalid id", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targetDir := models.Directory{Path: t.TempDir()}
			keepDir := models.Directory{Path: t.TempDir()}
			video := models.Video{Fingerprint: tc.name, Size: 4}
			for _, record := range []any{&targetDir, &keepDir, &video} {
				if err := database.Create(record).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(targetDir.Path, "nested"), 0700); err != nil {
				t.Fatal(err)
			}
			targetPath := filepath.Join(targetDir.Path, "nested", "copy.mp4")
			keepPath := filepath.Join(keepDir.Path, "a.mp4")
			for _, path := range []string{targetPath, keepPath} {
				if err := os.WriteFile(path, []byte("same"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			keepInfo, err := os.Stat(keepPath)
			if err != nil {
				t.Fatal(err)
			}
			target := models.VideoLocation{VideoID: video.ID, DirectoryID: targetDir.ID, RelativePath: "nested/copy.mp4"}
			keep := models.VideoLocation{VideoID: video.ID, DirectoryID: keepDir.ID, RelativePath: "a.mp4", ModifiedAt: keepInfo.ModTime()}
			for _, record := range []any{&target, &keep} {
				if err := database.Create(record).Error; err != nil {
					t.Fatal(err)
				}
			}
			retainID := fmt.Sprint(keep.ID)
			switch tc.name {
			case "missing file":
				err = os.Remove(keepPath)
			case "changed size":
				err = os.WriteFile(keepPath, []byte("changed"), 0600)
			case "changed timestamp":
				err = os.Chtimes(keepPath, keepInfo.ModTime(), keepInfo.ModTime().Add(time.Hour))
			case "directory instead of file":
				if err := os.Remove(keepPath); err != nil {
					t.Fatal(err)
				}
				err = os.Mkdir(keepPath, 0700)
			case "wrong video":
				other := models.Video{Fingerprint: "unrelated video"}
				if err := database.Create(&other).Error; err != nil {
					t.Fatal(err)
				}
				err = database.Model(&keep).Update("video_id", other.ID).Error
			case "missing directory flag":
				err = database.Model(&keepDir).Update("missing", true).Error
			case "disabled directory":
				err = database.Model(&keepDir).Update("enabled", false).Error
			case "missing directory":
				err = os.Rename(keepDir.Path, keepDir.Path+"-offline")
				t.Cleanup(func() { _ = os.Rename(keepDir.Path+"-offline", keepDir.Path) })
			case "same physical path":
				aliasDir := models.Directory{Path: filepath.Join(targetDir.Path, "nested")}
				if err := database.Create(&aliasDir).Error; err != nil {
					t.Fatal(err)
				}
				err = database.Model(&keep).Updates(map[string]any{"directory_id": aliasDir.ID, "relative_path": "copy.mp4"}).Error
			case "same location":
				retainID = fmt.Sprint(target.ID)
			case "invalid id":
				retainID = "bad"
			}
			if err != nil {
				t.Fatal(err)
			}
			request := func(loc models.VideoLocation) *httptest.ResponseRecorder {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete,
					fmt.Sprintf("/videos/%d/locations/%d?retain_location_id=%s", video.ID, loc.ID, retainID), nil))
				return response
			}
			response := request(target)
			if response.Code != tc.status {
				t.Fatalf("got %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			var count int64
			if err := database.Model(&models.VideoLocation{}).Where("id = ?", target.ID).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if tc.status != http.StatusOK {
				if count != 1 {
					t.Fatal("target record removed on validation failure")
				}
				if data, err := os.ReadFile(targetPath); err != nil || string(data) != "same" {
					t.Fatalf("target affected: %q %v", data, err)
				}
			} else {
				if count != 0 {
					t.Fatal("target record not removed")
				}
				if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
					t.Fatalf("target not deleted: %v", err)
				}
				if data, err := os.ReadFile(keepPath); err != nil || string(data) != "same" {
					t.Fatalf("keeper affected: %q %v", data, err)
				}
			}
			if tc.name == "exists" {
				// Removing the keeper between consecutive requests must stop the next deletion.
				if err := os.Remove(keepPath); err != nil {
					t.Fatal(err)
				}
				next := models.VideoLocation{VideoID: video.ID, DirectoryID: targetDir.ID, RelativePath: "next.mp4"}
				if err := database.Create(&next).Error; err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(targetDir.Path, next.RelativePath)
				if err := os.WriteFile(path, []byte("same"), 0600); err != nil {
					t.Fatal(err)
				}
				if response := request(next); response.Code != http.StatusConflict {
					t.Fatalf("keeper was not rechecked: %d %s", response.Code, response.Body)
				}
				if _, err := os.Stat(path); err != nil {
					t.Fatal("last surviving copy removed")
				}
			}
		})
	}
}

func TestDeleteVideoLocationDisconnectedRoot(t *testing.T) {
	database := videoDeletionTestDB(t)
	root := filepath.Join(t.TempDir(), "device")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "movie.mp4")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := models.Directory{Path: root, Missing: false}
	video := models.Video{Fingerprint: "disconnected"}
	for _, record := range []any{&dir, &video} {
		if err := database.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	loc := models.VideoLocation{VideoID: video.ID, DirectoryID: dir.ID, RelativePath: "movie.mp4"}
	if err := database.Create(&loc).Error; err != nil {
		t.Fatal(err)
	}
	// Simulate a device disappearing after its last successful availability check.
	if err := os.Rename(root, root+"-offline"); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.DELETE("/videos/:id/locations/:location_id", deleteVideoLocation)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/videos/%d/locations/%d", video.ID, loc.ID), nil))
	if response.Code != http.StatusConflict {
		t.Fatalf("got %d: %s", response.Code, response.Body)
	}
	if err := database.First(&loc, loc.ID).Error; err != nil {
		t.Fatalf("record was discarded: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root+"-offline", "movie.mp4")); err != nil || string(data) != "keep" {
		t.Fatalf("offline file affected: %q %v", data, err)
	}
}
