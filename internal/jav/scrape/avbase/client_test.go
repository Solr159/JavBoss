package avbase

import (
	"encoding/json"
	"testing"

	"javboss/internal/jav/scrape/metadata"
)

func TestSelectWork(t *testing.T) {
	for _, tc := range []struct {
		name, rows, want string
		ambiguous        bool
	}{
		{"canonical", `[{"work_id":"ABC-001","prefix":"other"},{"work_id":"ABC-001"}]`, "ABC-001", false},
		{"product", `[{"work_id":"ABC-001"},{"work_id":"ABC-001","prefix":"a","products":[{"product_id":"abc00001"}]}]`, "aABC-001", false},
		{"ambiguous", `[{"work_id":"ABC-001","prefix":"a"},{"work_id":"ABC-001","prefix":"b"}]`, "", true},
		{"partial", `[{"work_id":"ABC-010"},{"work_id":"1ABC-001"}]`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var results []result
			if err := json.Unmarshal([]byte(tc.rows), &results); err != nil {
				t.Fatal(err)
			}
			hit, ambiguous := selectWork(results, "abc1")
			if ambiguous != tc.ambiguous || !ambiguous && hit.Prefix+hit.ID != tc.want {
				t.Fatalf("got %+v, ambiguous=%t", hit, ambiguous)
			}
		})
	}
}

func TestMetadata(t *testing.T) {
	var item work
	err := json.Unmarshal([]byte(`{"work_id":"ABC-001","title":"Title","min_date":"Mon Jan 01 2024 09:00:00 GMT+0900",
 "casts":[{"actor":{"name":"A"}},{"actor":{"name":"B","note":"男優"}}],"genres":[{"name":"Tag"}],
 "products":[{"maker":{"name":"Studio"},"series":{"name":"Series"},"iteminfo":{"volume":"02:03:00"},
 "image_url":"/cover.jpg","sample_image_urls":[{"s":"/s.jpg","l":"/l.jpg"}]}]}`), &item)
	if err != nil {
		t.Fatal(err)
	}
	m := item.movieInfo()
	if m.Provider != metadata.ProviderAVBase || m.Code != "ABC-001" || m.Studio != "Studio" || m.Series != "Series" || m.ReleaseUnix != 1704067200 || m.DurationMin != 123 || m.CoverURL != origin+"/cover.jpg" || len(m.Actors) != 1 || m.Actors[0] != "A" || len(m.Tags) != 1 || len(m.SampleImages) != 1 || m.SampleImages[0].DetailURL != origin+"/l.jpg" {
		t.Fatalf("movie: %+v", m)
	}
}
