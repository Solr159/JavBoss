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

	"github.com/gin-gonic/gin"
	dbpkg "javboss/internal/db"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
)

func TestRandomJavTagCountsMatchListSample(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "random-tags.db"))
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
	dir := models.Directory{Path: "/random-tag-test"}
	if err := database.Create(&dir).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		work := models.Jav{Code: fmt.Sprintf("TEST-%03d", i+1)}
		tag := models.JavTag{Name: fmt.Sprintf("Tag %d", i), IsUser: true}
		video := models.Video{Fingerprint: fmt.Sprintf("random-tag-%d", i)}
		for _, value := range []any{&work, &tag, &video} {
			if err := database.Create(value).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := database.Create(&models.JavTagMap{JavID: work.ID, JavTagID: tag.ID, Provider: int(metadata.ProviderUser)}).Error; err != nil {
			t.Fatal(err)
		}
		location, err := dbpkg.Default().UpsertVideoLocation(context.Background(), video.ID, dir.ID, fmt.Sprintf("work-%d.mp4", i), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := database.Model(location).Update("jav_id", work.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav", searchJav)
	router.GET("/jav/tag-options", listJavTagFilterOptions)
	get := func(path string, status int, body any) {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != status {
			t.Fatalf("%s: status %d: %s", path, response.Code, response.Body.String())
		}
		if body != nil {
			if err := json.Unmarshal(response.Body.Bytes(), body); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, seed := range []int{1, 42, 99} {
		query := fmt.Sprintf("?sort=random&seed=%d&limit=2", seed)
		var list struct {
			Items []models.Jav `json:"items"`
		}
		get("/jav"+query, 200, &list)
		if len(list.Items) != 2 {
			t.Fatalf("sample size: %d", len(list.Items))
		}
		want := map[int64]int64{}
		for _, item := range list.Items {
			for _, tag := range item.Tags {
				want[tag.ID]++
			}
		}
		var tags []dbpkg.JavTagCount
		get("/jav/tag-options"+query, 200, &tags)
		if len(tags) != 4 {
			t.Fatalf("catalog size: %d", len(tags))
		}
		for _, tag := range tags {
			if tag.Count != want[tag.ID] {
				t.Fatalf("seed %d tag %d: got %d want %d", seed, tag.ID, tag.Count, want[tag.ID])
			}
		}
	}
	var tags []dbpkg.JavTagCount
	get("/jav/tag-options?sort=recent&seed=42&limit=1&offset=99", 200, &tags)
	for _, tag := range tags {
		if tag.Count != 1 {
			t.Fatalf("normal counts must ignore sample parameters: %#v", tags)
		}
	}
	for _, seed := range []string{"", "0", "-1", "bad"} {
		get("/jav/tag-options?sort=random&seed="+seed, 400, nil)
	}
}
