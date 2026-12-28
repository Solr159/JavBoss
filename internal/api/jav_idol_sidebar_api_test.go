package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	dbpkg "javboss/internal/db"
	"javboss/internal/models"
)

func TestJavIdolSidebarCompactResponse(t *testing.T) {
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	deps.database = database
	deps.bindDatabase(t)
	t.Cleanup(func() {
		if conn, err := database.DB(); err == nil {
			conn.Close()
		}
	})
	create := func(row any) {
		t.Helper()
		if err := database.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	idol := models.JavIdol{Name: "Sidebar Idol", ChineseName: "中文名"}
	work := models.Jav{Code: "SIDE-001"}
	dir := models.Directory{Path: "/sidebar"}
	video := models.Video{Fingerprint: "sidebar"}
	create(&idol)
	create(&models.JavIdol{Name: "Sidebar Unlinked"})
	create(&work)
	create(&dir)
	create(&video)
	create(&models.JavIdolMap{JavID: work.ID, JavIdolID: idol.ID})
	create(&models.VideoLocation{
		VideoID: video.ID, DirectoryID: dir.ID, JavID: &work.ID,
		RelativePath: "sidebar.mp4", Filename: "sidebar.mp4",
	})
	groupIdol := models.JavIdol{Name: "Group only", ChineseName: "多人作品"}
	groupWork := models.Jav{Code: "GROUP-001"}
	groupVideo := models.Video{Fingerprint: "group-only"}
	create(&groupIdol)
	create(&groupWork)
	create(&groupVideo)
	create(&models.JavIdolMap{JavID: groupWork.ID, JavIdolID: idol.ID})
	create(&models.JavIdolMap{JavID: groupWork.ID, JavIdolID: groupIdol.ID})
	create(&models.VideoLocation{VideoID: groupVideo.ID, DirectoryID: dir.ID, JavID: &groupWork.ID, RelativePath: "group.mp4", Filename: "group.mp4"})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav/idols/sidebar", listJavIdolSidebar)
	for _, tc := range []struct {
		query string
		count int
	}{
		{"", 1}, {"?solo=0", 2}, {"?solo=1&search=Group", 0}, {"?search=Sidebar", 1}, {"?search=Unlinked", 0},
		{"?favorite_group_id=123&search=Sidebar", 0},
	} {
		t.Run(tc.query, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/jav/idols/sidebar"+tc.query, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", response.Code, response.Body.String())
			}
			var body struct {
				Items []map[string]json.RawMessage `json:"items"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Items == nil || len(body.Items) != tc.count {
				t.Fatalf("unexpected response: %s", response.Body.String())
			}
			for _, item := range body.Items {
				if len(item) != 5 {
					t.Fatalf("response includes unnecessary fields: %v", item)
				}
				for _, field := range []string{"id", "name", "chinese_name", "work_count", "search_terms"} {
					if _, ok := item[field]; !ok {
						t.Fatalf("missing field %s", field)
					}
				}
			}
		})
	}
	for _, id := range []string{"0", "-1", "invalid"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/jav/idols/sidebar?favorite_group_id="+id, nil))
		if response.Code != http.StatusBadRequest {
			t.Errorf("favorite_group_id=%s: status = %d, want 400", id, response.Code)
		}
	}
}
