package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	dbpkg "javboss/internal/db"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
)

func TestVideoTagIDFiltersSurviveRenamesAndMatchListCount(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "tags.db"))
	if err != nil {
		t.Fatal(err)
	}
	deps.database = database
	deps.bindDatabase(t)
	conn, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	dir := models.Directory{Path: "/video-tag-id-test"}
	tags := []models.Tag{{Name: "Old"}, {Name: "Second"}}
	for _, value := range []any{&dir, &tags} {
		if err := database.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		video := models.Video{Fingerprint: fmt.Sprintf("tag-id-%d", i)}
		if err := database.Create(&video).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := dbpkg.Default().UpsertVideoLocation(context.Background(), video.ID, dir.ID, fmt.Sprintf("clip-%d.mp4", i), time.Now()); err != nil {
			t.Fatal(err)
		}
		for j := 0; j <= i; j++ {
			if err := database.Create(&models.VideoTag{VideoID: video.ID, TagID: tags[j].ID}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/videos", listVideos)
	check := func(query string, status, total int) {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/videos?"+query, nil))
		if response.Code != status {
			t.Fatalf("%s: status %d: %s", query, response.Code, response.Body.String())
		}
		if status != http.StatusOK {
			return
		}
		var body struct {
			Items []models.Video `json:"items"`
			Total int            `json:"total"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Items) != total || body.Total != total {
			t.Fatalf("%s: items=%d total=%d want=%d", query, len(body.Items), body.Total, total)
		}
	}
	first, second := tags[0].ID, tags[1].ID
	check(fmt.Sprintf("tag_ids=%d", first), 200, 2)
	check(fmt.Sprintf("tag_ids=%d,%d,%d", first, second, first), 200, 1)
	check(fmt.Sprintf("tag_ids=%d,999999", first), 200, 0)
	check("tags=Old", 200, 2)
	if err := database.Model(&models.Tag{}).Where("id = ?", first).Update("name", "New").Error; err != nil {
		t.Fatal(err)
	}
	check(fmt.Sprintf("tag_ids=%d&tags=Old", first), 200, 2)
	check("tags=Old", 200, 0)
	check("tags=New", 200, 2)
	for _, invalid := range []string{"0", "-1", "bad", "1.5", "1,bad"} {
		check("tag_ids="+invalid, 400, 0)
	}
	if err := dbpkg.Default().DeleteTag(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	check(fmt.Sprintf("tag_ids=%d", first), 200, 0)
}
