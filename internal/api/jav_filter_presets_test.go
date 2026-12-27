package api

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
)

func TestJavFilterPresets(t *testing.T) {
	deps := newTestDependencies()
	database, err := db.Open(filepath.Join(t.TempDir(), "presets.db"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	deps.database = database
	deps.bindDatabase(t)
	router := gin.New()
	RegisterRoutes(router)
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, "/jav/filter-presets"+path, strings.NewReader(body)))
		if response.Code != status {
			t.Fatalf("%s %s: got %d %s, want %d", method, path, response.Code, response.Body, status)
		}
		return response.Body.Bytes()
	}
	list := func() db.JavFilterPresetList {
		t.Helper()
		var result db.JavFilterPresetList
		if err := json.Unmarshal(request("GET", "", "", 200), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, input := range []string{
		`{}`, `{"name":"A","filters":{}}`, `{"name":"A"}`,
		`{"name":"A","filters":{"favorite_ratings":[3,5]}}`,
		`{"name":"A","filters":{"favorite_ratings":[4.2]}}`,
		`{"name":"A","filters":{"favorite_ratings":[0]}}`,
		`{"name":"A","filters":{"favorite_ratings":[5.5]}}`,
		`{"name":"A","filters":{"tag_ids":[-1]}}`,
		`{"name":"A","filters":{"series_id":-2}}`,
		`{"name":"A","filters":{"actor_counts":[6]}}`,
		`{"name":"A","filters":{"prefix":"!?"}}`,
		`{"name":"A","filters":{"movie_type":"invalid"}}`,
		`{"name":"A","filters":{"search":"x","page":3}}`,
	} {
		request("POST", "", input, 400)
	}
	for _, row := range []any{
		&models.JavIdol{ID: 1, Name: "Idol", ChineseName: "演员"},
		&models.JavTag{ID: 2, Name: "Tag", IsUser: true},
		&models.JavStudio{ID: 3, Name: "Studio"},
		&models.JavSeries{ID: 4, Name: "Series", ZhName: "系列"},
		&models.JavFavoriteGroup{ID: 5, Name: "Group", EntityType: "jav"},
	} {
		if err := database.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	body := `{"name":" A ","filters":{"favorite_ratings":[5,4,4.5,4],"actor_counts":[2,0,2],"tag_ids":[2,2],"idol_ids":[1],"studio_id":3,"series_id":4,"favorite_group_id":5,"prefix":"abc"}}`
	request("POST", "", body, 201)
	request("POST", "", `{"name":"A","filters":{"search":"term"}}`, 201)
	result := list()
	if len(result.Items) != 2 || result.Items[0].Name != "A" || result.Items[1].Name != "A" || result.Items[0].ID == result.Items[1].ID {
		t.Fatalf("same-name presets: %+v", result.Items)
	}
	request("PATCH", "/1", `{"name":"Renamed"}`, 204)
	request("PATCH", "/2", `{"name":"Renamed"}`, 204)
	result = list()
	if len(result.Items) != 2 || result.Items[0].Name != "Renamed" || result.Items[1].Name != "Renamed" {
		t.Fatalf("items: %+v", result.Items)
	}
	filters := result.Items[0].Filters
	if !slices.Equal(filters.FavoriteRatings, []float64{4, 4.5, 5}) || !slices.Equal(filters.ActorCounts, []int64{0, 2}) || !slices.Equal(filters.TagIDs, []int64{2}) || filters.Prefix != "ABC" {
		t.Fatalf("normalized filters: %+v", filters)
	}
	if result.Tags[2].Name != "Tag" || result.Idols[1].ChineseName != "演员" || result.Studios[3].Name != "Studio" || result.Series[4].ZhName != "系列" || result.Groups[5].Name != "Group" {
		t.Fatalf("references: %+v", result)
	}
	if err := database.Delete(&models.JavTag{}, 2).Error; err != nil {
		t.Fatal(err)
	}
	result = list()
	if len(result.Tags) != 0 || len(result.Items[0].Filters.TagIDs) != 1 {
		t.Fatal("lost missing tag reference")
	}
	request("PATCH", "/1", `{"filters":{"studio_id":0,"series_id":-1,"favorite_ratings":[]}}`, 204)
	item := list().Items[0]
	if item.Name != "Renamed" || item.Filters.StudioID == nil || *item.Filters.StudioID != 0 || item.Filters.SeriesID == nil || *item.Filters.SeriesID != -1 || item.Filters.FavoriteRatings == nil || len(item.Filters.FavoriteRatings) != 0 || len(item.Filters.IdolIDs) != 0 {
		t.Fatalf("replacement: %+v", item)
	}
	request("DELETE", "/1", "", 204)
	request("DELETE", "/1", "", 404)
	request("PATCH", "/1", `{"name":"Missing"}`, 404)
	remaining := list().Items
	if len(remaining) != 1 || remaining[0].ID != 2 || remaining[0].Name != "Renamed" || remaining[0].Filters.Search != "term" {
		t.Fatalf("unexpected same-name preset after delete: %+v", remaining)
	}
	request("POST", "", `{"filters":{"search":"first"}}`, 201)
	request("POST", "", `{"name":"  ","filters":{"search":"second"}}`, 201)
	request("PATCH", "/2", `{"name":""}`, 204)
	items := list().Items
	if len(items) != 3 || items[0].Name != "" || items[1].Name != "" || items[2].Name != "" || items[0].Filters.Search != "term" {
		t.Fatalf("unnamed presets: %+v", items)
	}
	// Earlier creation times come first, with IDs breaking ties.
	if err := database.Model(&models.JavFilterPreset{}).Where("id IN ?", []int64{3, 4}).
		UpdateColumn("created_at", items[0].CreatedAt.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	items = list().Items
	if len(items) != 3 || items[0].ID != 3 || items[1].ID != 4 || items[2].ID != 2 {
		t.Fatalf("presets in creation order: %+v", items)
	}
}
