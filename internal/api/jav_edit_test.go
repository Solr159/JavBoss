package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	dbpkg "javboss/internal/db"
	"javboss/internal/models"
)

func javEditTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	deps := newTestDependencies()
	database, err := dbpkg.Open(filepath.Join(t.TempDir(), "edit.db"))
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

func TestUpdateJavEditDraft(t *testing.T) {
	database := javEditTestDB(t)
	item := models.Jav{Code: "ABC-001", Title: "Original"}
	idol := models.JavIdol{Name: "Known"}
	tag := models.JavTag{Name: "Existing"}
	custom := models.JavTag{Name: "Personal", IsUser: true}
	for _, row := range []any{&item, &idol, &tag, &custom} {
		if err := database.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	router.PUT("/jav/items/:id", updateJavItem)
	for _, tc := range []struct {
		name   string
		tagID  int64
		status int
	}{
		{"invalid tag rolls back all draft names", custom.ID, http.StatusBadRequest},
		{"mixed selections", tag.ID, http.StatusOK},
		{"repeat save reuses names", tag.ID, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{
				"title":"Updated", "is_uncensored":false,
				"studio_name":"Studio", "series_name":"Series",
				"idol_ids":[%d], "idol_names":["Known","New"],
				"tag_ids":[%d], "tag_names":["Personal","Added","Added"],
				"scraped_tag_ids":[%d], "scraped_tag_names":["Added"]
			}`, idol.ID, custom.ID, tc.tagID)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, fmt.Sprintf("/jav/items/%d", item.ID), strings.NewReader(body)))
			if recorder.Code != tc.status {
				t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
			}
			if tc.status != http.StatusOK {
				for _, draft := range []struct {
					model any
					name  string
				}{
					{&models.JavStudio{}, "Studio"},
					{&models.JavSeries{}, "Series"},
					{&models.JavIdol{}, "New"},
					{&models.JavTag{}, "Added"},
				} {
					var count int64
					if err := database.Model(draft.model).Where("name = ?", draft.name).Count(&count).Error; err != nil || count != 0 {
						t.Fatalf("draft %T count=%d err=%v", draft.model, count, err)
					}
				}
				return
			}
			var result models.Jav
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Code != item.Code || result.Title != "Updated" || result.IsUncensored == nil || *result.IsUncensored ||
				result.Studio == nil || result.Studio.Name != "Studio" || result.Series == nil || result.Series.Name != "Series" ||
				len(result.Idols) != 2 || len(result.Tags) != 4 {
				t.Fatalf("unexpected response: %s", recorder.Body.String())
			}
		})
	}
}

func TestJavEditSeriesOptionsIncludeUnlinkedSeries(t *testing.T) {
	database := javEditTestDB(t)
	rows := []models.JavSeries{
		{Name: "A", ZhName: "第一"},
		{Name: "B", ZhName: "第二"},
	}
	if err := database.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/jav/series/options", listJavSeriesOptions)
	for _, tc := range []struct {
		query string
		total int
	}{
		{"limit=1&offset=1", 2},
		{"search=第二", 1},
	} {
		t.Run(tc.query, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/jav/series/options?"+tc.query, nil))
			var result struct {
				Items []dbpkg.JavSeriesSummary
				Total int
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || result.Total != tc.total || len(result.Items) != 1 || result.Items[0].ID != rows[1].ID || result.Items[0].ZhName != "第二" {
				t.Fatalf("unexpected response: %s", rec.Body.String())
			}
		})
	}
}

func TestUpdateJavMovieType(t *testing.T) {
	database := javEditTestDB(t)
	item := models.Jav{Code: "ABC-002"}
	if err := database.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.PUT("/jav/items/:id", updateJavItem)
	for _, tc := range []struct {
		name, body, want string
	}{
		{"uncensored", `{"is_uncensored":true}`, "true"},
		{"unrelated edit", `{"title":"Another title"}`, "true"},
		{"censored", `{"is_uncensored":false}`, "false"},
		{"unknown", `{"is_uncensored":null}`, "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, fmt.Sprintf("/jav/items/%d", item.ID), strings.NewReader(tc.body)))
			var result map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || string(result["is_uncensored"]) != tc.want {
				t.Fatalf("unexpected response: %s", rec.Body.String())
			}
		})
	}
}

func TestUpdateJavReportsFilterMembershipAfterSave(t *testing.T) {
	db := javEditTestDB(t)
	item := models.Jav{Code: "TEST-100", Title: "Test"}
	dir := models.Directory{Path: "/media"}
	video := models.Video{Fingerprint: "test-filter"}
	for _, row := range []any{&item, &dir, &video} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.VideoLocation{VideoID: video.ID, DirectoryID: dir.ID, JavID: &item.ID, Filename: "test.mp4", RelativePath: "test.mp4"}).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.PUT("/jav/items/:id", updateJavItem)
	for _, tc := range []struct{ query, body, want string }{
		{"series_id=-1", `{"title":"Unknown"}`, "true"},
		{"series_id=0", `{"title":"Unknown"}`, "false"},
		{"series_id=0", `{"no_series":true,"series_id":0}`, "true"},
		{"series_id=-1", `{"title":"Standalone"}`, "false"},
		{"series_id=0", `{"title":"Still standalone"}`, "true"},
		{"series_id=0", `{"series_name":"New series"}`, "false"},
		{"series_id=0", `{"no_series":true}`, "true"},
		{"series_id=0", `{"series_id":1}`, "false"},
		{"series_id=-1", `{"title":"Linked"}`, "false"},
		{"series_id=1", `{"title":"Linked"}`, "true"},
		{"series_id=0", `{"no_series":true}`, "true"},
		{"series_id=0", `{"no_series":false,"series_id":0}`, "false"},
		{"movie_type=unknown", `{"is_uncensored":false}`, "false"},
		{"movie_type=censored&search=New", `{"title":"New"}`, "true"},
		{"search=New", `{"title":"Changed"}`, "false"},
		{"", `{"title":"Original"}`, ""},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, fmt.Sprintf("/jav/items/%d?%s", item.ID, tc.query), strings.NewReader(tc.body)))
		var result map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != 200 || string(result["matches_filter"]) != tc.want || result["id"] == nil {
			t.Fatalf("%s: %s, err=%v", tc.query, rec.Body.String(), err)
		}
	}
}
