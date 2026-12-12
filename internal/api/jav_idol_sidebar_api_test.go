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
	if err := database.Create(&models.JavIdol{Name: "Sidebar Idol", ChineseName: "中文名"}).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/jav/idols/sidebar", listJavIdolSidebar)
	for _, tc := range []struct {
		query string
		count int
	}{
		{"", 1}, {"?search=Sidebar", 1}, {"?search=missing", 0},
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
