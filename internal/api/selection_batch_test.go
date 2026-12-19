package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"javboss/internal/models"
)

func TestSelectionTagBatch(t *testing.T) {
	conn := javEditTestDB(t)
	for _, row := range []any{
		&models.Video{ID: 1, Fingerprint: "one"}, &models.Video{ID: 2, Fingerprint: "two"},
		&models.Tag{ID: 1, Name: "first"}, &models.Tag{ID: 2, Name: "second"},
		&models.Jav{ID: 1, Code: "ABC-001"}, &models.Jav{ID: 2, Code: "ABC-002"},
		&models.JavTag{ID: 1, Name: "first", IsUser: true}, &models.JavTag{ID: 2, Name: "second", IsUser: true},
		&models.JavTag{ID: 3, Name: "scraped"},
	} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	router.POST("/videos/tags/add", addTagsToVideos)
	router.POST("/videos/tags/remove", removeTagsFromVideos)
	router.POST("/jav/tags/add", addJavTagsToItems)
	for _, tc := range []struct {
		path, body string
		status     int
		count      int64
	}{
		{"/videos/tags/add", `{"video_ids":[1,2],"tag_ids":[1,99]}`, 400, 0},
		{"/videos/tags/add", `{"video_ids":[1,2],"tag_id":1}`, 204, 2},
		{"/videos/tags/add", `{"video_ids":[1,2,1],"tag_ids":[1,2,2]}`, 204, 4},
		{"/videos/tags/remove", `{"video_ids":[1,2],"tag_ids":[1,0]}`, 400, 4},
		{"/videos/tags/remove", `{"video_ids":[1,2],"tag_ids":[1,2]}`, 204, 0},
		{"/jav/tags/add", `{"jav_ids":[1,2],"tag_ids":[1,3]}`, 400, 0},
		{"/jav/tags/add", `{"jav_ids":[1,99],"tag_ids":[1,2]}`, 400, 0},
		{"/jav/tags/add", `{"jav_ids":[1,2],"tag_id":2}`, 204, 2},
		{"/jav/tags/add", `{"jav_ids":[1,2,2],"tag_ids":[1,2]}`, 204, 4},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
		if rec.Code != tc.status {
			t.Fatalf("%s %s got %d %s", tc.path, tc.body, rec.Code, rec.Body)
		}
		var model any = &models.VideoTag{}
		if strings.HasPrefix(tc.path, "/jav/") {
			model = &models.JavTagMap{}
		}
		var count int64
		if err := conn.Model(model).Count(&count).Error; err != nil || count != tc.count {
			t.Fatalf("%s %s: got %d links, want %d, err=%v", tc.path, tc.body, count, tc.count, err)
		}
	}
}

func TestDeleteVideoLocationsBatch(t *testing.T) {
	conn := javEditTestDB(t)
	for _, row := range []any{
		&models.Directory{ID: 1, Path: t.TempDir(), Enabled: true},
		&models.Video{ID: 1, Fingerprint: "copy"},
		&models.VideoLocation{ID: 1, VideoID: 1, DirectoryID: 1, RelativePath: "one.mp4"},
		&models.VideoLocation{ID: 2, VideoID: 1, DirectoryID: 1, RelativePath: "two.mp4"},
	} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	router.POST("/videos/locations/delete", deleteVideoLocationsBatch)
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", "/videos/locations/delete", strings.NewReader(body)))
		return rec
	}
	for _, body := range []string{
		`{"items":[]}`,
		`{"items":[{"video_id":1,"location_id":1},{"video_id":1,"location_id":0}]}`,
		`{"items":[{"video_id":1,"location_id":1},{"video_id":1,"location_id":1}]}`,
	} {
		if rec := post(body); rec.Code != 400 {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	// A slow deletion must still return both the deleted and failed locations.
	if err := conn.Callback().Delete().Before("gorm:delete").Register("test:slow_location_delete", func(tx *gorm.DB) {
		if tx.Statement.Table == "video_location" {
			time.Sleep(150 * time.Millisecond)
		}
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = 50 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	body := `{"items":[{"video_id":1,"location_id":1},{"video_id":999,"location_id":2}]}`
	response, err := client.Post(server.URL+"/videos/locations/delete", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("slow bulk deletion lost its response: %v", err)
	}
	defer response.Body.Close()
	var result struct {
		Deleted []int64 `json:"deleted_location_ids"`
		Failed  []struct {
			LocationID int64  `json:"location_id"`
			Reason     string `json:"error_en"`
		} `json:"failed"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || len(result.Deleted) != 1 || result.Deleted[0] != 1 || len(result.Failed) != 1 || result.Failed[0].LocationID != 2 || result.Failed[0].Reason == "" {
		t.Fatalf("result: %d %+v", response.StatusCode, result)
	}
	var locations []models.VideoLocation
	if err := conn.Find(&locations).Error; err != nil || len(locations) != 1 || locations[0].ID != 2 {
		t.Fatalf("remaining locations %+v err=%v", locations, err)
	}
}

func TestSelectionTagBatchRollbackAcrossChunks(t *testing.T) {
	conn := javEditTestDB(t)
	if err := conn.Create(&models.Tag{Name: "selected", ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	videos := make([]models.Video, 501)
	ids := make([]int64, len(videos))
	for index := range videos {
		ids[index] = int64(index + 1)
		videos[index] = models.Video{ID: ids[index], Fingerprint: strconv.Itoa(index + 1)}
	}
	if err := conn.CreateInBatches(&videos, 50).Error; err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(`CREATE TRIGGER fail_last BEFORE INSERT ON video_tag WHEN NEW.video_id=501
 BEGIN SELECT RAISE(ABORT, 'last location failed'); END`).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/videos/tags/add", addTagsToVideos)
	body, err := json.Marshal(gin.H{"tag_ids": []int64{1}, "video_ids": ids})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status int
		count  int64
	}{{400, 0}, {204, 501}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/videos/tags/add", bytes.NewReader(body)))
		if rec.Code != tc.status {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var count int64
		if err := conn.Model(&models.VideoTag{}).Count(&count).Error; err != nil || count != tc.count {
			t.Fatalf("got %d links, want %d: %v", count, tc.count, err)
		}
		if tc.status == 400 {
			if err := conn.Exec("DROP TRIGGER fail_last").Error; err != nil {
				t.Fatal(err)
			}
		}
	}
}
