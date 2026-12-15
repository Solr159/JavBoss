package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	dbpkg "javboss/internal/db"
	"javboss/internal/jav/task"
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

func TestRebuildJavStudios(t *testing.T) {
	database := javEditTestDB(t)
	create := func(v any) {
		t.Helper()
		if err := database.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	studios := []models.JavStudio{{Name: "One"}, {Name: "Two"}}
	create(&studios)
	create(&models.JavStudioAlias{JavStudioID: studios[0].ID, Alias: "Alias"})
	series := models.JavSeries{Name: "Series", StudioID: &studios[1].ID}
	create(&series)
	movie := models.Jav{Code: "ABC-123", ReleaseUnix: 1704067200, StudioID: &studios[0].ID, SeriesID: &series.ID}
	create(&movie)
	create(&models.JavScrapeMovieTask{JavID: movie.ID, Code: movie.Code, Status: "partial", Started: 1, Finished: 2,
		Steps: []models.JavScrapeStep{{Name: "cover", Status: "failed", Error: "timeout"}}})
	for _, kind := range []string{"studio", "jav"} {
		group := models.JavFavoriteGroup{Name: kind, EntityType: kind}
		create(&group)
		create(&models.JavFavoriteMap{JavFavoriteGroupID: group.ID, EntityType: kind, EntityID: 1})
	}
	router := gin.New()
	router.POST("/jav/studios/rebuild", rebuildJavStudios)
	post := func(body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/jav/studios/rebuild", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
	}
	check := func(query string, want int) {
		t.Helper()
		var got int
		if err := database.Raw("SELECT COUNT(*) FROM " + query).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: got %d, want %d", query, got, want)
		}
	}
	post("{}", http.StatusBadRequest)
	batch, err := task.Start(t.Context(), 0, "retry", nil)
	if err != nil {
		t.Fatal(err)
	}
	post(`{"confirm":true}`, http.StatusConflict)
	if err := batch.Finish(nil); err != nil {
		t.Fatal(err)
	}
	check("jav_studio", 2)
	if err := database.Exec("CREATE TRIGGER block_reset BEFORE DELETE ON jav_studio BEGIN SELECT RAISE(ABORT, 'blocked'); END").Error; err != nil {
		t.Fatal(err)
	}
	post(`{"confirm":true}`, http.StatusInternalServerError)
	check("jav_studio_alias", 1)
	check("jav WHERE studio_id IS NOT NULL", 1)
	check("jav_series WHERE studio_id IS NOT NULL", 1)
	check("jav_favorite_map", 2)
	if err := database.Exec("DROP TRIGGER block_reset").Error; err != nil {
		t.Fatal(err)
	}
	post(`{"confirm":true}`, http.StatusNoContent)
	check("jav_studio", 0)
	check("jav_scrape_movie_task WHERE status='partial' AND finished=2 AND json_extract(steps, '$[0].error')='timeout'", 1)
	check("jav_studio_alias", 0)
	check("jav WHERE studio_id IS NULL AND series_id IS NOT NULL AND code='ABC-123'", 1)
	check("jav_series WHERE studio_id IS NULL AND name='Series'", 1)
	check("jav_favorite_map WHERE entity_type='studio'", 0)
	check("jav_favorite_map WHERE entity_type='jav'", 1)
	check("jav_favorite_group", 2)
}
