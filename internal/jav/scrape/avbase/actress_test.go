package avbase

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"javboss/internal/jav/scrape/metadata"
)

func TestSoloActress(t *testing.T) {
	for _, tc := range []struct {
		name, casts string
		wantID      int
	}{
		{"solo with male actor", `[{"actor":{"name":"A","talent":{"id":42}}},{"actor":{"name":"B","note":"男優"}}]`, 42},
		{"multiple actresses", `[{"actor":{"name":"A","talent":{"id":42}}},{"actor":{"name":"B","talent":{"id":43}}}]`, 0},
		{"missing identity", `[{"actor":{"name":"A"}}]`, 0},
		{"no cast", `[]`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var item work
			if err := json.Unmarshal([]byte(`{"casts":`+tc.casts+`}`), &item); err != nil {
				t.Fatal(err)
			}
			actress, ok := item.soloActress()
			if ok != (tc.wantID != 0) || actress.Talent.ID != tc.wantID {
				t.Fatalf("got %+v, ok=%v", actress, ok)
			}
		})
	}
}

func TestTalentProfile(t *testing.T) {
	var person talent
	if err := json.Unmarshal([]byte(`{"id":42,"primary":{"name":"別名"},"meta":{"basic_info":{
 "birthday":"1996-02-29","height":"165","bust":85,"cup":"D","waist":"59","hip":"86"}}}`), &person); err != nil {
		t.Fatal(err)
	}
	const profileURL = origin + "/talents/A"
	info, err := person.profile(42, profileURL)
	want := metadata.ActressInfo{JapaneseName: "別名", HeightCM: 165, Bust: 85, Waist: 59, Hips: 86, Cup: 4, BirthDate: int(time.Date(1996, 2, 29, 0, 0, 0, 0, time.UTC).Unix()), ProfileURL: profileURL}
	if err != nil || info == nil || *info != want {
		t.Fatalf("got %+v, err=%v", info, err)
	}
	if _, err := person.profile(43, profileURL); !errors.Is(err, metadata.ErrNotFound) {
		t.Fatalf("mismatched talent: %v", err)
	}
}

func TestTalentNameMatch(t *testing.T) {
	var page talentPage
	if err := json.Unmarshal([]byte(`{"talent":{"id":42,"primary":{"name":"本名"},"actors":[{"name":"別名"}]},"talents":[{"id":42}]}`), &page); err != nil {
		t.Fatal(err)
	}
	if !page.matchesName("本名") || !page.matchesName("別名") || page.matchesName("別人") {
		t.Fatal("expected only the primary name and alias to match")
	}
	page.Talents = append(page.Talents, struct{ ID int }{43})
	if page.matchesName("別名") {
		t.Fatal("accepted an ambiguous name")
	}
}
