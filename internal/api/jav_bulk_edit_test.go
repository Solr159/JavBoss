package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"javboss/internal/models"
)

func TestUpdateJavMetadataBatch(t *testing.T) {
	router := gin.New()
	router.PATCH("/jav/items", updateJavMetadataBatch)
	for _, tc := range []struct {
		name, fields    string
		studio, series  bool
		startStandalone bool
		standalone      bool
		movieType       string
	}{
		{"new names", `"studio_name":"Studio","series_name":"Series","is_uncensored":false`, true, true, true, false, "false"},
		{"only type", `"is_uncensored":true`, true, true, false, false, "true"},
		{"no series", `"no_series":true`, true, false, false, true, "true"},
		{"unknown", `"studio_id":0,"series_id":0,"no_series":false,"is_uncensored":null`, false, false, true, false, "null"},
		{"existing IDs", `"studio_id":1,"series_id":1`, true, true, true, false, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database := javEditTestDB(t)
			studio := models.JavStudio{ID: 1, Name: "Existing studio"}
			series := models.JavSeries{ID: 1, Name: "Existing series"}
			for _, row := range []any{&studio, &series} {
				if err := database.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			uncensored := true
			for id := int64(1); id <= 3; id++ {
				work := models.Jav{ID: id, Code: fmt.Sprintf("ABC-%03d", id), Title: "Original", NoSeries: true}
				if id != 3 {
					work.IsUncensored = &uncensored
					if !tc.startStandalone {
						work.StudioID, work.SeriesID, work.NoSeries = &studio.ID, &series.ID, false
					}
				}
				if err := database.Create(&work).Error; err != nil {
					t.Fatal(err)
				}
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/jav/items", strings.NewReader(`{"ids":[1,2,1],`+tc.fields+`}`)))
			if response.Code != http.StatusOK || response.Body.String() != `{"updated":2}` {
				t.Fatalf("%d %s", response.Code, response.Body)
			}
			var works []models.Jav
			if err := database.Find(&works).Error; err != nil {
				t.Fatal(err)
			}
			for _, work := range works {
				if work.Title != "Original" {
					t.Fatal("title changed")
				}
				if work.ID == 3 {
					if work.StudioID != nil || work.SeriesID != nil || !work.NoSeries || work.IsUncensored != nil {
						t.Fatal("unselected item changed")
					}
					continue
				}
				movieType, _ := json.Marshal(work.IsUncensored)
				if (work.StudioID != nil) != tc.studio || (work.SeriesID != nil) != tc.series || work.NoSeries != tc.standalone || string(movieType) != tc.movieType {
					t.Fatalf("unexpected metadata for %d: %+v", work.ID, work)
				}
			}
		})
	}
}

func TestUpdateJavMetadataBatchRollback(t *testing.T) {
	database := javEditTestDB(t)
	works := make([]models.Jav, 500)
	ids := make([]int64, 501)
	for index := range works {
		ids[index] = int64(index + 1)
		works[index] = models.Jav{ID: ids[index], Code: fmt.Sprintf("ABC-%03d", index+1)}
	}
	if err := database.CreateInBatches(&works, 50).Error; err != nil {
		t.Fatal(err)
	}
	ids[500] = 501
	encoded, _ := json.Marshal(ids)
	router := gin.New()
	router.PATCH("/jav/items", updateJavMetadataBatch)
	for _, tc := range []struct{ name, body string }{
		{"missing work in second chunk", `{"ids":` + string(encoded) + `,"studio_name":"Draft","series_name":"Draft","is_uncensored":true}`},
		{"conflict", `{"ids":[1],"studio_name":"Draft","series_id":1,"no_series":true}`},
		{"invalid type", `{"ids":[1],"is_uncensored":"false"}`},
		{"missing studio", `{"ids":[1],"studio_id":999}`},
		{"empty changes", `{"ids":[1]}`},
		{"invalid id", `{"ids":[1,0],"no_series":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/jav/items", strings.NewReader(tc.body)))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("%d %s", response.Code, response.Body)
			}
			var count int64
			if err := database.Model(&models.Jav{}).Where("studio_id IS NOT NULL OR series_id IS NOT NULL OR is_uncensored IS NOT NULL OR no_series").Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("changed works: %d, err: %v", count, err)
			}
			for _, model := range []any{&models.JavStudio{}, &models.JavSeries{}} {
				if err := database.Model(model).Count(&count).Error; err != nil || count != 0 {
					t.Fatalf("unexpected %T rows: %d, err: %v", model, count, err)
				}
			}
		})
	}
}
