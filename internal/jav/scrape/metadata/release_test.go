package metadata

import "testing"

func TestProviderAndLocalReleaseDates(t *testing.T) {
	const day = int64(1704067200) // 2024-01-01 UTC
	for _, tc := range []struct {
		name            string
		actual          int64
		expected        []int64
		provider, local bool
	}{
		{"omitted", 0, nil, true, true},
		{"unknown source", 0, []int64{day}, false, false},
		{"unknown target", day, []int64{0}, false, false},
		{"multiple targets", day, []int64{day, day}, false, false},
		{"same day", day + 86399, []int64{day}, true, true},
		{"previous day", day - 1, []int64{day}, true, false},
		{"ten days earlier", day - 10*86400, []int64{day + 86399}, true, false},
		{"ten days later", day + 11*86400 - 1, []int64{day}, true, false},
		{"eleven days earlier", day - 10*86400 - 1, []int64{day}, false, false},
		{"eleven days later", day + 11*86400, []int64{day + 86399}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if MatchesProviderReleaseDate(tc.actual, tc.expected...) != tc.provider || MatchesReleaseDate(tc.actual, tc.expected...) != tc.local {
				t.Fatalf("expected provider=%v local=%v", tc.provider, tc.local)
			}
		})
	}
}

func TestReleaseDateSelection(t *testing.T) {
	const day = int64(1704067200)
	var selection ReleaseDateSelection
	for _, tc := range []struct {
		offset int64
		want   bool
	}{
		{11, false}, {-10, true}, {2, true}, {-2, false}, {5, false}, {0, true}, {1, false},
	} {
		if selection.Consider(day+tc.offset*86400, day) != tc.want {
			t.Fatalf("offset %d: expected replacement=%v", tc.offset, tc.want)
		}
	}
	if !selection.Exact() {
		t.Fatal("missing exact match")
	}
}
