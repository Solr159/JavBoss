package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	dbpkg "javboss/internal/db"
	"javboss/internal/models"
)

func TestDirectoryDuplicates(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "duplicates.db"))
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
	root := t.TempDir()
	dirs := []models.Directory{
		{Path: root}, {Path: t.TempDir()}, {Path: t.TempDir(), IsDelete: true},
		{Path: t.TempDir(), Missing: true}, {Path: t.TempDir()}, {Path: filepath.Join(root, "nested")},
	}
	for i := range dirs {
		if err := database.Create(&dirs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Model(&dirs[4]).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	videos := make([]models.Video, 7)
	for i := range videos {
		videos[i] = models.Video{Fingerprint: fmt.Sprintf("fingerprint-%d", i), Size: 4, DurationSec: 60}
		if i == 6 {
			videos[i].Fingerprint = ""
		}
		if err := database.Create(&videos[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	add := func(video, dir int, path string) models.VideoLocation {
		t.Helper()
		loc := models.VideoLocation{VideoID: videos[video].ID, DirectoryID: dirs[dir].ID, RelativePath: path, Filename: filepath.Base(path)}
		if err := database.Create(&loc).Error; err != nil {
			t.Fatal(err)
		}
		return loc
	}
	original := add(0, 0, "original.mp4")
	copy := add(0, 1, "copy.mp4")
	add(0, 2, "deleted-root.mp4")
	add(0, 3, "offline.mp4")
	add(0, 4, "disabled.mp4")
	add(1, 0, "single.mp4")
	add(1, 2, "deleted-copy.mp4") // Deleted roots cannot create duplicate groups.
	add(2, 1, "unrelated-a.mp4")
	add(2, 1, "unrelated-b.mp4") // No location in the requested root.
	add(3, 0, "nested/same.mp4")
	add(3, 5, "same.mp4") // Overlapping roots index one physical path.
	add(4, 0, "local-a.mp4")
	add(4, 0, "local-b.mp4")
	add(5, 0, "../invalid.mp4")
	add(5, 1, "valid.mp4")
	add(6, 0, "unknown-a.mp4")
	add(6, 0, "unknown-b.mp4") // No usable fingerprint.
	router := gin.New()
	RegisterRoutes(router)
	request := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
		return response
	}
	response := request(http.MethodGet, fmt.Sprintf("/directories/%d/duplicates", dirs[0].ID))
	var result struct {
		Groups []duplicateVideoGroup `json:"groups"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != 200 {
		t.Fatalf("response: %d %s err=%v", response.Code, response.Body, err)
	}
	if len(result.Groups) != 2 {
		t.Fatalf("unexpected groups: %+v", result.Groups)
	}
	group := result.Groups[0]
	if group.VideoID != videos[0].ID || group.Size != 4 || group.DurationSec != 60 || len(group.Locations) != 4 {
		t.Fatalf("cross-directory group: %+v", group)
	}
	if group.Locations[0].Path != filepath.Join(root, "original.mp4") || !group.Locations[2].Missing || group.Locations[3].Enabled {
		t.Fatalf("location flags/paths: %+v", group.Locations)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache header")
	}
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"bad", 400}, {"0", 400}, {"999999", 404}, {fmt.Sprint(dirs[2].ID), 404}, {fmt.Sprint(dirs[3].ID), 409},
	} {
		if r := request(http.MethodGet, "/directories/"+tc.id+"/duplicates"); r.Code != tc.status {
			t.Fatalf("id=%s status=%d body=%s", tc.id, r.Code, r.Body)
		}
	}
	// The existing delete route removes only the selected file/location; metadata and other copies survive.
	for _, path := range []string{filepath.Join(root, original.RelativePath), filepath.Join(dirs[1].Path, copy.RelativePath)} {
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	response = request(http.MethodDelete, fmt.Sprintf("/videos/%d/locations/%d", copy.VideoID, copy.ID))
	if response.Code != 200 {
		t.Fatalf("delete: %d %s", response.Code, response.Body)
	}
	if _, err := os.Stat(filepath.Join(dirs[1].Path, copy.RelativePath)); !os.IsNotExist(err) {
		t.Fatalf("copy still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, original.RelativePath)); err != nil {
		t.Fatalf("original affected: %v", err)
	}
	var count int64
	database.Model(&models.Video{}).Where("id = ?", copy.VideoID).Count(&count)
	if count != 1 {
		t.Fatal("video metadata removed")
	}
	database.Model(&models.VideoLocation{}).Where("id = ?", original.ID).Count(&count)
	if count != 1 {
		t.Fatal("original location removed")
	}
	response = request(http.MethodGet, fmt.Sprintf("/directories/%d/duplicates", dirs[2].ID))
	if response.Code != 404 {
		t.Fatal("deleted directory exposed")
	}
	empty := models.Directory{Path: t.TempDir()}
	if err := database.Create(&empty).Error; err != nil {
		t.Fatal(err)
	}
	response = request(http.MethodGet, fmt.Sprintf("/directories/%d/duplicates", empty.ID))
	if response.Code != 200 || response.Body.String() != `{"groups":[]}` {
		t.Fatalf("empty: %d %s", response.Code, response.Body)
	}
}
