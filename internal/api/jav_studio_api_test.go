package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	dbpkg "javboss/internal/db"
	"javboss/internal/models"
)

func TestStudioMovieTypeFilter(t *testing.T) {
	database := javEditTestDB(t)
	create := func(value any) {
		t.Helper()
		if err := database.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	dir := models.Directory{Path: t.TempDir()}
	create(&dir)
	studios := []models.JavStudio{{Name: "Both"}, {Name: "Censored"}, {Name: "Uncensored"}, {Name: "Unknown"}}
	create(&studios)
	yes, no := true, false
	for i, work := range []struct {
		studio     int
		uncensored *bool
	}{{0, &yes}, {0, &no}, {0, nil}, {1, &no}, {2, &yes}, {3, nil}} {
		code := fmt.Sprintf("TEST-%03d", i)
		movie := models.Jav{Code: code, StudioID: &studios[work.studio].ID, IsUncensored: work.uncensored}
		create(&movie)
		video := models.Video{Fingerprint: code}
		create(&video)
		loc := models.VideoLocation{VideoID: video.ID, DirectoryID: dir.ID, JavID: &movie.ID, RelativePath: code + ".mp4"}
		create(&loc)
		if i == 0 {
			loc.ID = 0
			loc.RelativePath = "copy.mp4"
			create(&loc)
		}
	}
	group := models.JavFavoriteGroup{EntityType: dbpkg.JavFavoriteEntityStudio, Name: "Selected"}
	create(&group)
	create(&models.JavFavoriteMap{JavFavoriteGroupID: group.ID, EntityType: group.EntityType, EntityID: studios[0].ID})
	router := gin.New()
	router.GET("/jav/studios", listJavStudios)
	for _, tc := range []struct {
		query string
		total int
		want  string
	}{
		{"", 4, "Both"},
		{"movie_type=censored&limit=1&offset=1", 2, "Censored"},
		{"movie_type=uncensored&limit=1&offset=1", 2, "Uncensored"},
		{"movie_type=uncensored&search=Unknown", 0, ""},
		{"movie_type=censored&search=Uncensored", 0, ""},
		{fmt.Sprintf("movie_type=uncensored&favorite_group_id=%d", group.ID), 1, "Both"},
		{"movie_type=unknown", -1, ""},
	} {
		t.Run(tc.query, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/jav/studios?"+tc.query, nil))
			if tc.total < 0 {
				if w.Code != 400 {
					t.Fatalf("status %d", w.Code)
				}
				return
			}
			var got struct {
				Items []dbpkg.JavStudioSummary
				Total int
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got.Total != tc.total {
				t.Fatalf("status %d body=%s", w.Code, w.Body)
			}
			if tc.total == 0 {
				if len(got.Items) != 0 {
					t.Fatal(got.Items)
				}
				return
			}
			if len(got.Items) == 0 || got.Items[0].Name != tc.want {
				t.Fatalf("items=%+v", got.Items)
			}
			if item := got.Items[0]; tc.want == "Both" && (item.WorkCount != 3 || item.CensoredCount != 1 || item.UncensoredCount != 1) {
				t.Fatalf("counts=%+v", item)
			}
		})
	}
}
