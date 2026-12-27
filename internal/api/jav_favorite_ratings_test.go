package api

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseJavFavoriteRatings(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  []float64
		valid bool
	}{
		{"", nil, true},
		{"favorite_ratings=5,0.5,3,5", []float64{0.5, 3, 5}, true},
		{"favorite_ratings=4.5", []float64{4.5}, true},
		{"favorite_rating_min=4&favorite_rating_max=5", []float64{4, 4.5, 5}, true},
		{"favorite_ratings=0", nil, false},
		{"favorite_ratings=5.5", nil, false},
		{"favorite_ratings=1,3.1", nil, false},
		{"favorite_ratings=NaN", nil, false},
		{"favorite_ratings=1,", nil, false},
		{"favorite_rating_min=4", nil, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest("GET", "/jav?"+tc.query, nil)
			query, valid := parseJavFilterQuery(ctx)
			if valid != tc.valid || !valid && recorder.Code != 400 {
				t.Fatalf("valid=%v, status=%d", valid, recorder.Code)
			}
			if ratings := query.filters().FavoriteRatings; valid && !slices.Equal(ratings, tc.want) {
				t.Fatalf("ratings=%v, want %v", ratings, tc.want)
			}
		})
	}
}
