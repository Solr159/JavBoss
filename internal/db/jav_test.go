package db

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"

	"gorm.io/gorm"
)

func TestGetJavCoverMetadata(t *testing.T) {
	gdb := openTestDB(newTestDependencies(), t)
	store := NewStore(gdb)
	yes, no := true, false
	for _, item := range []metadata.JavInfo{
		{Code: "IPX-633", IsUncensored: &no, ReleaseUnix: 1704067200},
		{Code: "n0646", IsUncensored: &yes},
		{Code: "GANA-1688", ReleaseUnix: 1522713600},
	} {
		if _, err := store.SaveJavInfo(t.Context(), &item); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		code        string
		want        *bool
		releaseUnix int64
	}{
		{"ipx-633", &no, 1704067200},
		{"N0646", &yes, 0},
		{" n0646 ", &yes, 0},
		{"gana-1688", nil, 1522713600},
		{"unknown-001", nil, 0},
	} {
		got, releaseUnix, err := store.GetJavCoverMetadata(t.Context(), tc.code)
		if err != nil || !reflect.DeepEqual(got, tc.want) || releaseUnix != tc.releaseUnix {
			t.Fatalf("code=%s got=(%v, %d) err=%v want=(%v, %d)", tc.code, got, releaseUnix, err, tc.want, tc.releaseUnix)
		}
	}
}

func TestSaveJavInfoNormalizesCodeBeforeLookup(t *testing.T) {
	store := NewStore(openTestDB(newTestDependencies(), t))
	for _, tc := range []struct{ input, want string }{
		{" n0646 ", "N0646"},
		{"hEyZo-0945", "HEYZO-0945"},
		{"fc2_ppv_0012345", "FC2_PPV_0012345"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			first, err := store.SaveJavInfo(t.Context(), &metadata.JavInfo{Code: tc.input, Provider: metadata.ProviderJavBus})
			if err != nil || first == nil || first.Code != tc.want {
				t.Fatalf("initial save = %+v, err = %v", first, err)
			}
			second, err := store.SaveJavInfo(t.Context(), &metadata.JavInfo{Code: strings.ToLower(tc.want), Title: "Updated", Provider: metadata.ProviderAvsox})
			if err != nil || second == nil || second.ID != first.ID || second.Code != tc.want {
				t.Fatalf("second save = %+v, err = %v, want ID %d", second, err, first.ID)
			}
			got, err := store.GetJavByCode(t.Context(), tc.input)
			if err != nil || got == nil || got.ID != first.ID || got.Code != tc.want || got.Title != "Updated" {
				t.Fatalf("lookup = %+v, err = %v", got, err)
			}
		})
	}
}

func TestJavCoverMetadataUsesCodeIndex(t *testing.T) {
	gdb := openTestDB(newTestDependencies(), t)
	var id, parent, unused int
	var detail string
	err := gdb.Raw(`EXPLAIN QUERY PLAN SELECT is_uncensored, release_unix FROM jav
		WHERE code = ? LIMIT 1`, "IPX-633").Row().Scan(&id, &parent, &unused, &detail)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail, "SEARCH") || !strings.Contains(detail, "idx_jav_code (code=?)") {
		t.Fatalf("expected indexed cover lookup, got %s", detail)
	}
}

func TestListJavsForDirectoryProcessingLoadsMetadataAndLocations(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/media/processing"}
	studio := models.JavStudio{Name: "Processing Studio"}
	series := models.JavSeries{Name: "Processing Series"}
	idol := models.JavIdol{Name: "Processing Idol"}
	tag := models.JavTag{Name: "Processing Tag", IsUser: true}
	for name, value := range map[string]any{
		"directory": &dir,
		"studio":    &studio,
		"series":    &series,
		"idol":      &idol,
		"tag":       &tag,
	} {
		if err := gdb.Create(value).Error; err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	javRec := models.Jav{
		Code:        "IPX-001",
		Title:       "Processing Title",
		StudioID:    &studio.ID,
		SeriesID:    &series.ID,
		ReleaseUnix: now.Unix(),
		DurationMin: 123,
		FetchedAt:   now,
	}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create JAV: %v", err)
	}
	if err := gdb.Create(&models.JavIdolMap{JavID: javRec.ID, JavIdolID: idol.ID}).Error; err != nil {
		t.Fatalf("create idol map: %v", err)
	}
	if err := gdb.Create(&models.JavTagMap{
		JavID: javRec.ID, JavTagID: tag.ID, Provider: int(metadata.ProviderUser), CreatedAt: now,
	}).Error; err != nil {
		t.Fatalf("create tag map: %v", err)
	}
	video := models.Video{Fingerprint: "directory-processing-video"}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	location, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "incoming/original.mp4", now)
	if err != nil {
		t.Fatalf("create location: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).
		Where("id = ?", location.ID).
		Update("jav_id", javRec.ID).Error; err != nil {
		t.Fatalf("link location to JAV: %v", err)
	}

	items, err := deps.store.ListJavsForDirectoryProcessing(ctx, dir.ID)
	if err != nil {
		t.Fatalf("list JAVs for directory processing: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("item count = %d, want 1", len(items))
	}
	item := items[0]
	if item.Code != javRec.Code || item.Studio == nil || item.Studio.Name != studio.Name ||
		item.Series == nil || item.Series.Name != series.Name {
		t.Fatalf("metadata not loaded: %+v", item)
	}
	if len(item.Idols) != 1 || item.Idols[0].Name != idol.Name {
		t.Fatalf("idols = %+v, want %q", item.Idols, idol.Name)
	}
	if len(item.Tags) != 1 || item.Tags[0].Name != tag.Name {
		t.Fatalf("tags = %+v, want %q", item.Tags, tag.Name)
	}
	if len(item.Videos) != 1 || item.Videos[0].Path != "incoming/original.mp4" {
		t.Fatalf("videos = %+v, want processing location", item.Videos)
	}
}

func TestListJavFilterOptionsUsesCurrentFilterIntersection(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	directory := models.Directory{Path: "/media/filter-options"}
	studios := []models.JavStudio{{Name: "Facet Studio A"}, {Name: "Facet Studio B"}}
	series := []models.JavSeries{{Name: "Facet Series A"}, {Name: "Facet Series B"}}
	idols := []models.JavIdol{{Name: "Facet Idol A"}, {Name: "Facet Idol B"}, {Name: "Facet Idol C"}}
	tags := []models.JavTag{
		{Name: "Facet Tag One", IsUser: true},
		{Name: "Facet Tag Two", IsUser: true},
		{Name: "Facet Tag Three", IsUser: true},
	}
	for name, value := range map[string]any{
		"directory": &directory,
		"studios":   &studios,
		"series":    &series,
		"idols":     &idols,
		"tags":      &tags,
	} {
		if err := gdb.Create(value).Error; err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	javs := []models.Jav{
		{Code: "AAA-001", Title: "First", StudioID: &studios[0].ID, SeriesID: &series[0].ID},
		{Code: "AAA-002", Title: "Second", StudioID: &studios[0].ID, SeriesID: &series[1].ID},
		{Code: "BBB-001", Title: "Third", StudioID: &studios[1].ID, SeriesID: &series[0].ID},
		{Code: "CCC-001", Title: "Fourth", NoSeries: true},
	}
	if err := gdb.Create(&javs).Error; err != nil {
		t.Fatalf("create JAVs: %v", err)
	}

	idolAssignments := [][]int{{0}, {0, 1}, {1}, {0, 2}}
	tagAssignments := [][]int{{0, 1}, {0, 2}, {1}, {0, 1}}
	for index := range javs {
		for _, idolIndex := range idolAssignments[index] {
			if err := gdb.Create(&models.JavIdolMap{JavID: javs[index].ID, JavIdolID: idols[idolIndex].ID}).Error; err != nil {
				t.Fatalf("create idol map: %v", err)
			}
		}
		for _, tagIndex := range tagAssignments[index] {
			if err := gdb.Create(&models.JavTagMap{JavID: javs[index].ID, JavTagID: tags[tagIndex].ID, Provider: int(metadata.ProviderUser), CreatedAt: now}).Error; err != nil {
				t.Fatalf("create tag map: %v", err)
			}
		}
		video := models.Video{Fingerprint: fmt.Sprintf("filter-option-video-%d", index)}
		if err := gdb.Create(&video).Error; err != nil {
			t.Fatalf("create video: %v", err)
		}
		location, err := deps.store.UpsertVideoLocation(ctx, video.ID, directory.ID, fmt.Sprintf("work-%d.mp4", index), now)
		if err != nil {
			t.Fatalf("create location: %v", err)
		}
		if err := gdb.Model(&models.VideoLocation{}).Where("id = ?", location.ID).Update("jav_id", javs[index].ID).Error; err != nil {
			t.Fatalf("link location: %v", err)
		}
	}

	options, err := deps.store.ListJavFilterOptions(
		ctx,
		[]int64{idols[0].ID},
		[]int64{tags[0].ID},
		"",
		"",
		[]int64{directory.ID},
		JavSearchFilters{StudioID: -1},
		JavFilterOptionSearches{},
		120,
	)
	if err != nil {
		t.Fatalf("ListJavFilterOptions: %v", err)
	}
	if options.NoSeriesCount != 1 {
		t.Fatalf("no series count = %d, want 1", options.NoSeriesCount)
	}
	if options.Total != 3 || options.SoloCount != 1 {
		t.Fatalf("counts = total %d solo %d, want 3 and 1", options.Total, options.SoloCount)
	}

	idolCounts := make(map[string]int64)
	for _, item := range options.Idols {
		idolCounts[item.Name] = item.WorkCount
	}
	if idolCounts[idols[0].Name] != 3 || idolCounts[idols[1].Name] != 1 || idolCounts[idols[2].Name] != 1 {
		t.Fatalf("idol counts = %#v", idolCounts)
	}
	tagCounts := make(map[string]int64)
	for _, item := range options.Tags {
		tagCounts[item.Name] = item.Count
	}
	if tagCounts[tags[0].Name] != 3 || tagCounts[tags[1].Name] != 2 || tagCounts[tags[2].Name] != 1 {
		t.Fatalf("tag counts = %#v", tagCounts)
	}
	studioCounts := make(map[string]int64)
	for _, item := range options.Studios {
		studioCounts[item.Name] = item.WorkCount
	}
	if studioCounts[studios[0].Name] != 2 || studioCounts[""] != 1 {
		t.Fatalf("studio counts = %#v", studioCounts)
	}
	seriesCounts := make(map[string]int64)
	for _, item := range options.Series {
		seriesCounts[item.Name] = item.WorkCount
	}
	if seriesCounts[series[0].Name] != 1 || seriesCounts[series[1].Name] != 1 {
		t.Fatalf("series counts = %#v", seriesCounts)
	}
	prefixCounts := make(map[string]int64)
	for _, item := range options.Prefixes {
		prefixCounts[item.Prefix] = item.WorkCount
	}
	if prefixCounts["AAA"] != 2 || prefixCounts["CCC"] != 1 {
		t.Fatalf("prefix counts = %#v", prefixCounts)
	}

	searched, err := deps.store.ListJavFilterOptions(
		ctx,
		[]int64{idols[0].ID},
		[]int64{tags[0].ID},
		"",
		"",
		[]int64{directory.ID},
		JavSearchFilters{StudioID: -1},
		JavFilterOptionSearches{
			Prefix: "CCC",
			Idol:   "Idol B",
			Tag:    "Tag Three",
			Studio: "Studio A",
			Series: "Series B",
		},
		120,
	)
	if err != nil {
		t.Fatalf("ListJavFilterOptions with searches: %v", err)
	}
	if len(searched.Prefixes) != 1 || searched.Prefixes[0].Prefix != "CCC" ||
		len(searched.Idols) != 1 || searched.Idols[0].Name != idols[1].Name ||
		len(searched.Tags) != 1 || searched.Tags[0].Name != tags[2].Name ||
		len(searched.Studios) != 1 || searched.Studios[0].Name != studios[0].Name ||
		len(searched.Series) != 1 || searched.Series[0].Name != series[1].Name {
		t.Fatalf("searched options = %#v", searched)
	}

	for _, test := range []struct {
		name            string
		filters         JavSearchFilters
		total, noSeries int64
		studioCount     int
	}{
		{"replace either selection", JavSearchFilters{StudioID: studios[0].ID, SeriesID: series[0].ID}, 1, 0, 2},
		{"replace no series", JavSearchFilters{StudioID: -1, NoSeries: true}, 1, 1, 1},
		{"replace unknown series", JavSearchFilters{StudioID: -1, SeriesID: UnknownSeriesID}, 0, 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			options, err := deps.store.ListJavFilterOptions(ctx, nil, nil, "", "", nil, test.filters, JavFilterOptionSearches{}, 120)
			if err != nil {
				t.Fatal(err)
			}
			if options.Total != test.total || options.NoSeriesCount != test.noSeries ||
				len(options.Studios) != test.studioCount || len(options.Series) != 2 {
				t.Fatalf("replacement options = %#v", options)
			}
			if test.filters.StudioID == studios[0].ID {
				for _, item := range options.Studios {
					if item.WorkCount != 1 {
						t.Fatalf("studio count ignores selected series: %#v", item)
					}
				}
				for _, item := range options.Series {
					if item.WorkCount != 1 {
						t.Fatalf("series count ignores selected studio: %#v", item)
					}
				}
			}
		})
	}

	t.Run("replace code prefix while keeping series", func(t *testing.T) {
		filters := JavSearchFilters{StudioID: -1, SeriesID: series[0].ID}
		options, err := deps.store.ListJavFilterOptions(ctx, nil, nil, "", "AAA", nil, filters, JavFilterOptionSearches{}, 120)
		if err != nil {
			t.Fatal(err)
		}
		if options.Total != 1 || len(options.Studios) != 1 || options.Studios[0].Name != studios[0].Name ||
			len(options.Prefixes) != 2 || options.Prefixes[0].Prefix != "AAA" || options.Prefixes[1].Prefix != "BBB" ||
			options.Prefixes[0].WorkCount != 1 || options.Prefixes[1].WorkCount != 1 {
			t.Fatalf("replacement prefix options = %#v", options)
		}
	})

	// The topbar picker must retain the complete tag catalogue, including tags
	// absent from the current result set and more than the facet API's 500 cap.
	emptyTags := make([]models.JavTag, 510)
	for i := range emptyTags {
		emptyTags[i] = models.JavTag{Name: fmt.Sprintf("Empty tag %03d", i), IsUser: true}
	}
	if err := gdb.Create(&emptyTags).Error; err != nil {
		t.Fatal(err)
	}
	scraped := models.JavTag{Name: "Visible scraped"}
	hidden := models.JavTag{Name: "Hidden provider"}
	for _, tag := range []*models.JavTag{&scraped, &hidden} {
		if err := gdb.Create(tag).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, relation := range []models.JavTagMap{
		{JavID: javs[0].ID, JavTagID: scraped.ID, Provider: int(metadata.ProviderJavBus)},
		{JavID: javs[0].ID, JavTagID: scraped.ID, Provider: int(metadata.ProviderManualScrape)},
		{JavID: javs[0].ID, JavTagID: hidden.ID, Provider: int(metadata.ProviderJavDatabase)},
	} {
		if err := gdb.Create(&relation).Error; err != nil {
			t.Fatal(err)
		}
	}
	// A second file for the same work must not inflate counts.
	duplicate, err := deps.store.UpsertVideoLocation(ctx, 1, directory.ID, "duplicate.mp4", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(duplicate).Update("jav_id", javs[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		idols, tags    []int64
		search, prefix string
		filters        JavSearchFilters
		want           []int64
	}{
		{name: "all", filters: JavSearchFilters{StudioID: -1}, want: []int64{3, 3, 1, 1}},
		{name: "tag intersection", tags: []int64{tags[0].ID, tags[1].ID}, filters: JavSearchFilters{StudioID: -1}, want: []int64{2, 2, 0, 1}},
		{name: "idols and tags", idols: []int64{idols[0].ID, idols[1].ID}, tags: []int64{tags[0].ID}, filters: JavSearchFilters{StudioID: -1}, want: []int64{1, 0, 1, 0}},
		{name: "search", search: " First ", filters: JavSearchFilters{StudioID: -1}, want: []int64{1, 1, 0, 1}},
		{name: "prefix", prefix: " aaa ", filters: JavSearchFilters{StudioID: -1}, want: []int64{2, 1, 1, 1}},
		{name: "studio and series", filters: JavSearchFilters{StudioID: studios[0].ID, SeriesID: series[0].ID}, want: []int64{1, 1, 0, 1}},
		{name: "confirmed no series", filters: JavSearchFilters{StudioID: -1, NoSeries: true}, want: []int64{1, 1, 0, 0}},
		{name: "unknown studio", filters: JavSearchFilters{StudioID: 0}, want: []int64{1, 1, 0, 0}},
		{name: "solo", filters: JavSearchFilters{StudioID: -1, SoloOnly: true}, want: []int64{1, 2, 0, 1}},
		{name: "actor counts", filters: JavSearchFilters{StudioID: -1, ActorCounts: []int64{2}}, want: []int64{2, 1, 1, 0}},
		{name: "empty result", search: "no matches", filters: JavSearchFilters{StudioID: -1}, want: []int64{0, 0, 0, 0}},
	} {
		t.Run("tag picker "+tc.name, func(t *testing.T) {
			got, err := deps.store.ListJavTagFilterOptions(ctx, tc.idols, tc.tags, tc.search, tc.prefix, tc.filters, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(emptyTags)+len(tags)+1 {
				t.Fatalf("tag count = %d", len(got))
			}
			counts := map[int64]int64{}
			for _, tag := range got {
				counts[tag.ID] = tag.Count
			}
			for index, id := range []int64{tags[0].ID, tags[1].ID, tags[2].ID, scraped.ID} {
				if counts[id] != tc.want[index] {
					t.Errorf("tag %d count = %d, want %d", id, counts[id], tc.want[index])
				}
			}
			for _, tag := range emptyTags {
				if counts[tag.ID] != 0 {
					t.Errorf("empty tag count = %d", counts[tag.ID])
				}
			}
			if _, exists := counts[hidden.ID]; exists {
				t.Error("hidden provider tag included")
			}
		})
	}
	// Compare facet counts against actual list results, including a second file
	// and multiple providers for a single work. Both must still count once.
	for _, seed := range []int64{1, 42, 99} {
		for _, selected := range [][]int64{nil, {tags[0].ID}, {tags[0].ID, tags[1].ID}} {
			for _, limit := range []int{1, 2, 10} {
				filters := JavSearchFilters{StudioID: -1}
				items, _, err := deps.store.SearchJavWithPrefixFilters(ctx, nil, selected, "", "", "random", limit, 0, &seed, nil, filters)
				if err != nil {
					t.Fatal(err)
				}
				want := map[int64]int64{}
				for _, item := range items {
					seen := map[int64]bool{}
					for _, tag := range item.Tags {
						if !seen[tag.ID] {
							want[tag.ID]++
							seen[tag.ID] = true
						}
					}
				}
				options, err := deps.store.ListJavTagFilterOptions(ctx, nil, selected, "", "", filters, &seed, limit)
				if err != nil {
					t.Fatal(err)
				}
				if len(options) != len(emptyTags)+len(tags)+1 {
					t.Fatalf("random catalog lost zero-count tags")
				}
				for _, tag := range options {
					if tag.Count != want[tag.ID] {
						t.Fatalf("seed %d limit %d selected %v tag %d: got %d want %d", seed, limit, selected, tag.ID, tag.Count, want[tag.ID])
					}
				}
			}
		}
	}

}

func TestListJavCodesForDirectoryOnlyReturnsVisibleDistinctCodes(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	directories := []models.Directory{{Path: "/media/one"}, {Path: "/media/two"}}
	javRecords := []models.Jav{
		{Code: "AAA-001", Title: "First"},
		{Code: "BBB-002", Title: "Hidden"},
		{Code: "CCC-003", Title: "Other directory"},
	}
	videos := []models.Video{
		{Fingerprint: "cover-sweep-one"},
		{Fingerprint: "cover-sweep-duplicate"},
		{Fingerprint: "cover-sweep-hidden"},
		{Fingerprint: "cover-sweep-other"},
	}
	for name, value := range map[string]any{
		"directories": &directories,
		"jav records": &javRecords,
		"videos":      &videos,
	} {
		if err := gdb.Create(value).Error; err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	locations := make([]*models.VideoLocation, 0, len(videos))
	for i, input := range []struct {
		directoryID int64
		path        string
	}{
		{directories[0].ID, "one.mp4"},
		{directories[0].ID, "duplicate.mp4"},
		{directories[0].ID, "hidden.mp4"},
		{directories[1].ID, "other.mp4"},
	} {
		location, err := deps.store.UpsertVideoLocation(ctx, videos[i].ID, input.directoryID, input.path, now)
		if err != nil {
			t.Fatalf("create location %q: %v", input.path, err)
		}
		locations = append(locations, location)
	}
	for locationID, javID := range map[int64]int64{
		locations[0].ID: javRecords[0].ID,
		locations[1].ID: javRecords[0].ID,
		locations[2].ID: javRecords[1].ID,
		locations[3].ID: javRecords[2].ID,
	} {
		if err := gdb.Model(&models.VideoLocation{}).
			Where("id = ?", locationID).
			Update("jav_id", javID).Error; err != nil {
			t.Fatalf("link location %d: %v", locationID, err)
		}
	}
	if err := gdb.Model(&models.VideoLocation{}).
		Where("id = ?", locations[2].ID).
		Delete(&models.VideoLocation{}).Error; err != nil {
		t.Fatalf("hide location: %v", err)
	}

	got, err := deps.store.ListJavCodesForDirectory(ctx, directories[0].ID)
	if err != nil {
		t.Fatalf("list directory JAV codes: %v", err)
	}
	want := []string{"AAA-001"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("directory JAV codes = %#v, want %#v", got, want)
	}
}

func TestAttachJavIdolAliasesBeyondSQLiteVariableLimit(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	// Exceed SQLite's 32,766 bind parameters without inserting thousands of rows.
	items := make([]JavIdolSummary, 32767)
	for index := range items {
		items[index].ID = int64(len(items) - index)
	}
	first, last := &items[0], &items[len(items)-1]
	if err := database.Create(&[]models.JavIdol{
		{ID: first.ID, Name: "First"}, {ID: last.ID, Name: "Last"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Create(&[]models.JavIdolAlias{
		{JavIdolID: first.ID, Alias: "Zulu"},
		{JavIdolID: last.ID, Alias: "Bravo"},
		{JavIdolID: first.ID, Alias: "Alpha"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := deps.store.attachJavIdolAliases(t.Context(), items); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Aliases, []string{"Alpha", "Zulu"}) || !reflect.DeepEqual(last.Aliases, []string{"Bravo"}) {
		t.Fatalf("unexpected aliases: first=%v last=%v", first.Aliases, last.Aliases)
	}
}

func TestListJavIdolsIncludesGroupAndNoWorks(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	soloIdol := models.JavIdol{
		Name: "Solo Idol", RomanName: "Solo", BirthDate: &now,
		HeightCM: new(int), Bust: new(int), Waist: new(int), Hips: new(int), Cup: new(int),
	}
	groupOnlyIdol := models.JavIdol{Name: "Group Only Idol"}
	if err := db.Create(&soloIdol).Error; err != nil {
		t.Fatalf("create solo idol: %v", err)
	}
	if err := db.Create(&groupOnlyIdol).Error; err != nil {
		t.Fatalf("create group idol: %v", err)
	}

	soloJav := models.Jav{Code: "AAA-001", Title: "Solo Work", FetchedAt: now}
	groupJav := models.Jav{Code: "BBB-001", Title: "Group Work", FetchedAt: now}
	unavailableSoloJav := models.Jav{Code: "CCC-001", Title: "Unavailable Solo Work", FetchedAt: now}
	if err := db.Create(&soloJav).Error; err != nil {
		t.Fatalf("create solo jav: %v", err)
	}
	if err := db.Create(&groupJav).Error; err != nil {
		t.Fatalf("create group jav: %v", err)
	}
	if err := db.Create(&unavailableSoloJav).Error; err != nil {
		t.Fatalf("create unavailable solo jav: %v", err)
	}

	maps := []models.JavIdolMap{
		{JavID: soloJav.ID, JavIdolID: soloIdol.ID},
		{JavID: groupJav.ID, JavIdolID: soloIdol.ID},
		{JavID: groupJav.ID, JavIdolID: groupOnlyIdol.ID},
		{JavID: unavailableSoloJav.ID, JavIdolID: groupOnlyIdol.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	videos := []models.Video{
		{
			DirectoryID: dir.ID,
			Path:        "solo.mp4",
			Filename:    "solo.mp4",
			Fingerprint: "fp-solo",
			JavID:       int64Ptr(soloJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "group.mp4",
			Filename:    "group.mp4",
			Fingerprint: "fp-group",
			JavID:       int64Ptr(groupJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "unavailable.mp4",
			Filename:    "unavailable.mp4",
			Fingerprint: "fp-unavailable",
			JavID:       int64Ptr(unavailableSoloJav.ID),
			ModifiedAt:  now,
		},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)
	if err := db.Model(&models.VideoLocation{}).
		Where("video_id = ?", videos[2].ID).
		Delete(&models.VideoLocation{}).Error; err != nil {
		t.Fatalf("mark unavailable video location deleted: %v", err)
	}

	noWork := models.JavIdol{Name: "No Work Idol"}
	if err := db.Create(&noWork).Error; err != nil {
		t.Fatal(err)
	}
	items, total, err := deps.store.ListJavIdols(ctx, "", "", 20, 0, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertJavIdolSummaries(t, items, total, []string{soloIdol.Name, groupOnlyIdol.Name, noWork.Name})
	if items[1].WorkCount != 1 || items[2].WorkCount != 0 || items[1].CoverCode != "" || items[2].CoverCode != "" {
		t.Fatalf("unexpected summaries: %+v", items)
	}
	if items[0].ID != soloIdol.ID {
		t.Fatalf("unexpected idol id: got %d want %d", items[0].ID, soloIdol.ID)
	}
	if items[0].WorkCount != 2 {
		t.Fatalf("unexpected work count: got %d want 2", items[0].WorkCount)
	}
	if items[0].CoverCode != soloJav.Code {
		t.Fatalf("unexpected cover code: got %q want %q", items[0].CoverCode, soloJav.Code)
	}
	solo, total, err := deps.store.ListJavIdols(ctx, "", "", 20, 0, nil, 0, JavIdolFilters{SoloOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	assertJavIdolSummaries(t, solo, total, []string{soloIdol.Name})
	profiles, err := deps.store.ListIdolsMissingProfile(ctx)
	if err != nil || len(profiles) != 2 || profiles[0].ID != soloIdol.ID || profiles[0].CoverCode != soloJav.Code || profiles[1].ID != groupOnlyIdol.ID || profiles[1].CoverCode != "" {
		t.Fatalf("profile queue: %+v err=%v", profiles, err)
	}
	profile := profiles[0]
	if profile.ChineseName != "" || profile.RomanName != soloIdol.RomanName || profile.BirthDate == nil ||
		profile.HeightCM == nil || profile.Bust == nil || profile.Waist == nil || profile.Hips == nil || profile.Cup == nil {
		t.Fatalf("expected only Chinese name missing in profile queue: %+v", profile)
	}
	page, total, err := deps.store.ListJavIdols(ctx, "Idol", "work", 1, 2, nil, 0)
	if err != nil || total != 3 || len(page) != 1 || page[0].ID != noWork.ID {
		t.Fatalf("last page: %+v total=%d err=%v", page, total, err)
	}
}

func TestListJavIdolOptionsIncludesIdolsWithoutWorks(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	idols := []models.JavIdol{
		{Name: "Has Work Idol"},
		{Name: "No Work Idol"},
	}
	if err := db.Create(&idols).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	directory := models.Directory{Path: "/media/idol-options"}
	if err := db.Create(&directory).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	javRec := models.Jav{Code: "IDOL-OPTION-001"}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create JAV: %v", err)
	}
	if err := db.Create(&models.JavIdolMap{JavID: javRec.ID, JavIdolID: idols[0].ID}).Error; err != nil {
		t.Fatalf("create idol map: %v", err)
	}
	video := models.Video{
		Fingerprint: "idol-option-work",
		DirectoryID: directory.ID,
		Path:        "idol-option-work.mp4",
		JavID:       &javRec.ID,
	}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)

	items, total, err := deps.store.ListJavIdolOptions(ctx, "", 20, 0, []int64{directory.ID})
	if err != nil {
		t.Fatalf("ListJavIdolOptions: %v", err)
	}

	assertJavIdolSummaries(t, items, total, []string{"Has Work Idol", "No Work Idol"})
	if items[0].WorkCount != 1 || items[1].WorkCount != 0 {
		t.Fatalf("work counts = %d, %d, want 1, 0", items[0].WorkCount, items[1].WorkCount)
	}
}

func TestListJavPrefixesAndSearchByPrefix(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	censored := false
	uncensored := true

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	studioA := models.JavStudio{Name: "Studio A"}
	studioB := models.JavStudio{Name: "Studio B"}
	if err := db.Create(&[]models.JavStudio{studioA, studioB}).Error; err != nil {
		t.Fatalf("create studios: %v", err)
	}
	var studios []models.JavStudio
	if err := db.Order("name").Find(&studios).Error; err != nil {
		t.Fatalf("load studios: %v", err)
	}
	studioA = studios[0]
	studioB = studios[1]

	javs := []models.Jav{
		{Code: "PFX-001", Title: "Prefix One", StudioID: int64Ptr(studioA.ID), IsUncensored: &censored, FetchedAt: now},
		{Code: "PFX-002", Title: "Prefix Two", StudioID: int64Ptr(studioA.ID), IsUncensored: &censored, FetchedAt: now},
		{Code: "ALT-001", Title: "Other Prefix", StudioID: int64Ptr(studioB.ID), IsUncensored: &uncensored, FetchedAt: now},
		{Code: "PFX003", Title: "No Hyphen", StudioID: int64Ptr(studioA.ID), IsUncensored: &censored, FetchedAt: now},
		{Code: "PFX-004", Title: "Hidden Prefix", StudioID: int64Ptr(studioA.ID), IsUncensored: &censored, FetchedAt: now},
		{Code: "PFX_005", Title: "Underscore Prefix", StudioID: int64Ptr(studioA.ID), IsUncensored: &censored, FetchedAt: now},
		{Code: "PFX-006", Title: "Unknown Studio", IsUncensored: &censored, FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "pfx-001.mp4", Filename: "pfx-001.mp4", Fingerprint: "fp-pfx-001", JavID: int64Ptr(javs[0].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "pfx-002.mp4", Filename: "pfx-002.mp4", Fingerprint: "fp-pfx-002", JavID: int64Ptr(javs[1].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "alt-001.mp4", Filename: "alt-001.mp4", Fingerprint: "fp-alt-001", JavID: int64Ptr(javs[2].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "pfx003.mp4", Filename: "pfx003.mp4", Fingerprint: "fp-pfx003", JavID: int64Ptr(javs[3].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "pfx-004.mp4", Filename: "pfx-004.mp4", Fingerprint: "fp-pfx-004", JavID: int64Ptr(javs[4].ID), ModifiedAt: now, Hidden: true},
		{DirectoryID: dir.ID, Path: "pfx_005.mp4", Filename: "pfx_005.mp4", Fingerprint: "fp-pfx-005", JavID: int64Ptr(javs[5].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "pfx-006.mp4", Filename: "pfx-006.mp4", Fingerprint: "fp-pfx-006", JavID: int64Ptr(javs[6].ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	prefixes, err := deps.store.ListJavPrefixes(ctx, nil)
	if err != nil {
		t.Fatalf("ListJavPrefixes: %v", err)
	}
	if len(prefixes) != 3 {
		t.Fatalf("unexpected prefix count: got %d want 3: %#v", len(prefixes), prefixes)
	}
	if prefixes[0].Prefix != "PFX" || prefixes[0].StudioName != "Studio A" || prefixes[0].WorkCount != 3 {
		t.Fatalf("unexpected first prefix: %#v", prefixes[0])
	}
	if prefixes[0].IsUncensored == nil || *prefixes[0].IsUncensored {
		t.Fatalf("unexpected first prefix censor status: %#v", prefixes[0].IsUncensored)
	}
	if prefixes[1].Prefix != "ALT" || prefixes[1].StudioName != "Studio B" || prefixes[1].WorkCount != 1 {
		t.Fatalf("unexpected second prefix: %#v", prefixes[1])
	}
	if prefixes[1].IsUncensored == nil || !*prefixes[1].IsUncensored {
		t.Fatalf("unexpected second prefix censor status: %#v", prefixes[1].IsUncensored)
	}
	if prefixes[2].Prefix != "PFX" || prefixes[2].StudioID != nil || prefixes[2].StudioName != "" || prefixes[2].WorkCount != 1 {
		t.Fatalf("unexpected unknown-studio prefix: %#v", prefixes[2])
	}

	items, total, err := deps.store.SearchJavWithPrefix(ctx, nil, nil, "", "pfx", "code", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJavWithPrefix: %v", err)
	}
	if total != 4 || len(items) != 4 {
		t.Fatalf("unexpected pfx result count: total=%d len=%d", total, len(items))
	}
	if items[0].Code != "PFX-001" || items[1].Code != "PFX-002" || items[2].Code != "PFX-006" || items[3].Code != "PFX_005" {
		t.Fatalf("unexpected pfx codes: %#v", []string{items[0].Code, items[1].Code, items[2].Code, items[3].Code})
	}

	items, total, err = deps.store.SearchJavWithPrefix(ctx, nil, nil, "", "pfx", "code", 20, 0, nil, nil, 0)
	if err != nil {
		t.Fatalf("SearchJavWithPrefix unknown studio: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Code != "PFX-006" {
		t.Fatalf("unexpected unknown-studio pfx result: total=%d items=%#v", total, items)
	}
}

func TestDeleteJavFavoriteGroupCascadesMapsOnNewConnection(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	group := models.JavIdolFavoriteGroup{Name: "Favorites"}
	otherGroup := models.JavIdolFavoriteGroup{Name: "Other"}
	if err := db.Create(&[]models.JavIdolFavoriteGroup{group, otherGroup}).Error; err != nil {
		t.Fatalf("create favorite groups: %v", err)
	}
	var groups []models.JavIdolFavoriteGroup
	if err := db.Order("name").Find(&groups).Error; err != nil {
		t.Fatalf("load favorite groups: %v", err)
	}
	group = groups[0]
	otherGroup = groups[1]

	idolA := models.JavIdol{Name: "Idol A"}
	idolB := models.JavIdol{Name: "Idol B"}
	if err := db.Create(&[]models.JavIdol{idolA, idolB}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	var idols []models.JavIdol
	if err := db.Order("name").Find(&idols).Error; err != nil {
		t.Fatalf("load idols: %v", err)
	}
	idolA = idols[0]
	idolB = idols[1]

	rows := []models.JavFavoriteMap{
		{JavFavoriteGroupID: group.ID, EntityType: JavFavoriteEntityIdol, EntityID: idolA.ID},
		{JavFavoriteGroupID: group.ID, EntityType: JavFavoriteEntityIdol, EntityID: idolB.ID},
		{JavFavoriteGroupID: otherGroup.ID, EntityType: JavFavoriteEntityIdol, EntityID: idolA.ID},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("create favorite maps: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	sqlDB.SetMaxIdleConns(0)
	t.Cleanup(func() {
		sqlDB.SetMaxIdleConns(2)
	})

	var foreignKeysEnabled int
	if err := db.Raw("PRAGMA foreign_keys").Scan(&foreignKeysEnabled).Error; err != nil {
		t.Fatalf("read foreign_keys pragma: %v", err)
	}
	if foreignKeysEnabled != 1 {
		t.Fatalf("foreign_keys pragma = %d, want 1", foreignKeysEnabled)
	}

	if err := deps.store.DeleteJavFavoriteGroup(ctx, JavFavoriteEntityIdol, group.ID); err != nil {
		t.Fatalf("DeleteJavFavoriteGroup: %v", err)
	}

	var deletedGroupMaps int64
	if err := db.Model(&models.JavFavoriteMap{}).
		Where("jav_favorite_group_id = ? AND entity_type = ?", group.ID, JavFavoriteEntityIdol).
		Count(&deletedGroupMaps).Error; err != nil {
		t.Fatalf("count deleted group maps: %v", err)
	}
	if deletedGroupMaps != 0 {
		t.Fatalf("deleted group maps remain: got %d want 0", deletedGroupMaps)
	}

	var otherGroupMaps int64
	if err := db.Model(&models.JavFavoriteMap{}).
		Where("jav_favorite_group_id = ? AND entity_type = ?", otherGroup.ID, JavFavoriteEntityIdol).
		Count(&otherGroupMaps).Error; err != nil {
		t.Fatalf("count other group maps: %v", err)
	}
	if otherGroupMaps != 1 {
		t.Fatalf("unexpected other group maps: got %d want 1", otherGroupMaps)
	}
}

func TestListJavFavoriteGroupsCountsOnlyVisibleItems(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	visibleStudio := models.JavStudio{Name: "Visible Studio"}
	emptyStudio := models.JavStudio{Name: "Empty Studio"}
	if err := db.Create(&[]models.JavStudio{visibleStudio, emptyStudio}).Error; err != nil {
		t.Fatalf("create studios: %v", err)
	}
	var studios []models.JavStudio
	if err := db.Order("name").Find(&studios).Error; err != nil {
		t.Fatalf("load studios: %v", err)
	}
	emptyStudio, visibleStudio = studios[0], studios[1]

	visibleSeries := models.JavSeries{Name: "Visible Series"}
	emptySeries := models.JavSeries{Name: "Empty Series"}
	if err := db.Create(&[]models.JavSeries{visibleSeries, emptySeries}).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}
	var series []models.JavSeries
	if err := db.Order("name").Find(&series).Error; err != nil {
		t.Fatalf("load series: %v", err)
	}
	emptySeries, visibleSeries = series[0], series[1]

	visibleIdol := models.JavIdol{
		Name:        "Visible Idol",
		RomanName:   "Visible Roman",
		ChineseName: "可见女优",
	}
	emptyIdol := models.JavIdol{Name: "Empty Idol", ChineseName: "空女优"}
	if err := db.Create(&[]models.JavIdol{visibleIdol, emptyIdol}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	var idols []models.JavIdol
	if err := db.Order("name").Find(&idols).Error; err != nil {
		t.Fatalf("load idols: %v", err)
	}
	emptyIdol, visibleIdol = idols[0], idols[1]

	visibleJav := models.Jav{
		Code:      "FAV-001",
		Title:     "Visible Work",
		StudioID:  int64Ptr(visibleStudio.ID),
		SeriesID:  int64Ptr(visibleSeries.ID),
		FetchedAt: now,
	}
	noLocationJav := models.Jav{Code: "FAV-002", Title: "No Location Work", FetchedAt: now}
	if err := db.Create(&[]models.Jav{visibleJav, noLocationJav}).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	var javs []models.Jav
	if err := db.Order("code").Find(&javs).Error; err != nil {
		t.Fatalf("load javs: %v", err)
	}
	visibleJav, noLocationJav = javs[0], javs[1]

	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "fav-001.mp4",
		Filename:    "fav-001.mp4",
		Fingerprint: "fp-fav-001",
		JavID:       int64Ptr(visibleJav.ID),
		ModifiedAt:  now,
	}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)

	if err := db.Create(&[]models.JavIdolMap{
		{JavID: visibleJav.ID, JavIdolID: visibleIdol.ID},
		{JavID: noLocationJav.ID, JavIdolID: emptyIdol.ID},
	}).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	groups := []models.JavFavoriteGroup{
		{EntityType: JavFavoriteEntityJav, Name: "JAV Favorites"},
		{EntityType: JavFavoriteEntityIdol, Name: "Idol Favorites"},
		{EntityType: JavFavoriteEntityStudio, Name: "Studio Favorites"},
		{EntityType: JavFavoriteEntitySeries, Name: "Series Favorites"},
	}
	if err := db.Create(&groups).Error; err != nil {
		t.Fatalf("create favorite groups: %v", err)
	}

	maps := []models.JavFavoriteMap{
		{JavFavoriteGroupID: groups[0].ID, EntityType: JavFavoriteEntityJav, EntityID: visibleJav.ID},
		{JavFavoriteGroupID: groups[0].ID, EntityType: JavFavoriteEntityJav, EntityID: noLocationJav.ID},
		{JavFavoriteGroupID: groups[1].ID, EntityType: JavFavoriteEntityIdol, EntityID: visibleIdol.ID},
		{JavFavoriteGroupID: groups[1].ID, EntityType: JavFavoriteEntityIdol, EntityID: emptyIdol.ID},
		{JavFavoriteGroupID: groups[2].ID, EntityType: JavFavoriteEntityStudio, EntityID: visibleStudio.ID},
		{JavFavoriteGroupID: groups[2].ID, EntityType: JavFavoriteEntityStudio, EntityID: emptyStudio.ID},
		{JavFavoriteGroupID: groups[3].ID, EntityType: JavFavoriteEntitySeries, EntityID: visibleSeries.ID},
		{JavFavoriteGroupID: groups[3].ID, EntityType: JavFavoriteEntitySeries, EntityID: emptySeries.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create favorite maps: %v", err)
	}

	assertFavoriteGroupCount := func(entityType string, want int64) []JavFavoriteItemSummary {
		t.Helper()
		got, err := deps.store.ListJavFavoriteGroups(ctx, entityType, nil)
		if err != nil {
			t.Fatalf("ListJavFavoriteGroups(%s): %v", entityType, err)
		}
		if len(got) != 1 {
			t.Fatalf("ListJavFavoriteGroups(%s) length = %d, want 1: %#v", entityType, len(got), got)
		}
		if got[0].Count != want {
			t.Fatalf("ListJavFavoriteGroups(%s) count = %d, want %d", entityType, got[0].Count, want)
		}

		items, err := deps.store.ListJavFavoriteGroupItems(ctx, entityType, got[0].ID, nil)
		if err != nil {
			t.Fatalf("ListJavFavoriteGroupItems(%s): %v", entityType, err)
		}
		if int64(len(items)) != want {
			t.Fatalf("ListJavFavoriteGroupItems(%s) length = %d, want %d", entityType, len(items), want)
		}
		return items
	}

	assertFavoriteGroupCount(JavFavoriteEntityJav, 1)
	idolItems := assertFavoriteGroupCount(JavFavoriteEntityIdol, 2)
	for _, item := range idolItems {
		if item.ID == visibleIdol.ID && (item.RomanName != "Visible Roman" || item.ChineseName != "可见女优" || item.WorkCount != 1) {
			t.Fatalf("idol with work: %+v", item)
		}
		if item.ID == emptyIdol.ID && (item.WorkCount != 0 || item.SampleCode != "") {
			t.Fatalf("idol without visible works: %+v", item)
		}
	}
	filtered, total, err := deps.store.ListJavIdols(ctx, "", "", 20, 0, nil, groups[1].ID)
	if err != nil || total != 2 || len(filtered) != 2 {
		t.Fatalf("favorite filter: %+v total=%d err=%v", filtered, total, err)
	}
	assertFavoriteGroupCount(JavFavoriteEntityStudio, 1)
	assertFavoriteGroupCount(JavFavoriteEntitySeries, 1)
}

func TestSearchJavFiltersByIdolIDs(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	idolA := models.JavIdol{Name: "Idol A"}
	idolB := models.JavIdol{Name: "Idol B"}
	idolC := models.JavIdol{Name: "Idol C"}
	if err := db.Create(&[]models.JavIdol{idolA, idolB, idolC}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	var idols []models.JavIdol
	if err := db.Order("name").Find(&idols).Error; err != nil {
		t.Fatalf("load idols: %v", err)
	}
	idolA, idolB, idolC = idols[0], idols[1], idols[2]

	javs := []models.Jav{
		{Code: "IDA-001", Title: "A and B", FetchedAt: now},
		{Code: "IDA-002", Title: "A only", FetchedAt: now},
		{Code: "IDC-001", Title: "C only", FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	maps := []models.JavIdolMap{
		{JavID: javs[0].ID, JavIdolID: idolA.ID},
		{JavID: javs[0].ID, JavIdolID: idolB.ID},
		{JavID: javs[1].ID, JavIdolID: idolA.ID},
		{JavID: javs[2].ID, JavIdolID: idolC.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}
	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "ida-001.mp4", Filename: "ida-001.mp4", Fingerprint: "fp-ida-001", JavID: int64Ptr(javs[0].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "ida-002.mp4", Filename: "ida-002.mp4", Fingerprint: "fp-ida-002", JavID: int64Ptr(javs[1].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "idc-001.mp4", Filename: "idc-001.mp4", Fingerprint: "fp-idc-001", JavID: int64Ptr(javs[2].ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.SearchJav(ctx, []int64{idolA.ID, idolB.ID}, nil, "", "code", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav by idol ids: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("unexpected filtered javs: total=%d len=%d", total, len(items))
	}
	if items[0].Code != "IDA-001" {
		t.Fatalf("unexpected jav code: got %q want IDA-001", items[0].Code)
	}
}

func TestSearchJavFiltersSoloOnlyByIdolCount(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	idolA := models.JavIdol{Name: "Idol A"}
	idolB := models.JavIdol{Name: "Idol B"}
	if err := db.Create(&[]models.JavIdol{idolA, idolB}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	var idols []models.JavIdol
	if err := db.Order("name").Find(&idols).Error; err != nil {
		t.Fatalf("load idols: %v", err)
	}
	idolByName := make(map[string]models.JavIdol, len(idols))
	for _, idol := range idols {
		idolByName[idol.Name] = idol
	}
	censored, uncensored := false, true
	javs := []models.Jav{
		{Code: "NONE-001", Title: "No idols", FetchedAt: now},
		{Code: "SOLO-001", Title: "One idol", FetchedAt: now, IsUncensored: &uncensored},
		{Code: "GROUP-001", Title: "Two idols", FetchedAt: now, IsUncensored: &censored},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	javByCode := make(map[string]models.Jav, len(javs))
	for _, item := range javs {
		javByCode[item.Code] = item
	}
	maps := []models.JavIdolMap{
		{JavID: javByCode["SOLO-001"].ID, JavIdolID: idolByName["Idol A"].ID},
		{JavID: javByCode["GROUP-001"].ID, JavIdolID: idolByName["Idol A"].ID},
		{JavID: javByCode["GROUP-001"].ID, JavIdolID: idolByName["Idol B"].ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}
	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "none-001.mp4", Filename: "none-001.mp4", Fingerprint: "fp-none-001", JavID: int64Ptr(javByCode["NONE-001"].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "solo-001.mp4", Filename: "solo-001.mp4", Fingerprint: "fp-solo-001", JavID: int64Ptr(javByCode["SOLO-001"].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "group-001.mp4", Filename: "group-001.mp4", Fingerprint: "fp-group-001", JavID: int64Ptr(javByCode["GROUP-001"].ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "code", 20, 0, nil, nil, 0, 0, 1)
	if err != nil {
		t.Fatalf("SearchJav solo only: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("unexpected solo filtered javs: total=%d len=%d", total, len(items))
	}
	if items[0].Code != "SOLO-001" {
		t.Fatalf("unexpected jav code: got %q want SOLO-001", items[0].Code)
	}
	for _, tc := range []struct {
		name   string
		counts []int64
		want   int64
	}{
		{"unrestricted", nil, 3},
		{"none", []int64{0}, 1},
		{"none or two", []int64{0, 2}, 2},
		{"all existing counts", []int64{0, 1, 2}, 3},
		{"one", []int64{1}, 1},
		{"two", []int64{2}, 1},
		{"multiple", []int64{1, 2}, 2},
		{"no matches", []int64{3, 4, 5}, 0},
		{"duplicates", []int64{2, 2}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filters := JavSearchFilters{StudioID: -1, ActorCounts: tc.counts}
			items, total, err := deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, filters)
			if err != nil || total != tc.want || int64(len(items)) != tc.want {
				t.Fatalf("actor counts %v: total=%d items=%d err=%v, want %d", tc.counts, total, len(items), err, tc.want)
			}
			options, err := deps.store.ListJavFilterOptions(ctx, nil, nil, "", "", nil, filters, JavFilterOptionSearches{}, 120)
			if err != nil || options.Total != tc.want {
				t.Fatalf("filter options total=%d err=%v, want %d", options.Total, err, tc.want)
			}
			if len(tc.counts) > 0 {
				wantWithIdol := tc.want
				for _, count := range tc.counts {
					if count == 0 {
						wantWithIdol--
						break
					}
				}
				_, total, err = deps.store.SearchJavWithPrefixFilters(ctx, []int64{idolByName["Idol A"].ID}, nil, "", "", "code", 20, 0, nil, nil, filters)
				if err != nil || total != wantWithIdol {
					t.Fatalf("combined idol and count filter: total=%d err=%v, want %d", total, err, wantWithIdol)
				}
			}
		})
	}

	for _, tc := range []struct {
		movieType string
		code      string
	}{
		{"censored", "GROUP-001"},
		{"uncensored", "SOLO-001"},
		{"unknown", "NONE-001"},
	} {
		t.Run(tc.movieType, func(t *testing.T) {
			filters := JavSearchFilters{StudioID: -1, MovieType: tc.movieType}
			items, total, err := deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, filters)
			if err != nil || total != 1 || len(items) != 1 || items[0].Code != tc.code {
				t.Fatalf("movie type %s: items=%v total=%d err=%v", tc.movieType, items, total, err)
			}
			options, err := deps.store.ListJavFilterOptions(ctx, nil, nil, "", "", nil, filters, JavFilterOptionSearches{}, 120)
			if err != nil || options.Total != 1 {
				t.Fatalf("options=%v err=%v", options, err)
			}
			filters.ActorCounts = []int64{1}
			_, total, err = deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, filters)
			want := int64(0)
			if tc.movieType == "uncensored" {
				want = 1
			}
			if err != nil || total != want {
				t.Fatalf("combined filter: total=%d want=%d err=%v", total, want, err)
			}
		})
	}

}

func TestUpdateJavReplacesEditableMetadata(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	oldStudio := models.JavStudio{Name: "Old Studio"}
	newStudio := models.JavStudio{Name: "New Studio"}
	oldSeries := models.JavSeries{Name: "Old Series"}
	newSeries := models.JavSeries{Name: "New Series"}
	oldIdol := models.JavIdol{Name: "Old Idol"}
	newIdolA := models.JavIdol{Name: "New Idol A"}
	newIdolB := models.JavIdol{Name: "New Idol B"}
	userTagA := models.JavTag{Name: "User A", IsUser: true}
	userTagB := models.JavTag{Name: "User B", IsUser: true}
	scrapedTag := models.JavTag{Name: "Scraped", IsUser: false}
	if err := db.Create(&[]models.JavStudio{oldStudio, newStudio}).Error; err != nil {
		t.Fatalf("create studios: %v", err)
	}
	if err := db.Create(&[]models.JavSeries{oldSeries, newSeries}).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}
	if err := db.Create(&[]models.JavIdol{oldIdol, newIdolA, newIdolB}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	var studios []models.JavStudio
	if err := db.Order("name").Find(&studios).Error; err != nil {
		t.Fatalf("load studios: %v", err)
	}
	studioByName := map[string]models.JavStudio{}
	for _, studio := range studios {
		studioByName[studio.Name] = studio
	}
	var seriesRows []models.JavSeries
	if err := db.Order("name").Find(&seriesRows).Error; err != nil {
		t.Fatalf("load series: %v", err)
	}
	seriesByName := map[string]models.JavSeries{}
	for _, row := range seriesRows {
		seriesByName[row.Name] = row
	}
	var idols []models.JavIdol
	if err := db.Order("name").Find(&idols).Error; err != nil {
		t.Fatalf("load idols: %v", err)
	}
	idolByName := map[string]models.JavIdol{}
	for _, idol := range idols {
		idolByName[idol.Name] = idol
	}
	if err := db.Create(&models.JavIdolAlias{
		JavIdolID: idolByName["New Idol B"].ID,
		Alias:     "New Idol B Alias",
	}).Error; err != nil {
		t.Fatalf("create idol alias: %v", err)
	}
	if err := db.Create(&[]models.JavTag{userTagA, userTagB, scrapedTag}).Error; err != nil {
		t.Fatalf("create tags: %v", err)
	}
	var tags []models.JavTag
	if err := db.Order("name").Find(&tags).Error; err != nil {
		t.Fatalf("load tags: %v", err)
	}
	tagByName := map[string]models.JavTag{}
	for _, tag := range tags {
		tagByName[tag.Name] = tag
	}

	oldStudioID := studioByName["Old Studio"].ID
	oldSeriesID := seriesByName["Old Series"].ID
	javRec := models.Jav{
		Code:        "EDIT-001",
		Title:       "Editable",
		StudioID:    &oldStudioID,
		SeriesID:    &oldSeriesID,
		ReleaseUnix: now.Unix(),
		DurationMin: 90,
		FetchedAt:   now,
	}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "editable.mp4",
		Filename:    "editable.mp4",
		Fingerprint: "fp-editable",
		JavID:       int64Ptr(javRec.ID),
		ModifiedAt:  now,
	}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)
	if err := db.Create(&models.JavIdolMap{JavID: javRec.ID, JavIdolID: idolByName["Old Idol"].ID}).Error; err != nil {
		t.Fatalf("create idol map: %v", err)
	}
	if err := db.Create(&[]models.JavTagMap{
		{JavID: javRec.ID, JavTagID: tagByName["User A"].ID, Provider: int(metadata.ProviderUser), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: tagByName["Scraped"].ID, Provider: int(metadata.ProviderJavDB), CreatedAt: now},
	}).Error; err != nil {
		t.Fatalf("create tag maps: %v", err)
	}

	studioID := studioByName["New Studio"].ID
	seriesID := seriesByName["New Series"].ID
	aliasIdol, err := deps.store.CreateJavIdol(ctx, "New Idol B Alias")
	if err != nil {
		t.Fatalf("CreateJavIdol alias: %v", err)
	}
	typedIdol, err := deps.store.CreateJavIdol(ctx, "Typed Idol")
	if err != nil {
		t.Fatalf("CreateJavIdol typed: %v", err)
	}
	replacementTag, err := deps.store.CreateJavScrapedTag(ctx, "Scraped Replacement")
	if err != nil {
		t.Fatalf("CreateJavScrapedTag: %v", err)
	}
	idolIDs := []int64{idolByName["New Idol A"].ID, aliasIdol.ID, typedIdol.ID}
	tagIDs := []int64{tagByName["User B"].ID}
	scrapedTagIDs := []int64{replacementTag.ID, replacementTag.ID}
	releaseUnix := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC).Unix()
	durationMin := 123
	updated, err := deps.store.UpdateJav(ctx, javRec.ID, JavUpdateInput{
		StudioID:      &studioID,
		SeriesID:      &seriesID,
		IdolIDs:       &idolIDs,
		UserTagIDs:    &tagIDs,
		ScrapedTagIDs: &scrapedTagIDs,
		ReleaseUnix:   &releaseUnix,
		DurationMin:   &durationMin,
	}, nil)
	if err != nil {
		t.Fatalf("UpdateJav: %v", err)
	}

	if updated.Studio == nil || updated.Studio.ID != studioID {
		t.Fatalf("updated studio = %#v, want id %d", updated.Studio, studioID)
	}
	if updated.Series == nil || updated.Series.ID != seriesID {
		t.Fatalf("updated series = %#v, want id %d", updated.Series, seriesID)
	}
	if updated.ReleaseUnix != releaseUnix {
		t.Fatalf("release unix = %d, want %d", updated.ReleaseUnix, releaseUnix)
	}
	if updated.DurationMin != durationMin {
		t.Fatalf("duration = %d, want %d", updated.DurationMin, durationMin)
	}
	updatedIdolNames := map[string]bool{}
	for _, idol := range updated.Idols {
		updatedIdolNames[idol.Name] = true
	}
	if len(updatedIdolNames) != 3 || !updatedIdolNames["New Idol A"] || !updatedIdolNames["New Idol B"] || !updatedIdolNames["Typed Idol"] {
		t.Fatalf("updated idols = %#v", updated.Idols)
	}
	var aliasNamedIdolCount int64
	if err := db.Model(&models.JavIdol{}).Where("name = ?", "New Idol B Alias").Count(&aliasNamedIdolCount).Error; err != nil {
		t.Fatalf("count alias-named idol: %v", err)
	}
	if aliasNamedIdolCount != 0 {
		t.Fatalf("manual alias input created %d duplicate idol rows", aliasNamedIdolCount)
	}

	var oldIdolMapCount int64
	if err := db.Model(&models.JavIdolMap{}).
		Where("jav_id = ? AND jav_idol_id = ?", javRec.ID, idolByName["Old Idol"].ID).
		Count(&oldIdolMapCount).Error; err != nil {
		t.Fatalf("count old idol map: %v", err)
	}
	if oldIdolMapCount != 0 {
		t.Fatalf("old idol map remains: %d", oldIdolMapCount)
	}

	var userAMapCount int64
	if err := db.Model(&models.JavTagMap{}).
		Where("jav_id = ? AND jav_tag_id = ? AND provider = ?", javRec.ID, tagByName["User A"].ID, int(metadata.ProviderUser)).
		Count(&userAMapCount).Error; err != nil {
		t.Fatalf("count old user tag map: %v", err)
	}
	if userAMapCount != 0 {
		t.Fatalf("old user tag map remains: %d", userAMapCount)
	}
	var scrapedMapCount int64
	if err := db.Model(&models.JavTagMap{}).
		Where("jav_id = ? AND jav_tag_id = ? AND provider = ?", javRec.ID, tagByName["Scraped"].ID, int(metadata.ProviderJavDB)).
		Count(&scrapedMapCount).Error; err != nil {
		t.Fatalf("count scraped tag map: %v", err)
	}
	if scrapedMapCount != 0 {
		t.Fatalf("old scraped tag map count = %d, want 0", scrapedMapCount)
	}
	var replacementMap models.JavTagMap
	if err := db.
		Table("jav_tag_map jtm").
		Select("jtm.*").
		Joins("JOIN jav_tag jt ON jt.id = jtm.jav_tag_id").
		Where("jtm.jav_id = ? AND jt.name = ? AND jtm.provider = ?", javRec.ID, "Scraped Replacement", int(metadata.ProviderManualScrape)).
		First(&replacementMap).Error; err != nil {
		t.Fatalf("load replacement scraped tag map: %v", err)
	}
	updatedTagProviders := map[string]int{}
	for _, tag := range updated.Tags {
		updatedTagProviders[tag.Name] = tag.Provider
	}
	if len(updatedTagProviders) != 2 ||
		updatedTagProviders["User B"] != int(metadata.ProviderUser) ||
		updatedTagProviders["Scraped Replacement"] != int(metadata.ProviderManualScrape) {
		t.Fatalf("updated tags = %#v", updated.Tags)
	}
}

func TestUpdateJavEditsTitle(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Now()

	javRec := models.Jav{Code: "TITLE-EDIT", Title: "旧标题", FetchedAt: now}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	zhTitle := "新标题"
	updated, err := deps.store.UpdateJav(ctx, javRec.ID, JavUpdateInput{Title: &zhTitle}, nil)
	if err != nil {
		t.Fatalf("UpdateJav title: %v", err)
	}
	if updated.Title != zhTitle {
		t.Fatalf("unexpected title: %q", updated.Title)
	}
	assertJavTitle(t, db, javRec.Code, zhTitle)
}

func TestUpdateJavFavoriteRating(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	javRec := models.Jav{Code: "RATING-EDIT", Title: "Rating"}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	rating := 4.5
	updated, err := deps.store.UpdateJav(ctx, javRec.ID, JavUpdateInput{FavoriteRating: &rating}, nil)
	if err != nil {
		t.Fatalf("UpdateJav favorite rating: %v", err)
	}
	if updated.FavoriteRating != rating {
		t.Fatalf("favorite rating = %v, want %v", updated.FavoriteRating, rating)
	}

	clearRating := float64(0)
	updated, err = deps.store.UpdateJav(ctx, javRec.ID, JavUpdateInput{FavoriteRating: &clearRating}, nil)
	if err != nil {
		t.Fatalf("clear JAV favorite rating: %v", err)
	}
	if updated.FavoriteRating != 0 {
		t.Fatalf("favorite rating after clear = %v, want 0", updated.FavoriteRating)
	}

	for _, invalid := range []float64{-0.5, 0.25, 5.5} {
		invalid := invalid
		if _, err := deps.store.UpdateJav(ctx, javRec.ID, JavUpdateInput{FavoriteRating: &invalid}, nil); err == nil {
			t.Fatalf("UpdateJav accepted invalid favorite rating %v", invalid)
		}
	}
}

func TestSearchJavSortByFavoriteRating(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/rated-media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	javs := []models.Jav{
		{Code: "RATE-LOW", Title: "Low", FavoriteRating: 1.5, FetchedAt: now},
		{Code: "RATE-HIGH", Title: "High", FavoriteRating: 4.5, FetchedAt: now},
		{Code: "RATE-NONE", Title: "Unrated", FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	videos := make([]models.Video, 0, len(javs))
	for index := range javs {
		videos = append(videos, models.Video{
			DirectoryID: dir.ID,
			Path:        strings.ToLower(javs[index].Code) + ".mp4",
			Filename:    strings.ToLower(javs[index].Code) + ".mp4",
			Fingerprint: fmt.Sprintf("fp-rating-%d", index),
			JavID:       int64Ptr(javs[index].ID),
			ModifiedAt:  now,
		})
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "favorite_rating", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav favorite rating: %v", err)
	}
	if total != 3 || len(items) != 3 ||
		items[0].Code != "RATE-HIGH" || items[1].Code != "RATE-LOW" || items[2].Code != "RATE-NONE" {
		t.Fatalf("favorite rating desc order = %#v (total %d)", items, total)
	}

	items, total, err = deps.store.SearchJav(ctx, nil, nil, "", "favorite_rating_asc", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav favorite rating asc: %v", err)
	}
	if total != 3 || len(items) != 3 ||
		items[0].Code != "RATE-LOW" || items[1].Code != "RATE-HIGH" || items[2].Code != "RATE-NONE" {
		t.Fatalf("favorite rating asc order = %#v (total %d)", items, total)
	}

	items, total, err = deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, JavSearchFilters{
		StudioID:        -1,
		FavoriteRatings: []float64{0.5, 4.5},
	})
	if err != nil {
		t.Fatalf("SearchJav favorite rating set: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Code != "RATE-HIGH" {
		t.Fatalf("favorite rating set result = %#v (total %d)", items, total)
	}
}

func TestListJavStudiosAndSearchByStudio(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	studioA := models.JavStudio{Name: "Studio A"}
	studioB := models.JavStudio{Name: "Studio B"}
	if err := db.Create(&studioA).Error; err != nil {
		t.Fatalf("create studio a: %v", err)
	}
	if err := db.Create(&studioB).Error; err != nil {
		t.Fatalf("create studio b: %v", err)
	}
	seriesA := models.JavSeries{Name: "Series A", StudioID: int64Ptr(studioA.ID)}
	seriesB := models.JavSeries{Name: "Series B", StudioID: int64Ptr(studioA.ID)}
	if err := db.Create(&[]models.JavSeries{seriesA, seriesB}).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}
	var series []models.JavSeries
	if err := db.Order("name").Find(&series).Error; err != nil {
		t.Fatalf("load series: %v", err)
	}
	seriesA = series[0]
	seriesB = series[1]

	javs := []models.Jav{
		{Code: "STA-001", Title: "Studio A One", StudioID: int64Ptr(studioA.ID), SeriesID: int64Ptr(seriesA.ID), FetchedAt: now},
		{Code: "STA-002", Title: "Studio A Two", StudioID: int64Ptr(studioA.ID), SeriesID: int64Ptr(seriesA.ID), FetchedAt: now},
		{Code: "SAA-001", Title: "Studio A Other Prefix", StudioID: int64Ptr(studioA.ID), SeriesID: int64Ptr(seriesB.ID), FetchedAt: now},
		{Code: "STB-001", Title: "Studio B One", StudioID: int64Ptr(studioB.ID), FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}

	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "sta-001.mp4", Filename: "sta-001.mp4", Fingerprint: "fp-sta-001", JavID: int64Ptr(javs[0].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "sta-002.mp4", Filename: "sta-002.mp4", Fingerprint: "fp-sta-002", JavID: int64Ptr(javs[1].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "saa-001.mp4", Filename: "saa-001.mp4", Fingerprint: "fp-saa-001", JavID: int64Ptr(javs[2].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "stb-001.mp4", Filename: "stb-001.mp4", Fingerprint: "fp-stb-001", JavID: int64Ptr(javs[3].ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	studios, total, err := deps.store.ListJavStudios(ctx, "", "", 20, 0, nil)
	if err != nil {
		t.Fatalf("ListJavStudios: %v", err)
	}
	if total != 2 {
		t.Fatalf("unexpected studio total: got %d want 2", total)
	}
	if len(studios) != 2 {
		t.Fatalf("unexpected studio count: got %d want 2", len(studios))
	}
	if studios[0].ID != studioA.ID || studios[0].WorkCount != 3 {
		t.Fatalf("unexpected first studio: %#v", studios[0])
	}
	if studios[0].SampleCode == "" {
		t.Fatalf("expected sample code for first studio")
	}
	gotPrefixes := make([]string, 0, len(studios[0].CodePrefixes))
	gotPrefixCounts := make(map[string]int64, len(studios[0].CodePrefixes))
	for _, prefix := range studios[0].CodePrefixes {
		gotPrefixes = append(gotPrefixes, prefix.Prefix)
		gotPrefixCounts[prefix.Prefix] = prefix.WorkCount
	}
	if got, want := strings.Join(gotPrefixes, ","), "SAA,STA"; got != want {
		t.Fatalf("unexpected studio prefixes: got %q want %q", got, want)
	}
	if gotPrefixCounts["SAA"] != 1 || gotPrefixCounts["STA"] != 2 {
		t.Fatalf("unexpected studio prefix counts: %#v", gotPrefixCounts)
	}
	if len(studios[0].Series) != 2 {
		t.Fatalf("unexpected studio series count: got %d want 2: %#v", len(studios[0].Series), studios[0].Series)
	}
	if studios[0].Series[0].Name != "Series A" || studios[0].Series[0].WorkCount != 2 {
		t.Fatalf("unexpected first studio series: %#v", studios[0].Series[0])
	}
	if studios[0].Series[1].Name != "Series B" || studios[0].Series[1].WorkCount != 1 {
		t.Fatalf("unexpected second studio series: %#v", studios[0].Series[1])
	}

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "code", 20, 0, nil, nil, studioA.ID)
	if err != nil {
		t.Fatalf("SearchJav by studio: %v", err)
	}
	if total != 3 || len(items) != 3 {
		t.Fatalf("unexpected filtered javs: total=%d len=%d", total, len(items))
	}
	for _, item := range items {
		if item.StudioID == nil || *item.StudioID != studioA.ID {
			t.Fatalf("unexpected studio filtered item: %#v", item)
		}
	}
}

func TestListJavSeriesAndSearchBySeries(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	seriesA := models.JavSeries{Name: "Series A"}
	studioA := models.JavStudio{Name: "Series Studio"}
	if err := db.Create(&studioA).Error; err != nil {
		t.Fatalf("create studio a: %v", err)
	}
	seriesA.StudioID = &studioA.ID
	if err := db.Create(&seriesA).Error; err != nil {
		t.Fatalf("create series a: %v", err)
	}

	javs := []models.Jav{
		{Code: "SRA-001", Title: "Series A One", SeriesID: int64Ptr(seriesA.ID), FetchedAt: now},
		{Code: "SRA-002", Title: "Series A Two", SeriesID: int64Ptr(seriesA.ID), FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}

	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "sra-001.mp4", Filename: "sra-001.mp4", Fingerprint: "fp-sra-001", JavID: int64Ptr(javs[0].ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "sra-002.mp4", Filename: "sra-002.mp4", Fingerprint: "fp-sra-002", JavID: int64Ptr(javs[1].ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	series, total, err := deps.store.ListJavSeries(ctx, "", 20, 0, nil)
	if err != nil {
		t.Fatalf("ListJavSeries: %v", err)
	}
	if total != 1 {
		t.Fatalf("unexpected zh series total: got %d want 1", total)
	}
	if len(series) != 1 {
		t.Fatalf("unexpected zh series count: got %d want 1", len(series))
	}
	if series[0].ID != seriesA.ID || series[0].WorkCount != 2 {
		t.Fatalf("unexpected zh series: %#v", series[0])
	}
	if series[0].StudioID == nil || *series[0].StudioID != studioA.ID || series[0].StudioName != studioA.Name {
		t.Fatalf("unexpected zh series studio: %#v", series[0])
	}
	if series[0].SampleCode == "" {
		t.Fatalf("expected sample code for zh series")
	}

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "code", 20, 0, nil, nil, 0, seriesA.ID)
	if err != nil {
		t.Fatalf("SearchJav by zh series: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected zh filtered javs: total=%d len=%d", total, len(items))
	}
	for _, item := range items {
		if item.SeriesID == nil || *item.SeriesID != seriesA.ID {
			t.Fatalf("unexpected zh series filtered item: %#v", item)
		}
		if item.Series == nil {
			t.Fatalf("missing series preload: %#v", item)
		}
	}

	codes, err := deps.store.ListSeriesCoverCodes(ctx, seriesA.ID, nil)
	if err != nil {
		t.Fatalf("ListSeriesCoverCodes zh: %v", err)
	}
	if len(codes) != 2 {
		t.Fatalf("unexpected cover codes: %#v", codes)
	}

	// Both records lose the link, but only the explicitly confirmed one matches.
	zero := int64(0)
	for index, confirmed := range []bool{true, false} {
		saved, err := deps.store.UpdateJav(ctx, javs[index].ID, JavUpdateInput{SeriesID: &zero, NoSeries: &confirmed}, nil)
		if err != nil || saved.SeriesID != nil || saved.Series != nil || saved.NoSeries != confirmed {
			t.Fatalf("clear series: saved=%+v err=%v", saved, err)
		}
	}
	items, total, err = deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, JavSearchFilters{StudioID: -1, NoSeries: true})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != javs[0].ID || !items[0].NoSeries {
		t.Fatalf("no series filter: total=%d items=%+v err=%v", total, items, err)
	}
	filters := JavSearchFilters{StudioID: -1, SeriesID: UnknownSeriesID}
	items, total, err = deps.store.SearchJavWithPrefixFilters(ctx, nil, nil, "", "", "code", 20, 0, nil, nil, filters)
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != javs[1].ID {
		t.Fatalf("unknown series filter: total=%d items=%+v err=%v", total, items, err)
	}
	options, err := deps.store.ListJavFilterOptions(ctx, nil, nil, "", "", nil, JavSearchFilters{StudioID: -1}, JavFilterOptionSearches{}, 120)
	if err != nil || options.NoSeriesCount != 1 || options.UnknownSeriesCount != 1 {
		t.Fatalf("series counts: options=%+v err=%v", options, err)
	}
}

func TestSaveJavInfoAppendsIdolsOnlyWhenMappingMissing(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	now := time.Unix(1710000000, 0).UTC()

	save := func(info *metadata.JavInfo) {
		t.Helper()
		if err := gdb.Transaction(func(tx *gorm.DB) error {
			_, err := saveJavInfoTx(tx, info, now)
			return err
		}); err != nil {
			t.Fatalf("save jav info: %v", err)
		}
	}

	save(&metadata.JavInfo{
		Code:     "AAA-001",
		Title:    "Japanese metadata",
		Actors:   []string{"岬ななみ"},
		Provider: metadata.ProviderJavBus,
	})
	assertJavIdolMaps(t, gdb, "AAA-001", map[string]bool{
		"岬ななみ": false,
	})

	save(&metadata.JavInfo{
		Code:     "AAA-001",
		Title:    "Updated automatic metadata",
		Actors:   []string{"別の女優"},
		Provider: metadata.ProviderJavDB,
	})
	assertJavIdolMaps(t, gdb, "AAA-001", map[string]bool{
		"岬ななみ": false,
	})
}

func enrichmentItem(row models.Jav) JavEnrichmentItem {
	return JavEnrichmentItem{ID: row.ID, Code: row.Code, ReleaseUnix: row.ReleaseUnix, StudioID: row.StudioID}
}

func TestAppendJavIdolsIfMissingForProvider(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	javRec := models.Jav{Code: "AVS-001", ReleaseUnix: now.Unix(), Title: "Kept Title", FetchedAt: now}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	updated, err := deps.store.AppendJavIdolsIfMissingForProvider(ctx, enrichmentItem(javRec), []string{"小橋りえこ", "小橋りえこ"}, metadata.ProviderAvsox)
	if err != nil {
		t.Fatalf("AppendJavIdolsIfMissingForProvider: %v", err)
	}
	if !updated {
		t.Fatal("expected idol map update")
	}
	assertJavIdolMaps(t, gdb, "AVS-001", map[string]bool{
		"小橋りえこ": false,
	})
	assertJavTitle(t, gdb, "AVS-001", "Kept Title")

	updated, err = deps.store.AppendJavIdolsIfMissingForProvider(ctx, enrichmentItem(javRec), []string{"別の女優"}, metadata.ProviderAvsox)
	if err != nil {
		t.Fatalf("AppendJavIdolsIfMissingForProvider second call: %v", err)
	}
	if updated {
		t.Fatal("expected existing local idol map to be preserved")
	}
	assertJavIdolMaps(t, gdb, "AVS-001", map[string]bool{
		"小橋りえこ": false,
	})
}

func TestSaveManualJavInfoAndLinkVideoLocationsLinksAllLocations(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dirA := models.Directory{Path: "/tmp/media-a"}
	dirB := models.Directory{Path: "/tmp/media-b"}
	if err := gdb.Create(&[]models.Directory{dirA, dirB}).Error; err != nil {
		t.Fatalf("create directories: %v", err)
	}
	var dirs []models.Directory
	if err := gdb.Order("path").Find(&dirs).Error; err != nil {
		t.Fatalf("load dirs: %v", err)
	}
	video := models.Video{Fingerprint: "manual-link-all-locations", DurationSec: 1800}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	locA, err := deps.store.UpsertVideoLocation(ctx, video.ID, dirs[0].ID, "a/MAN-001.mp4", now)
	if err != nil {
		t.Fatalf("upsert loc a: %v", err)
	}
	locB, err := deps.store.UpsertVideoLocation(ctx, video.ID, dirs[1].ID, "b/MAN-001.mp4", now)
	if err != nil {
		t.Fatalf("upsert loc b: %v", err)
	}

	rec, err := deps.store.SaveManualJavInfoAndLinkVideoLocations(ctx, &metadata.JavInfo{
		Code:     "MAN-001",
		Title:    "Manual Title",
		Tags:     []string{"Manual Tag"},
		Provider: metadata.ProviderManualScrape,
	}, video.ID)
	if err != nil {
		t.Fatalf("SaveManualJavInfoAndLinkVideoLocations: %v", err)
	}
	if rec == nil || rec.ID == 0 {
		t.Fatalf("missing jav record: %#v", rec)
	}
	var manualTagMapCount int64
	if err := gdb.Model(&models.JavTagMap{}).
		Joins("JOIN jav_tag ON jav_tag.id = jav_tag_map.jav_tag_id").
		Where("jav_tag_map.jav_id = ? AND jav_tag.name = ? AND jav_tag_map.provider = ?", rec.ID, "Manual Tag", int(metadata.ProviderManualScrape)).
		Count(&manualTagMapCount).Error; err != nil {
		t.Fatalf("count manual scrape tag map: %v", err)
	}
	if manualTagMapCount != 1 {
		t.Fatalf("manual scrape tag map count = %d, want 1", manualTagMapCount)
	}

	var locations []models.VideoLocation
	if err := gdb.Where("id IN ?", []int64{locA.ID, locB.ID}).Order("id").Find(&locations).Error; err != nil {
		t.Fatalf("load locations: %v", err)
	}
	if len(locations) != 2 {
		t.Fatalf("locations length = %d, want 2", len(locations))
	}
	for _, loc := range locations {
		if loc.JavID == nil || *loc.JavID != rec.ID {
			t.Fatalf("location %d jav_id = %#v, want %d", loc.ID, loc.JavID, rec.ID)
		}
	}

	videoForLocation, err := deps.store.GetVideoForLocation(ctx, video.ID, locA.ID)
	if err != nil {
		t.Fatalf("GetVideoForLocation: %v", err)
	}
	if videoForLocation == nil || videoForLocation.Jav == nil || videoForLocation.Jav.Code != "MAN-001" {
		t.Fatalf("expected hydrated jav on video location, got %#v", videoForLocation)
	}
	if videoForLocation.JavScrapeOverride != models.JavScrapeOverrideManualPrefix+"MAN-001" {
		t.Fatalf("jav scrape override = %q", videoForLocation.JavScrapeOverride)
	}
}

func TestLinkVideoLocationsToExistingJavRollsBackWhenOverrideUpdateFails(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/atomic-existing-link"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	javRecords := []models.Jav{{Code: "OLD-001", Title: "Old"}, {Code: "NEW-001", Title: "New"}}
	if err := gdb.Create(&javRecords).Error; err != nil {
		t.Fatalf("create JAV records: %v", err)
	}
	oldJav, newJav := javRecords[0], javRecords[1]
	video := models.Video{
		Fingerprint:       "atomic-existing-link",
		JavScrapeOverride: models.JavScrapeOverrideManualPrefix + oldJav.Code,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	loc, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "movie.mp4", now)
	if err != nil {
		t.Fatalf("create video location: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).Where("id = ?", loc.ID).Update("jav_id", oldJav.ID).Error; err != nil {
		t.Fatalf("link old JAV: %v", err)
	}
	if err := gdb.Exec(`
		CREATE TRIGGER fail_existing_link_override
		BEFORE UPDATE OF jav_scrape_override ON video
		BEGIN
			SELECT RAISE(ABORT, 'forced override failure');
		END
	`).Error; err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}

	if _, err := deps.store.LinkVideoLocationsToExistingJav(ctx, newJav.Code, video.ID); err == nil {
		t.Fatal("expected override update failure")
	}

	var storedVideo models.Video
	if err := gdb.First(&storedVideo, video.ID).Error; err != nil {
		t.Fatalf("reload video: %v", err)
	}
	if storedVideo.JavScrapeOverride != video.JavScrapeOverride {
		t.Fatalf("override changed after rollback: got %q want %q", storedVideo.JavScrapeOverride, video.JavScrapeOverride)
	}
	var storedLocation models.VideoLocation
	if err := gdb.First(&storedLocation, loc.ID).Error; err != nil {
		t.Fatalf("reload video location: %v", err)
	}
	if storedLocation.JavID == nil || *storedLocation.JavID != oldJav.ID {
		t.Fatalf("JAV link changed after rollback: got %#v want %d", storedLocation.JavID, oldJav.ID)
	}
}

func TestSaveJavInfoPersistsUncensoredState(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	save := func(info *metadata.JavInfo) {
		t.Helper()
		if err := gdb.Transaction(func(tx *gorm.DB) error {
			_, err := saveJavInfoTx(tx, info, now)
			return err
		}); err != nil {
			t.Fatalf("save jav info: %v", err)
		}
	}
	assertState := func(code string, want *bool) {
		t.Helper()
		var rec models.Jav
		if err := gdb.Where("code = ?", code).First(&rec).Error; err != nil {
			t.Fatalf("load jav %s: %v", code, err)
		}
		if want == nil {
			if rec.IsUncensored != nil {
				t.Fatalf("%s is_uncensored = %v, want nil", code, *rec.IsUncensored)
			}
			return
		}
		if rec.IsUncensored == nil || *rec.IsUncensored != *want {
			t.Fatalf("%s is_uncensored = %v, want %v", code, rec.IsUncensored, *want)
		}
	}

	uncensored := true
	censored := false
	save(&metadata.JavInfo{Code: "UNC-001", Title: "Uncensored", IsUncensored: &uncensored, Provider: metadata.ProviderJavBus})
	save(&metadata.JavInfo{Code: "CEN-001", Title: "Censored", IsUncensored: &censored, Provider: metadata.ProviderJavBus})
	save(&metadata.JavInfo{Code: "UNK-001", Title: "Unknown", Provider: metadata.ProviderJavBus})

	assertState("UNC-001", &uncensored)
	assertState("CEN-001", &censored)
	assertState("UNK-001", nil)

	save(&metadata.JavInfo{Code: "UNC-001", Title: "Unknown refresh", Provider: metadata.ProviderJavBus})
	assertState("UNC-001", &uncensored)

	for _, code := range []string{"UNC-001", "CEN-001"} {
		save(&metadata.JavInfo{Code: code, Title: "Manual unknown", Provider: metadata.ProviderManualScrape})
		assertState(code, nil)
	}

	var unknownRec models.Jav
	if err := gdb.Where("code = ?", "UNK-001").First(&unknownRec).Error; err != nil {
		t.Fatalf("load unknown jav: %v", err)
	}
	if err := deps.store.UpdateJavIsUncensoredIfUnknown(ctx, unknownRec.ID, uncensored); err != nil {
		t.Fatalf("update unknown is_uncensored: %v", err)
	}
	assertState("UNK-001", &uncensored)
	if err := deps.store.UpdateJavIsUncensoredIfUnknown(ctx, unknownRec.ID, censored); err != nil {
		t.Fatalf("update known is_uncensored: %v", err)
	}
	assertState("UNK-001", &uncensored)
}

func TestSaveJavInfoReplacesOnlyCurrentProviderTags(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	now := time.Unix(1710000000, 0).UTC()

	save := func(info *metadata.JavInfo) {
		t.Helper()
		if err := gdb.Transaction(func(tx *gorm.DB) error {
			_, err := saveJavInfoTx(tx, info, now)
			return err
		}); err != nil {
			t.Fatalf("save jav info: %v", err)
		}
	}

	save(&metadata.JavInfo{
		Code:     "TAG-001",
		Title:    "Initial metadata",
		Tags:     []string{"Drama", "Featured Actress"},
		Provider: metadata.ProviderJavBus,
	})

	var javRec models.Jav
	if err := gdb.Where("code = ?", "TAG-001").First(&javRec).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	englishTag := models.JavTag{Name: "Plot Based"}
	userTag := models.JavTag{Name: "Favorite", IsUser: true}
	if err := gdb.Create(&englishTag).Error; err != nil {
		t.Fatalf("create english tag: %v", err)
	}
	if err := gdb.Create(&userTag).Error; err != nil {
		t.Fatalf("create user tag: %v", err)
	}
	if err := gdb.Create(&[]models.JavTagMap{
		{JavID: javRec.ID, JavTagID: englishTag.ID, Provider: int(metadata.ProviderJavDatabase)},
		{JavID: javRec.ID, JavTagID: userTag.ID, Provider: int(metadata.ProviderUser)},
	}).Error; err != nil {
		t.Fatalf("create extra tag maps: %v", err)
	}

	save(&metadata.JavInfo{
		Code:     "TAG-001",
		Title:    "Refreshed metadata",
		Tags:     []string{"Cosplay"},
		Provider: metadata.ProviderJavBus,
	})

	assertJavTagMaps(t, gdb, "TAG-001", map[string]int{
		"Cosplay":    int(metadata.ProviderJavBus),
		"Plot Based": int(metadata.ProviderJavDatabase),
		"Favorite":   int(metadata.ProviderUser),
	})
}

func TestJavMenuTagsAreVisible(t *testing.T) {
	deps := newTestDependencies()
	openTestDB(deps, t)
	ctx := context.Background()

	saved, err := deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "JMENU-001",
		Title:    "JavMenu metadata",
		Tags:     []string{"美少女", "接吻"},
		Provider: metadata.ProviderJavMenu,
	})
	if err != nil {
		t.Fatalf("SaveJavInfo: %v", err)
	}

	got, err := deps.store.GetJav(ctx, saved.ID, nil)
	if err != nil {
		t.Fatalf("GetJav: %v", err)
	}
	if len(got.Tags) != 2 || got.Tags[0].Name != "接吻" || got.Tags[1].Name != "美少女" {
		t.Fatalf("unexpected JavMenu tags: %#v", got.Tags)
	}
	for _, tag := range got.Tags {
		if tag.Provider != int(metadata.ProviderJavMenu) {
			t.Fatalf("unexpected JavMenu tag provider: %#v", tag)
		}
	}
}

func TestUserJavTagNameDoesNotModifyScrapedTag(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	category := models.JavTagCategory{Name: "主题"}
	if err := gdb.Create(&category).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	scraped := models.JavTag{Name: "Shared Name"}
	user := models.JavTag{Name: "Shared Name", IsUser: true, CategoryID: &category.ID}
	if err := gdb.Create(&scraped).Error; err != nil {
		t.Fatalf("create scraped tag: %v", err)
	}
	if err := gdb.Create(&user).Error; err != nil {
		t.Fatalf("create user tag: %v", err)
	}
	javRec := models.Jav{Code: "USR-001", Title: "User Tag", FetchedAt: now}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	if err := gdb.Create(&[]models.JavTagMap{
		{JavID: javRec.ID, JavTagID: scraped.ID, Provider: int(metadata.ProviderJavBus), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: user.ID, Provider: int(metadata.ProviderUser), CreatedAt: now},
	}).Error; err != nil {
		t.Fatalf("create tag maps: %v", err)
	}

	if err := deps.store.RenameJavTag(ctx, user.ID, "Renamed User"); err != nil {
		t.Fatalf("RenameJavTag user: %v", err)
	}
	var scrapedAfter models.JavTag
	if err := gdb.First(&scrapedAfter, scraped.ID).Error; err != nil {
		t.Fatalf("load scraped tag: %v", err)
	}
	if scrapedAfter.Name != "Shared Name" || scrapedAfter.IsUser {
		t.Fatalf("scraped tag was modified: %#v", scrapedAfter)
	}
	var userAfter models.JavTag
	if err := gdb.First(&userAfter, user.ID).Error; err != nil {
		t.Fatalf("load user tag: %v", err)
	}
	if userAfter.Name != "Renamed User" || !userAfter.IsUser || userAfter.CategoryID != nil {
		t.Fatalf("user tag was not renamed correctly: %#v", userAfter)
	}
}

func TestEnsureJavTagsTraditionalizesAndDeduplicatesScrapedNames(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()

	tags, err := ensureJavTagsTx(
		gdb,
		[]string{" 无码 ", "無碼", "女优", "女優"},
		metadata.ProviderJavBus,
	)
	if err != nil {
		t.Fatalf("ensure scraped JAV tags: %v", err)
	}
	if len(tags) != 2 || tags[0].Name != "無碼" || tags[1].Name != "女優" {
		t.Fatalf("canonical scraped tags = %#v, want 無碼 and 女優", tags)
	}

	repeated, err := ensureJavTagsTx(gdb, []string{"无码", "女优"}, metadata.ProviderManualScrape)
	if err != nil {
		t.Fatalf("ensure repeated scraped JAV tags: %v", err)
	}
	if len(repeated) != 2 || repeated[0].ID != tags[0].ID || repeated[1].ID != tags[1].ID {
		t.Fatalf("repeated scraped tags = %#v, want existing IDs %#v", repeated, tags)
	}

	userTag, err := deps.store.CreateJavTag(ctx, "女优")
	if err != nil {
		t.Fatalf("create simplified user JAV tag: %v", err)
	}
	if userTag.Name != "女优" || !userTag.IsUser {
		t.Fatalf("user JAV tag was canonicalized: %#v", userTag)
	}

	var scrapedCount int64
	if err := gdb.Model(&models.JavTag{}).Where("is_user = ?", false).Count(&scrapedCount).Error; err != nil {
		t.Fatalf("count scraped JAV tags: %v", err)
	}
	if scrapedCount != 2 {
		t.Fatalf("scraped JAV tag count = %d, want 2", scrapedCount)
	}
}

func TestCreatedUserJavTagAppearsWithZeroCount(t *testing.T) {
	deps := newTestDependencies()
	openTestDB(deps, t)
	ctx := context.Background()

	created, err := deps.store.CreateJavTag(ctx, "Empty User Tag")
	if err != nil {
		t.Fatalf("CreateJavTag: %v", err)
	}

	tags, err := deps.store.ListJavTags(ctx, nil)
	if err != nil {
		t.Fatalf("ListJavTags: %v", err)
	}
	for _, tag := range tags {
		if tag.ID != created.ID {
			continue
		}
		if tag.Name != "Empty User Tag" || tag.Provider != int(metadata.ProviderUser) || tag.Count != 0 {
			t.Fatalf("unexpected created tag row: %#v", tag)
		}
		return
	}
	t.Fatalf("created user tag not listed: %#v", tags)
}

func TestOrganizeJavTagCategoriesMatchesTraditionalAndSimplifiedNames(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	oldCategory := models.JavTagCategory{Name: "旧分类"}
	if err := gdb.Create(&oldCategory).Error; err != nil {
		t.Fatalf("create old category: %v", err)
	}
	tags := []models.JavTag{
		{Name: "觸手"},
		{Name: "制服", IsUser: true},
		{Name: "未知", CategoryID: &oldCategory.ID},
	}
	if err := gdb.Create(&tags).Error; err != nil {
		t.Fatalf("create tags: %v", err)
	}

	result, err := deps.store.OrganizeJavTagCategories(ctx, []metadata.GenreCategory{
		{Name: "触手", Category: "主題"},
		{Name: "制服", Category: "服裝"},
	})
	if err != nil {
		t.Fatalf("OrganizeJavTagCategories: %v", err)
	}
	if result.RemoteTagCount != 2 || result.MatchedTagCount != 2 || result.UpdatedTagCount != 2 || result.UnmatchedTagCount != 1 {
		t.Fatalf("unexpected organize result: %#v", result)
	}

	var got []models.JavTag
	if err := gdb.Preload("Category").Order("id").Find(&got).Error; err != nil {
		t.Fatalf("load tags: %v", err)
	}
	wantCategories := []string{"主题", "服装", "旧分类"}
	for i, want := range wantCategories {
		categoryName := ""
		if got[i].Category != nil {
			categoryName = got[i].Category.Name
		}
		if categoryName != want {
			t.Errorf("tag %q category = %q, want %q", got[i].Name, categoryName, want)
		}
	}

	listed, err := deps.store.ListJavTags(ctx, nil)
	if err != nil {
		t.Fatalf("ListJavTags: %v", err)
	}
	for _, tag := range listed {
		if tag.ID == tags[1].ID && tag.Category != "服装" {
			t.Fatalf("listed user tag category = %q, want 服装", tag.Category)
		}
	}
}

func TestManageAndAssignJavTagCategories(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	tags := []models.JavTag{
		{Name: "Category Tag A"},
		{Name: "Category Tag B", IsUser: true},
	}
	if err := gdb.Create(&tags).Error; err != nil {
		t.Fatalf("create tags: %v", err)
	}

	category, err := deps.store.CreateJavTagCategory(ctx, " 自定义 ")
	if err != nil {
		t.Fatalf("CreateJavTagCategory: %v", err)
	}
	if category.Name != "自定义" {
		t.Fatalf("created category name = %q, want 自定义", category.Name)
	}
	if category.SortOrder != 0 {
		t.Fatalf("created category sort order = %d, want 0", category.SortOrder)
	}
	if _, err := deps.store.CreateJavTagCategory(ctx, "自定义"); err == nil {
		t.Fatal("expected duplicate category error")
	}
	secondCategory, err := deps.store.CreateJavTagCategory(ctx, "第二个分类")
	if err != nil {
		t.Fatalf("create second category: %v", err)
	}
	if secondCategory.SortOrder != 1 {
		t.Fatalf("second category sort order = %d, want 1", secondCategory.SortOrder)
	}
	if err := deps.store.ReorderJavTagCategories(ctx, []int64{secondCategory.ID, 0, category.ID}); err != nil {
		t.Fatalf("ReorderJavTagCategories: %v", err)
	}
	if err := deps.store.ReorderJavTagCategories(ctx, []int64{secondCategory.ID, category.ID}); err == nil {
		t.Fatal("expected reorder without virtual default category to fail")
	}

	if err := deps.store.AssignJavTagsCategory(ctx, []int64{tags[0].ID, tags[1].ID}, &category.ID); err != nil {
		t.Fatalf("AssignJavTagsCategory: %v", err)
	}
	var assigned int64
	if err := gdb.Model(&models.JavTag{}).Where("category_id = ?", category.ID).Count(&assigned).Error; err != nil {
		t.Fatalf("count assigned tags: %v", err)
	}
	if assigned != 2 {
		t.Fatalf("assigned tag count = %d, want 2", assigned)
	}

	if err := deps.store.RenameJavTagCategory(ctx, category.ID, "已修改"); err != nil {
		t.Fatalf("RenameJavTagCategory: %v", err)
	}
	categories, err := deps.store.ListJavTagCategories(ctx)
	if err != nil {
		t.Fatalf("ListJavTagCategories: %v", err)
	}
	if len(categories) != 2 || categories[0].ID != secondCategory.ID || categories[1].Name != "已修改" {
		t.Fatalf("unexpected categories: %#v", categories)
	}
	if categories[0].SortOrder != 0 || categories[1].SortOrder != 2 {
		t.Fatalf("unexpected category sort orders: %#v", categories)
	}

	if err := deps.store.AssignJavTagsCategory(ctx, []int64{tags[0].ID}, nil); err != nil {
		t.Fatalf("unassign tag category: %v", err)
	}
	if err := deps.store.DeleteJavTagCategory(ctx, category.ID); err != nil {
		t.Fatalf("DeleteJavTagCategory: %v", err)
	}
	var categorized int64
	if err := gdb.Model(&models.JavTag{}).Where("category_id IS NOT NULL").Count(&categorized).Error; err != nil {
		t.Fatalf("count categorized tags: %v", err)
	}
	if categorized != 0 {
		t.Fatalf("categorized tag count after delete = %d, want 0", categorized)
	}
}

func TestDeleteJavTagCategoryPreservesVirtualDefaultPosition(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()

	categoryA, err := deps.store.CreateJavTagCategory(ctx, "A")
	if err != nil {
		t.Fatalf("create category A: %v", err)
	}
	categoryB, err := deps.store.CreateJavTagCategory(ctx, "B")
	if err != nil {
		t.Fatalf("create category B: %v", err)
	}
	categoryC, err := deps.store.CreateJavTagCategory(ctx, "C")
	if err != nil {
		t.Fatalf("create category C: %v", err)
	}
	if err := deps.store.ReorderJavTagCategories(ctx, []int64{categoryA.ID, categoryB.ID, 0, categoryC.ID}); err != nil {
		t.Fatalf("reorder categories: %v", err)
	}

	if err := deps.store.DeleteJavTagCategory(ctx, categoryA.ID); err != nil {
		t.Fatalf("delete category A: %v", err)
	}
	var categories []models.JavTagCategory
	if err := gdb.Order("sort_order, id").Find(&categories).Error; err != nil {
		t.Fatalf("list categories after delete: %v", err)
	}
	if len(categories) != 2 {
		t.Fatalf("category count after delete = %d, want 2", len(categories))
	}
	if categories[0].ID != categoryB.ID || categories[0].SortOrder != 0 {
		t.Fatalf("category B after delete = %#v, want sort order 0", categories[0])
	}
	if categories[1].ID != categoryC.ID || categories[1].SortOrder != 2 {
		t.Fatalf("category C after delete = %#v, want sort order 2", categories[1])
	}
	if got := javTagCategoryOrderWithDefault(categories); !reflect.DeepEqual(got, []int64{categoryB.ID, 0, categoryC.ID}) {
		t.Fatalf("category order after delete = %v, want [B default C]", got)
	}
}

func TestAttachVisibleJavTagsIncludesSimplifiedName(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()

	javRec := models.Jav{Code: "TAG-ZH-001", Title: "Traditional tag"}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	tag := models.JavTag{Name: "無碼"}
	if err := gdb.Create(&tag).Error; err != nil {
		t.Fatalf("create tag: %v", err)
	}
	if err := gdb.Create(&models.JavTagMap{
		JavID:     javRec.ID,
		JavTagID:  tag.ID,
		Provider:  int(metadata.ProviderJavBus),
		CreatedAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("create tag map: %v", err)
	}

	items := []models.Jav{{ID: javRec.ID}}
	if err := deps.store.attachVisibleJavTags(ctx, items); err != nil {
		t.Fatalf("attachVisibleJavTags: %v", err)
	}
	if len(items[0].Tags) != 1 {
		t.Fatalf("attached tags = %#v, want one", items[0].Tags)
	}
	if items[0].Tags[0].Name != "無碼" || items[0].Tags[0].SimplifiedName != "无码" {
		t.Fatalf("unexpected tag names: %#v", items[0].Tags[0])
	}
}

func TestJavTagsFilterOutEnglishProviders(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	javRec := models.Jav{Code: "LANG-001", Title: "Language Tags", FetchedAt: now}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	javRec2 := models.Jav{Code: "LANG-002", Title: "Language Tags 2", FetchedAt: now}
	if err := gdb.Create(&javRec2).Error; err != nil {
		t.Fatalf("create jav 2: %v", err)
	}
	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "lang-001.mp4", Filename: "lang-001.mp4", Fingerprint: "fp-lang-001", JavID: int64Ptr(javRec.ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "lang-002.mp4", Filename: "lang-002.mp4", Fingerprint: "fp-lang-002", JavID: int64Ptr(javRec2.ID), ModifiedAt: now},
	}
	if err := gdb.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, gdb, videos...)

	tags := []models.JavTag{
		{Name: "Shared"},
		{Name: "JavDB Only"},
		{Name: "JavDB API Only"},
		{Name: "Avmoo Only"},
		{Name: "Avsox Only"},
		{Name: "JavMenu Only"},
		{Name: "JPHoo Only"},
		{Name: "Manual Only"},
		{Name: "English Only"},
		{Name: "TPDB Only"},
		{Name: "User Only", IsUser: true},
	}
	if err := gdb.Create(&tags).Error; err != nil {
		t.Fatalf("create tags: %v", err)
	}
	byName := map[string]models.JavTag{}
	for _, tag := range tags {
		byName[tag.Name] = tag
	}
	maps := []models.JavTagMap{
		{JavID: javRec.ID, JavTagID: byName["Shared"].ID, Provider: int(metadata.ProviderJavBus), CreatedAt: now},
		{JavID: javRec2.ID, JavTagID: byName["Shared"].ID, Provider: int(metadata.ProviderJavDB), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["JavDB Only"].ID, Provider: int(metadata.ProviderJavDB), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["JavDB API Only"].ID, Provider: int(metadata.ProviderJavDBAPI), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["Avmoo Only"].ID, Provider: int(metadata.ProviderAvmoo), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["Avsox Only"].ID, Provider: int(metadata.ProviderAvsox), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["JavMenu Only"].ID, Provider: int(metadata.ProviderJavMenu), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["JPHoo Only"].ID, Provider: int(metadata.ProviderJPHoo), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["Manual Only"].ID, Provider: int(metadata.ProviderManualScrape), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["English Only"].ID, Provider: int(metadata.ProviderJavDatabase), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["TPDB Only"].ID, Provider: int(metadata.ProviderThePornDB), CreatedAt: now},
		{JavID: javRec.ID, JavTagID: byName["User Only"].ID, Provider: int(metadata.ProviderUser), CreatedAt: now},
	}
	if err := gdb.Create(&maps).Error; err != nil {
		t.Fatalf("create tag maps: %v", err)
	}

	zhTags, err := deps.store.ListJavTags(ctx, nil)
	if err != nil {
		t.Fatalf("ListJavTags zh: %v", err)
	}
	assertJavTagProviderNames(t, zhTags, map[int][]string{
		int(metadata.ProviderJavBus): {"Avmoo Only", "Avsox Only", "JPHoo Only", "JavDB API Only", "JavDB Only", "JavMenu Only", "Manual Only", "Shared"},
		int(metadata.ProviderUser):   {"User Only"},
	})
	assertJavTagCounts(t, zhTags, map[string]int64{
		"Shared":         2,
		"JavDB Only":     1,
		"JavDB API Only": 1,
		"Avmoo Only":     1,
		"Avsox Only":     1,
		"JavMenu Only":   1,
		"JPHoo Only":     1,
		"Manual Only":    1,
		"User Only":      1,
	})
	items, total, err := deps.store.SearchJav(ctx, nil, []int64{byName["JavDB Only"].ID}, "", "code", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav zh tag: %v", err)
	}
	if total != 1 || len(items) != 1 || len(items[0].Tags) != 9 {
		t.Fatalf("unexpected zh search result: total=%d items=%#v", total, items)
	}

}

func TestSaveAndUpdateJavStudioAndSeries(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	if err := gdb.Transaction(func(tx *gorm.DB) error {
		_, err := saveJavInfoTx(tx, &metadata.JavInfo{
			Code:     "STU-001",
			Title:    "Studio metadata",
			Studio:   "Idea Pocket",
			Series:   "Beautiful Girl Series",
			Provider: metadata.ProviderManualScrape,
		}, now)
		return err
	}); err != nil {
		t.Fatalf("save jav info: %v", err)
	}
	assertJavStudio(t, gdb, "STU-001", "Idea Pocket")
	assertJavSeries(t, gdb, "STU-001", "Beautiful Girl Series")

	plainJav := models.Jav{Code: "STU-002", Title: "Missing studio", FetchedAt: now}
	if err := gdb.Create(&plainJav).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	if err := deps.store.UpdateJavStudio(ctx, plainJav.ID, "S1 No. 1 Style"); err != nil {
		t.Fatalf("update jav studio: %v", err)
	}
	assertJavStudio(t, gdb, "STU-002", "S1 No. 1 Style")
	if err := deps.store.UpdateJavSeries(ctx, plainJav.ID, "中年オヤジ"); err != nil {
		t.Fatalf("update jav series: %v", err)
	}
	assertJavSeries(t, gdb, "STU-002", "中年オヤジ")
	var updatedJav models.Jav
	if err := gdb.Preload("Series").Where("code = ?", "STU-002").First(&updatedJav).Error; err != nil {
		t.Fatalf("load updated jav: %v", err)
	}
	if updatedJav.StudioID == nil || updatedJav.Series == nil || updatedJav.Series.StudioID == nil || *updatedJav.Series.StudioID != *updatedJav.StudioID {
		t.Fatalf("series studio was not initialized from jav studio: %#v", updatedJav.Series)
	}
}

func TestMissingOnlyJavMetadataUpdatesDoNotOverwriteExistingValues(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	studio := models.JavStudio{Name: "Existing Studio"}
	series := models.JavSeries{Name: "Existing Series"}
	if err := gdb.Create(&studio).Error; err != nil {
		t.Fatalf("create studio: %v", err)
	}
	if err := gdb.Create(&series).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}

	existing := models.Jav{
		Code: "MISSUP-001", ReleaseUnix: now.Unix(),
		Title:     "Existing Title",
		StudioID:  &studio.ID,
		SeriesID:  &series.ID,
		FetchedAt: now,
	}
	if err := gdb.Create(&existing).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	updated, err := deps.store.UpdateJavStudioIfMissing(ctx, existing.ID, "Replacement Studio")
	if err != nil {
		t.Fatalf("update missing studio: %v", err)
	}
	if updated {
		t.Fatal("UpdateJavStudioIfMissing should not update an existing studio")
	}
	updated, err = deps.store.UpdateJavSeriesIfMissing(ctx, enrichmentItem(existing), "Replacement Series")
	if err != nil {
		t.Fatalf("update missing series: %v", err)
	}
	if updated {
		t.Fatal("UpdateJavSeriesIfMissing should not update an existing series")
	}

	var got models.Jav
	if err := gdb.Preload("Studio").Preload("Series").Where("code = ?", existing.Code).First(&got).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	if got.Title != "Existing Title" || got.Studio == nil || got.Studio.Name != "Existing Studio" || got.Series == nil || got.Series.Name != "Existing Series" {
		t.Fatalf("existing values were overwritten: %#v", got)
	}
	var replacementCount int64
	if err := gdb.Model(&models.JavStudio{}).Where("name = ?", "Replacement Studio").Count(&replacementCount).Error; err != nil {
		t.Fatalf("count replacement studio: %v", err)
	}
	if replacementCount != 0 {
		t.Fatalf("replacement studio should not be created, got %d", replacementCount)
	}
	if err := gdb.Model(&models.JavSeries{}).Where("name = ?", "Replacement Series").Count(&replacementCount).Error; err != nil {
		t.Fatalf("count replacement series: %v", err)
	}
	if replacementCount != 0 {
		t.Fatalf("replacement series should not be created, got %d", replacementCount)
	}
}

func TestMissingOnlyJavMetadataUpdatesFillEmptyValues(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	item := models.Jav{Code: "MISSUP-002", ReleaseUnix: now.Unix(), FetchedAt: now}
	if err := gdb.Create(&item).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	updated, err := deps.store.UpdateJavStudioIfMissing(ctx, item.ID, "Filled Studio")
	if err != nil {
		t.Fatalf("update missing studio: %v", err)
	}
	if !updated {
		t.Fatal("UpdateJavStudioIfMissing should fill an empty studio")
	}
	updated, err = deps.store.UpdateJavSeriesIfMissing(ctx, enrichmentItem(item), "Filled Series")
	if err != nil {
		t.Fatalf("update missing series: %v", err)
	}
	if !updated {
		t.Fatal("UpdateJavSeriesIfMissing should fill an empty series")
	}

	var got models.Jav
	if err := gdb.Preload("Studio").Preload("Series").Where("code = ?", item.Code).First(&got).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	if got.Studio == nil || got.Studio.Name != "Filled Studio" || got.Series == nil || got.Series.Name != "Filled Series" {
		t.Fatalf("missing values were not filled: %#v", got)
	}
}

func TestListJavsNeedingStudioNames(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	english := models.JavStudio{Name: "English Studio"}
	local := models.JavStudio{Name: "本地片商"}
	for _, record := range []any{&english, &local} {
		if err := gdb.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	uncensored := true
	rows := []models.Jav{
		{Code: "MISSING-STUDIO"},
		{Code: "LOCAL-STUDIO", StudioID: &local.ID},
		{Code: "ENGLISH-STUDIO", StudioID: &english.ID},
		{Code: "UNCENSORED", IsUncensored: &uncensored},
		{Code: ""},
		{Code: "   "},
	}
	for i := range rows {
		rows[i].ReleaseUnix = 1704067200
	}
	rows = append(rows, models.Jav{Code: "NO-DATE"})
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	items, err := deps.store.ListJavsNeedingStudioNames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Code != "MISSING-STUDIO" || items[1].Code != "UNCENSORED" {
		t.Fatalf("unexpected candidates: %+v", items)
	}
	if items[0].IsUncensored != nil || items[1].IsUncensored == nil || !*items[1].IsUncensored {
		t.Fatalf("censor states not preserved: %+v", items)
	}
}

func TestListJavsMissingEnrichmentFields(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	uncensored := true
	censored := false

	studio := models.JavStudio{Name: "Studio A"}
	if err := gdb.Create(&studio).Error; err != nil {
		t.Fatalf("create studio: %v", err)
	}
	series := models.JavSeries{Name: "Series A", StudioID: &studio.ID}
	if err := gdb.Create(&series).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}

	rows := []models.Jav{
		{Code: "MISS-BOTH", IsUncensored: &uncensored, FetchedAt: now, CreatedAt: now},
		{Code: "MISS-STUDIO", IsUncensored: &uncensored, SeriesID: &series.ID, FetchedAt: now.Add(time.Second), CreatedAt: now.Add(time.Second)},
		{Code: "MISS-SERIES", IsUncensored: &uncensored, StudioID: &studio.ID, FetchedAt: now.Add(2 * time.Second), CreatedAt: now.Add(2 * time.Second)},
		{Code: "MISS-IDOLS", IsUncensored: &uncensored, StudioID: &studio.ID, SeriesID: &series.ID, FetchedAt: now.Add(3 * time.Second), CreatedAt: now.Add(3 * time.Second)},
		{Code: "HAVE-ALL", IsUncensored: &uncensored, StudioID: &studio.ID, SeriesID: &series.ID, FetchedAt: now.Add(4 * time.Second), CreatedAt: now.Add(4 * time.Second)},
		{Code: "CEN-MISS", IsUncensored: &censored, FetchedAt: now.Add(4 * time.Second), CreatedAt: now.Add(4 * time.Second)},
		{Code: "UNK-MISS", FetchedAt: now.Add(5 * time.Second), CreatedAt: now.Add(5 * time.Second)},
		{Code: "   ", IsUncensored: &uncensored, CreatedAt: now.Add(7 * time.Second)},
		{Code: "", IsUncensored: &uncensored, FetchedAt: now.Add(6 * time.Second), CreatedAt: now.Add(6 * time.Second)},
	}
	for i := range rows {
		rows[i].ReleaseUnix = 1704067200
	}
	rows = append(rows, models.Jav{Code: "NO-DATE"})
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatalf("create jav rows: %v", err)
	}
	haveAllIdol := models.JavIdol{Name: "Existing Idol"}
	if err := gdb.Create(&haveAllIdol).Error; err != nil {
		t.Fatalf("create idol: %v", err)
	}
	var studioOnly models.Jav
	if err := gdb.Where("code = ?", "MISS-STUDIO").First(&studioOnly).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&models.JavIdolMap{JavID: studioOnly.ID, JavIdolID: haveAllIdol.ID}).Error; err != nil {
		t.Fatal(err)
	}
	var haveAll models.Jav
	if err := gdb.Where("code = ?", "HAVE-ALL").First(&haveAll).Error; err != nil {
		t.Fatalf("load have all jav: %v", err)
	}
	if err := gdb.Create(&models.JavIdolMap{JavID: haveAll.ID, JavIdolID: haveAllIdol.ID}).Error; err != nil {
		t.Fatalf("create idol map: %v", err)
	}

	for _, tc := range []struct {
		name string
		list func(context.Context) ([]JavEnrichmentItem, error)
		want []string
	}{
		{"series", deps.store.ListJavsMissingSeries, []string{"MISS-BOTH", "MISS-SERIES", "CEN-MISS", "UNK-MISS"}},
		{"idols", deps.store.ListJavsMissingIdols, []string{"MISS-BOTH", "MISS-SERIES", "MISS-IDOLS", "CEN-MISS", "UNK-MISS"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, err := tc.list(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, item := range items {
				got = append(got, item.Code)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("codes=%v, want %v", got, tc.want)
			}
			if items[0].IsUncensored == nil || !*items[0].IsUncensored {
				t.Fatalf("uncensored state lost: %+v", items[0])
			}
			if items[len(items)-2].IsUncensored == nil || *items[len(items)-2].IsUncensored || items[len(items)-1].IsUncensored != nil {
				t.Fatalf("censor states lost: %+v", items)
			}
		})
	}
}

func TestUpdateMissingJavSeriesStudios(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	studioA := models.JavStudio{Name: "Studio A"}
	studioB := models.JavStudio{Name: "Studio B"}
	if err := gdb.Create(&[]models.JavStudio{studioA, studioB}).Error; err != nil {
		t.Fatalf("create studios: %v", err)
	}
	var studios []models.JavStudio
	if err := gdb.Order("name").Find(&studios).Error; err != nil {
		t.Fatalf("load studios: %v", err)
	}
	studioA = studios[0]
	studioB = studios[1]

	zhSeries := models.JavSeries{Name: "中文系列"}
	secondSeries := models.JavSeries{Name: "Second Series"}
	emptySeries := models.JavSeries{Name: "No Studio Series"}
	keptSeries := models.JavSeries{Name: "Kept Series", StudioID: &studioB.ID}
	if err := gdb.Create(&[]models.JavSeries{zhSeries, secondSeries, emptySeries, keptSeries}).Error; err != nil {
		t.Fatalf("create series: %v", err)
	}
	var series []models.JavSeries
	if err := gdb.Order("name").Find(&series).Error; err != nil {
		t.Fatalf("load series: %v", err)
	}
	byName := map[string]models.JavSeries{}
	for _, item := range series {
		byName[item.Name] = item
	}
	zhSeries = byName["中文系列"]
	secondSeries = byName["Second Series"]
	emptySeries = byName["No Studio Series"]
	keptSeries = byName["Kept Series"]

	javs := []models.Jav{
		{Code: "SER-001", StudioID: &studioA.ID, SeriesID: &zhSeries.ID, FetchedAt: now},
		{Code: "SER-002", StudioID: &studioB.ID, SeriesID: &secondSeries.ID, FetchedAt: now},
		{Code: "SER-003", SeriesID: &emptySeries.ID, FetchedAt: now},
		{Code: "SER-004", StudioID: &studioA.ID, SeriesID: &keptSeries.ID, FetchedAt: now},
	}
	if err := gdb.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}

	updated, err := deps.store.UpdateMissingJavSeriesStudios(ctx)
	if err != nil {
		t.Fatalf("update missing series studios: %v", err)
	}
	if updated != 2 {
		t.Fatalf("updated = %d, want 2", updated)
	}

	var got []models.JavSeries
	if err := gdb.Order("name").Find(&got).Error; err != nil {
		t.Fatalf("load updated series: %v", err)
	}
	gotByName := map[string]models.JavSeries{}
	for _, item := range got {
		gotByName[item.Name] = item
	}
	if gotByName["中文系列"].StudioID == nil || *gotByName["中文系列"].StudioID != studioA.ID {
		t.Fatalf("unexpected zh series studio: %#v", gotByName["中文系列"])
	}
	if gotByName["Second Series"].StudioID == nil || *gotByName["Second Series"].StudioID != studioB.ID {
		t.Fatalf("unexpected second series studio: %#v", gotByName["Second Series"])
	}
	if gotByName["No Studio Series"].StudioID != nil {
		t.Fatalf("unexpected empty series studio: %#v", gotByName["No Studio Series"])
	}
	if gotByName["Kept Series"].StudioID == nil || *gotByName["Kept Series"].StudioID != studioB.ID {
		t.Fatalf("unexpected kept series studio: %#v", gotByName["Kept Series"])
	}
}

func TestSetVideoLocationJavIDAllowsStaleNoop(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "noop.mp4",
		Filename:    "noop.mp4",
		Fingerprint: "fp-noop",
		DurationSec: 7200,
		ModifiedAt:  now,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	currentJav := models.Jav{Code: "NOOP-001", Title: "Current", FetchedAt: now}
	otherJav := models.Jav{Code: "NOOP-002", Title: "Other", FetchedAt: now}
	if err := gdb.Create(&currentJav).Error; err != nil {
		t.Fatalf("create current jav: %v", err)
	}
	if err := gdb.Create(&otherJav).Error; err != nil {
		t.Fatalf("create other jav: %v", err)
	}
	loc := models.VideoLocation{
		VideoID:      video.ID,
		DirectoryID:  dir.ID,
		RelativePath: "noop.mp4",
		ModifiedAt:   now,
		JavID:        int64Ptr(currentJav.ID),
	}
	if err := gdb.Create(&loc).Error; err != nil {
		t.Fatalf("create video location: %v", err)
	}

	staleUpdatedAt := now.Add(-time.Hour)
	if err := setVideoLocationJavIDTx(gdb, loc.ID, 0, currentJav.ID, staleUpdatedAt); err != nil {
		t.Fatalf("same jav id should be accepted as noop: %v", err)
	}
	if err := setVideoLocationJavIDTx(gdb, loc.ID, 0, otherJav.ID, staleUpdatedAt); err == nil {
		t.Fatal("different jav id with stale updated_at should fail")
	}
}

func TestSetVideoLocationJavIDForVideoAllowsStaleTimestampWhenUnlinked(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "stale.mp4",
		Filename:    "stale.mp4",
		Fingerprint: "fp-stale",
		DurationSec: 7200,
		ModifiedAt:  now,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	javRec := models.Jav{Code: "STALE-001", Title: "Stale", FetchedAt: now}
	if err := gdb.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	loc := models.VideoLocation{
		VideoID:      video.ID,
		DirectoryID:  dir.ID,
		RelativePath: "stale.mp4",
		ModifiedAt:   now,
		UpdatedAt:    now,
	}
	if err := gdb.Create(&loc).Error; err != nil {
		t.Fatalf("create video location: %v", err)
	}
	if err := gdb.Model(&models.VideoLocation{}).Where("id = ?", loc.ID).Update("updated_at", now.Add(time.Minute)).Error; err != nil {
		t.Fatalf("refresh video location updated_at: %v", err)
	}

	if err := setVideoLocationJavIDTx(gdb, loc.ID, video.ID, javRec.ID, now); err != nil {
		t.Fatalf("same video with stale updated_at should be linked: %v", err)
	}
	var got models.VideoLocation
	if err := gdb.First(&got, loc.ID).Error; err != nil {
		t.Fatalf("load video location: %v", err)
	}
	if got.JavID == nil || *got.JavID != javRec.ID {
		t.Fatalf("jav id not linked: %#v", got.JavID)
	}
}

func TestJavBindingUsesVideoLocationsAndCountsTagWorks(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := gdb.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "aaa-001.mp4",
		Filename:    "aaa-001.mp4",
		Fingerprint: "same-content-location-jav",
		DurationSec: 7200,
		ModifiedAt:  now,
	}
	if err := gdb.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}

	javA := models.Jav{Code: "AAA-001", Title: "A", FetchedAt: now}
	javB := models.Jav{Code: "BBB-001", Title: "B", FetchedAt: now}
	if err := gdb.Create(&javA).Error; err != nil {
		t.Fatalf("create jav a: %v", err)
	}
	if err := gdb.Create(&javB).Error; err != nil {
		t.Fatalf("create jav b: %v", err)
	}
	tag := models.JavTag{Name: "Location Count"}
	if err := gdb.Create(&tag).Error; err != nil {
		t.Fatalf("create jav tag: %v", err)
	}
	idol := models.JavIdol{Name: "Location Idol"}
	if err := gdb.Create(&idol).Error; err != nil {
		t.Fatalf("create idol: %v", err)
	}
	if err := gdb.Create(&[]models.JavTagMap{{JavID: javA.ID, JavTagID: tag.ID, Provider: int(metadata.ProviderJavBus)}}).Error; err != nil {
		t.Fatalf("create tag map: %v", err)
	}
	if err := gdb.Create(&[]models.JavIdolMap{
		{JavID: javA.ID, JavIdolID: idol.ID},
		{JavID: javB.ID, JavIdolID: idol.ID},
	}).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	locs := []models.VideoLocation{
		{VideoID: video.ID, DirectoryID: dir.ID, RelativePath: "aaa-001-a.mp4", ModifiedAt: now, JavID: int64Ptr(javA.ID)},
		{VideoID: video.ID, DirectoryID: dir.ID, RelativePath: "aaa-001-b.mp4", ModifiedAt: now.Add(time.Second), JavID: int64Ptr(javA.ID)},
		{VideoID: video.ID, DirectoryID: dir.ID, RelativePath: "bbb-001.mp4", ModifiedAt: now.Add(2 * time.Second), JavID: int64Ptr(javB.ID)},
	}
	if err := gdb.Create(&locs).Error; err != nil {
		t.Fatalf("create locations: %v", err)
	}

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "code", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected jav result size: len=%d total=%d", len(items), total)
	}
	byCode := map[string]models.Jav{}
	for _, item := range items {
		byCode[item.Code] = item
	}
	if got := len(byCode["AAA-001"].Videos); got != 2 {
		t.Fatalf("AAA-001 video locations = %d, want 2", got)
	}
	if got := len(byCode["BBB-001"].Videos); got != 1 {
		t.Fatalf("BBB-001 video locations = %d, want 1", got)
	}
	if byCode["AAA-001"].Videos[0].ID != video.ID || byCode["BBB-001"].Videos[0].ID != video.ID {
		t.Fatal("expected location-backed videos to keep the original video id")
	}

	tags, err := deps.store.ListJavTags(ctx, nil)
	if err != nil {
		t.Fatalf("ListJavTags: %v", err)
	}
	tagCounts := map[string]int64{}
	for _, item := range tags {
		tagCounts[item.Name] = item.Count
	}
	if tagCounts[tag.Name] != 1 {
		t.Fatalf("tag count = %d, want 1", tagCounts[tag.Name])
	}

	idols, _, err := deps.store.ListJavIdols(ctx, "", "work", 20, 0, nil, 0)
	if err != nil {
		t.Fatalf("ListJavIdols: %v", err)
	}
	if len(idols) != 1 || idols[0].ID != idol.ID {
		t.Fatalf("unexpected idols: %#v", idols)
	}
	if idols[0].WorkCount != 2 {
		t.Fatalf("idol work count = %d, want 2", idols[0].WorkCount)
	}
}

func TestGetJavIdolSummaryReturnsCoverCodeAndWorkCount(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	idol := models.JavIdol{Name: "Preview Idol"}
	if err := db.Create(&idol).Error; err != nil {
		t.Fatalf("create idol: %v", err)
	}

	soloJav := models.Jav{Code: "DDD-001", Title: "Solo Work", FetchedAt: now}
	groupJav := models.Jav{Code: "EEE-001", Title: "Group Work", FetchedAt: now}
	coIdol := models.JavIdol{Name: "Other Idol"}
	if err := db.Create(&soloJav).Error; err != nil {
		t.Fatalf("create solo jav: %v", err)
	}
	if err := db.Create(&groupJav).Error; err != nil {
		t.Fatalf("create group jav: %v", err)
	}
	if err := db.Create(&coIdol).Error; err != nil {
		t.Fatalf("create co idol: %v", err)
	}

	maps := []models.JavIdolMap{
		{JavID: soloJav.ID, JavIdolID: idol.ID},
		{JavID: groupJav.ID, JavIdolID: idol.ID},
		{JavID: groupJav.ID, JavIdolID: coIdol.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	videos := []models.Video{
		{
			DirectoryID: dir.ID,
			Path:        "solo-preview.mp4",
			Filename:    "solo-preview.mp4",
			Fingerprint: "fp-solo-preview",
			JavID:       int64Ptr(soloJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "group-preview.mp4",
			Filename:    "group-preview.mp4",
			Fingerprint: "fp-group-preview",
			JavID:       int64Ptr(groupJav.ID),
			ModifiedAt:  now,
		},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)
	extraLocation := models.VideoLocation{
		VideoID:      videos[0].ID,
		DirectoryID:  dir.ID,
		RelativePath: "solo-preview-copy.mp4",
		Filename:     "solo-preview-copy.mp4",
		ModifiedAt:   now.Add(time.Second),
		JavID:        int64Ptr(soloJav.ID),
	}
	if err := db.Create(&extraLocation).Error; err != nil {
		t.Fatalf("create extra location: %v", err)
	}

	item, err := deps.store.GetJavIdolSummary(ctx, idol.ID, nil)
	if err != nil {
		t.Fatalf("GetJavIdolSummary: %v", err)
	}
	if item.WorkCount != 2 {
		t.Fatalf("unexpected work count: got %d want 2", item.WorkCount)
	}
	if item.CoverCode != soloJav.Code {
		t.Fatalf("unexpected cover code: got %q want %q", item.CoverCode, soloJav.Code)
	}
}

func TestUpdateJavIdolCoverSelection(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	idol := models.JavIdol{Name: "Cover Idol"}
	coIdol := models.JavIdol{Name: "Co Idol"}
	otherIdol := models.JavIdol{Name: "Other Idol"}
	if err := db.Create(&[]models.JavIdol{idol, coIdol, otherIdol}).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}
	idol, coIdol, otherIdol = models.JavIdol{}, models.JavIdol{}, models.JavIdol{}
	if err := db.Where("name = ?", "Cover Idol").First(&idol).Error; err != nil {
		t.Fatalf("reload idol: %v", err)
	}
	if err := db.Where("name = ?", "Co Idol").First(&coIdol).Error; err != nil {
		t.Fatalf("reload co idol: %v", err)
	}
	if err := db.Where("name = ?", "Other Idol").First(&otherIdol).Error; err != nil {
		t.Fatalf("reload other idol: %v", err)
	}

	soloJav := models.Jav{Code: "COV-001", Title: "Solo Cover", ZhTitle: " 单人封面 ", FetchedAt: now}
	groupJav := models.Jav{Code: "COV-002", Title: "Group Cover", FetchedAt: now}
	otherJav := models.Jav{Code: "COV-003", Title: "Other Cover", FetchedAt: now}
	if err := db.Create(&[]models.Jav{soloJav, groupJav, otherJav}).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	soloJav, groupJav, otherJav = models.Jav{}, models.Jav{}, models.Jav{}
	if err := db.Where("code = ?", "COV-001").First(&soloJav).Error; err != nil {
		t.Fatalf("reload solo jav: %v", err)
	}
	if err := db.Where("code = ?", "COV-002").First(&groupJav).Error; err != nil {
		t.Fatalf("reload group jav: %v", err)
	}
	if err := db.Where("code = ?", "COV-003").First(&otherJav).Error; err != nil {
		t.Fatalf("reload other jav: %v", err)
	}

	maps := []models.JavIdolMap{
		{JavID: soloJav.ID, JavIdolID: idol.ID},
		{JavID: groupJav.ID, JavIdolID: idol.ID},
		{JavID: groupJav.ID, JavIdolID: coIdol.ID},
		{JavID: otherJav.ID, JavIdolID: otherIdol.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "cov-001.mp4", Filename: "cov-001.mp4", Fingerprint: "fp-cov-001", JavID: int64Ptr(soloJav.ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "cov-002.mp4", Filename: "cov-002.mp4", Fingerprint: "fp-cov-002", JavID: int64Ptr(groupJav.ID), ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "cov-003.mp4", Filename: "cov-003.mp4", Fingerprint: "fp-cov-003", JavID: int64Ptr(otherJav.ID), ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	options, err := deps.store.ListIdolCoverOptions(ctx, idol.ID, nil)
	if err != nil {
		t.Fatalf("ListIdolCoverOptions: %v", err)
	}
	if len(options) != 2 {
		t.Fatalf("unexpected cover options: %#v", options)
	}
	if options[0].Code != soloJav.Code || !options[0].Solo {
		t.Fatalf("unexpected first option: %#v", options[0])
	}
	if options[1].Code != groupJav.Code || options[1].Solo {
		t.Fatalf("unexpected second option: %#v", options[1])
	}
	if options[0].Title != soloJav.Title || options[0].ZhTitle != "单人封面" {
		t.Fatalf("translated cover option should include both titles: %#v", options[0])
	}
	if options[1].Title != groupJav.Title || options[1].ZhTitle != "" {
		t.Fatalf("untranslated cover option should retain its original title: %#v", options[1])
	}

	item, err := deps.store.UpdateJavIdolCoverSelection(ctx, idol.ID, groupJav.ID, 0.25, nil)
	if err != nil {
		t.Fatalf("UpdateJavIdolCoverSelection: %v", err)
	}
	if item.CoverJavID == nil || *item.CoverJavID != groupJav.ID {
		t.Fatalf("unexpected cover jav id: %#v want %d", item.CoverJavID, groupJav.ID)
	}
	if item.CoverCode != groupJav.Code {
		t.Fatalf("unexpected cover code: got %q want %q", item.CoverCode, groupJav.Code)
	}
	if item.CoverCropLeft != 0.25 {
		t.Fatalf("unexpected crop left: got %v want 0.25", item.CoverCropLeft)
	}

	if _, err := deps.store.UpdateJavIdolCoverSelection(ctx, idol.ID, otherJav.ID, 0.2, nil); err == nil {
		t.Fatalf("expected invalid cover jav error")
	}

	item, err = deps.store.UpdateJavIdolCoverSelection(ctx, idol.ID, 0, 0, nil)
	if err != nil {
		t.Fatalf("reset cover selection: %v", err)
	}
	if item.CoverJavID != nil {
		t.Fatalf("cover jav id after reset = %#v, want nil", item.CoverJavID)
	}
	if item.CoverCode != soloJav.Code {
		t.Fatalf("cover code after reset = %q, want %q", item.CoverCode, soloJav.Code)
	}
	if item.CoverCropLeft != 0.53 {
		t.Fatalf("crop left after reset = %v, want 0.53", item.CoverCropLeft)
	}
}

func TestSearchJavSortByVideoCount(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	create := func(row any) {
		t.Helper()
		if err := database.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	dirs := []models.Directory{{Path: "/first"}, {Path: "/second"}, {Path: "/disabled", IsDelete: true}}
	movies := []models.Jav{{Code: "ABC-001"}, {Code: "ABC-002"}, {Code: "ABC-003"}}
	create(&dirs)
	create(&movies)
	// The first movie has two locations for the same video. Both appear on its card.
	for index, locations := range [][]int{{0, 0}, {0, 1, 1}, {0, 2, 2, 2}} {
		video := models.Video{Fingerprint: movies[index].Code}
		create(&video)
		for number, dir := range locations {
			name := fmt.Sprintf("%s-%d.mp4", movies[index].Code, number)
			create(&models.VideoLocation{VideoID: video.ID, JavID: &movies[index].ID, DirectoryID: dirs[dir].ID, Filename: name, RelativePath: name})
		}
	}
	for _, tc := range []struct {
		sort        string
		directories []int64
		offset      int
		wantCode    string
		wantCount   int
	}{
		{"video_count", nil, 0, "ABC-002", 3},
		{"video_count", nil, 1, "ABC-001", 2},
		{"video_count_asc", nil, 0, "ABC-003", 1},
		{"video_count", []int64{dirs[0].ID}, 0, "ABC-001", 2},
	} {
		items, total, err := deps.store.SearchJav(t.Context(), nil, nil, "", tc.sort, 1, tc.offset, nil, tc.directories)
		if err != nil || total != 3 || len(items) != 1 {
			t.Fatalf("%+v: len=%d total=%d err=%v", tc, len(items), total, err)
		}
		if items[0].Code != tc.wantCode || len(items[0].Videos) != tc.wantCount {
			t.Errorf("%+v: got %s with %d videos", tc, items[0].Code, len(items[0].Videos))
		}
	}
}

func TestSearchJavSortByDurationDesc(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	shortJav := models.Jav{
		Code:        "FFF-001",
		Title:       "Short",
		DurationMin: 90,
		FetchedAt:   now,
	}
	longJav := models.Jav{
		Code:        "GGG-001",
		Title:       "Long",
		DurationMin: 180,
		FetchedAt:   now,
	}
	if err := db.Create(&shortJav).Error; err != nil {
		t.Fatalf("create short jav: %v", err)
	}
	if err := db.Create(&longJav).Error; err != nil {
		t.Fatalf("create long jav: %v", err)
	}

	videos := []models.Video{
		{
			DirectoryID: dir.ID,
			Path:        "short.mp4",
			Filename:    "short.mp4",
			Fingerprint: "fp-short",
			JavID:       int64Ptr(shortJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "long.mp4",
			Filename:    "long.mp4",
			Fingerprint: "fp-long",
			JavID:       int64Ptr(longJav.ID),
			ModifiedAt:  now,
		},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.SearchJav(ctx, nil, nil, "", "duration", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav: %v", err)
	}
	if total != 2 {
		t.Fatalf("unexpected total: got %d want 2", total)
	}
	if len(items) != 2 {
		t.Fatalf("unexpected item count: got %d want 2", len(items))
	}
	if items[0].ID != longJav.ID {
		t.Fatalf("unexpected first jav: got %d want %d", items[0].ID, longJav.ID)
	}
	if items[1].ID != shortJav.ID {
		t.Fatalf("unexpected second jav: got %d want %d", items[1].ID, shortJav.ID)
	}

	items, total, err = deps.store.SearchJav(ctx, nil, nil, "", "duration_asc", 20, 0, nil, nil)
	if err != nil {
		t.Fatalf("SearchJav duration_asc: %v", err)
	}
	if total != 2 {
		t.Fatalf("unexpected asc total: got %d want 2", total)
	}
	if len(items) != 2 {
		t.Fatalf("unexpected asc item count: got %d want 2", len(items))
	}
	if items[0].ID != shortJav.ID {
		t.Fatalf("unexpected asc first jav: got %d want %d", items[0].ID, shortJav.ID)
	}
	if items[1].ID != longJav.ID {
		t.Fatalf("unexpected asc second jav: got %d want %d", items[1].ID, longJav.ID)
	}
}

func TestListJavIdolsSortByAgeDirections(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	oldBirth := time.Date(1988, 1, 1, 0, 0, 0, 0, time.UTC)
	youngBirth := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	oldIdol := models.JavIdol{Name: "Old Idol", BirthDate: &oldBirth}
	youngIdol := models.JavIdol{Name: "Young Idol", BirthDate: &youngBirth}
	if err := db.Create(&oldIdol).Error; err != nil {
		t.Fatalf("create old idol: %v", err)
	}
	if err := db.Create(&youngIdol).Error; err != nil {
		t.Fatalf("create young idol: %v", err)
	}

	oldJav := models.Jav{Code: "HHH-001", Title: "Old Solo", FetchedAt: now}
	youngJav := models.Jav{Code: "III-001", Title: "Young Solo", FetchedAt: now}
	if err := db.Create(&oldJav).Error; err != nil {
		t.Fatalf("create old jav: %v", err)
	}
	if err := db.Create(&youngJav).Error; err != nil {
		t.Fatalf("create young jav: %v", err)
	}

	maps := []models.JavIdolMap{
		{JavID: oldJav.ID, JavIdolID: oldIdol.ID},
		{JavID: youngJav.ID, JavIdolID: youngIdol.ID},
	}
	if err := db.Create(&maps).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	videos := []models.Video{
		{
			DirectoryID: dir.ID,
			Path:        "old.mp4",
			Filename:    "old.mp4",
			Fingerprint: "fp-old",
			JavID:       int64Ptr(oldJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "young.mp4",
			Filename:    "young.mp4",
			Fingerprint: "fp-young",
			JavID:       int64Ptr(youngJav.ID),
			ModifiedAt:  now,
		},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.ListJavIdols(ctx, "", "birth", 20, 0, nil, 0)
	if err != nil {
		t.Fatalf("ListJavIdols birth: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected birth result size: len=%d total=%d", len(items), total)
	}
	if items[0].ID != youngIdol.ID {
		t.Fatalf("unexpected birth first idol: got %d want %d", items[0].ID, youngIdol.ID)
	}

	items, total, err = deps.store.ListJavIdols(ctx, "", "birth_asc", 20, 0, nil, 0)
	if err != nil {
		t.Fatalf("ListJavIdols birth_asc: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected birth_asc result size: len=%d total=%d", len(items), total)
	}
	if items[0].ID != oldIdol.ID {
		t.Fatalf("unexpected birth_asc first idol: got %d want %d", items[0].ID, oldIdol.ID)
	}
}

func TestListJavIdolsFiltersProfileRanges(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Now().UTC()
	targetBirth := now.AddDate(-30, -1, 0)
	outsideBirth := now.AddDate(-22, 0, 0)

	directory := models.Directory{Path: "/tmp/idol-profile-filters"}
	if err := database.Create(&directory).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	idols := []models.JavIdol{
		{
			Name:      "Matching Idol",
			HeightCM:  intPtr(165),
			BirthDate: &targetBirth,
			Bust:      intPtr(88),
			Waist:     intPtr(58),
			Hips:      intPtr(90),
			Cup:       intPtr(5),
		},
		{
			Name:      "Outside Idol",
			HeightCM:  intPtr(150),
			BirthDate: &outsideBirth,
			Bust:      intPtr(78),
			Waist:     intPtr(68),
			Hips:      intPtr(80),
			Cup:       intPtr(2),
		},
		{Name: "Missing Profile Idol"},
	}
	if err := database.Create(&idols).Error; err != nil {
		t.Fatalf("create idols: %v", err)
	}

	for index := range idols {
		javItem := models.Jav{
			Code:      fmt.Sprintf("FLT-%03d", index+1),
			Title:     idols[index].Name,
			FetchedAt: now,
		}
		if err := database.Create(&javItem).Error; err != nil {
			t.Fatalf("create jav %d: %v", index, err)
		}
		if err := database.Create(&models.JavIdolMap{JavID: javItem.ID, JavIdolID: idols[index].ID}).Error; err != nil {
			t.Fatalf("create idol map %d: %v", index, err)
		}
		video := models.Video{
			DirectoryID: directory.ID,
			Path:        fmt.Sprintf("idol-filter-%d.mp4", index),
			Filename:    fmt.Sprintf("idol-filter-%d.mp4", index),
			Fingerprint: fmt.Sprintf("idol-filter-fp-%d", index),
			JavID:       int64Ptr(javItem.ID),
			ModifiedAt:  now,
		}
		if err := database.Create(&video).Error; err != nil {
			t.Fatalf("create video %d: %v", index, err)
		}
		createVideoLocationsForVideos(t, database, video)
	}

	items, total, err := deps.store.ListJavIdols(ctx, "", "", 20, 0, nil, 0, JavIdolFilters{
		Height: JavIdolIntRange{Min: intPtr(160), Max: intPtr(170)},
		Age:    JavIdolIntRange{Min: intPtr(29), Max: intPtr(31)},
		Cup:    JavIdolIntRange{Min: intPtr(4), Max: intPtr(6)},
		Bust:   JavIdolIntRange{Min: intPtr(85), Max: intPtr(90)},
		Waist:  JavIdolIntRange{Min: intPtr(55), Max: intPtr(60)},
		Hips:   JavIdolIntRange{Min: intPtr(88), Max: intPtr(92)},
	})
	if err != nil {
		t.Fatalf("ListJavIdols filters: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != idols[0].ID {
		t.Fatalf("filtered idols = %#v total=%d, want only %d", items, total, idols[0].ID)
	}
}

func TestListJavIdolsSortByRecentDirections(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	oldIdol := models.JavIdol{Name: "Old Added Idol", CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)}
	newIdol := models.JavIdol{Name: "New Added Idol", CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)}
	if err := db.Create(&oldIdol).Error; err != nil {
		t.Fatalf("create old idol: %v", err)
	}
	if err := db.Create(&newIdol).Error; err != nil {
		t.Fatalf("create new idol: %v", err)
	}

	oldJav := models.Jav{Code: "RAD-001", Title: "Old Added Work", FetchedAt: now}
	newJav := models.Jav{Code: "RAD-002", Title: "New Added Work", FetchedAt: now}
	if err := db.Create(&oldJav).Error; err != nil {
		t.Fatalf("create old jav: %v", err)
	}
	if err := db.Create(&newJav).Error; err != nil {
		t.Fatalf("create new jav: %v", err)
	}

	if err := db.Create(&[]models.JavIdolMap{
		{JavID: oldJav.ID, JavIdolID: oldIdol.ID},
		{JavID: newJav.ID, JavIdolID: newIdol.ID},
	}).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}

	videos := []models.Video{
		{
			DirectoryID: dir.ID,
			Path:        "old-added.mp4",
			Filename:    "old-added.mp4",
			Fingerprint: "fp-old-added",
			JavID:       int64Ptr(oldJav.ID),
			ModifiedAt:  now,
		},
		{
			DirectoryID: dir.ID,
			Path:        "new-added.mp4",
			Filename:    "new-added.mp4",
			Fingerprint: "fp-new-added",
			JavID:       int64Ptr(newJav.ID),
			ModifiedAt:  now,
		},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	items, total, err := deps.store.ListJavIdols(ctx, "", "recent", 20, 0, nil, 0)
	if err != nil {
		t.Fatalf("ListJavIdols recent: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected recent result size: len=%d total=%d", len(items), total)
	}
	if items[0].ID != newIdol.ID {
		t.Fatalf("unexpected recent first idol: got %d want %d", items[0].ID, newIdol.ID)
	}

	items, total, err = deps.store.ListJavIdols(ctx, "", "recent_asc", 20, 0, nil, 0)
	if err != nil {
		t.Fatalf("ListJavIdols recent_asc: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected recent_asc result size: len=%d total=%d", len(items), total)
	}
	if items[0].ID != oldIdol.ID {
		t.Fatalf("unexpected recent_asc first idol: got %d want %d", items[0].ID, oldIdol.ID)
	}
}

func TestUpdateJavStudioProfileUpdatesAliasesAndResolvesScrapedName(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	studio := models.JavStudio{Name: "Old Studio"}
	if err := db.Create(&studio).Error; err != nil {
		t.Fatalf("create studio: %v", err)
	}
	javRec := models.Jav{Code: "STU-EDIT-001", Title: "Studio edit", StudioID: &studio.ID, FetchedAt: now}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	video := models.Video{
		DirectoryID: dir.ID,
		Path:        "stu-edit-001.mp4",
		Filename:    "stu-edit-001.mp4",
		Fingerprint: "fp-stu-edit-001",
		JavID:       &javRec.ID,
		ModifiedAt:  now,
	}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)

	updated, err := deps.store.UpdateJavStudioProfile(ctx, studio.ID, JavStudioUpdateInput{
		Name:    "Main Studio",
		Aliases: []string{"Alias Studio", "Main Studio", "Alias Studio"},
	}, nil)
	if err != nil {
		t.Fatalf("UpdateJavStudioProfile: %v", err)
	}
	if updated.Name != "Main Studio" {
		t.Fatalf("studio name = %q, want Main Studio", updated.Name)
	}
	if len(updated.Aliases) != 1 || updated.Aliases[0] != "Alias Studio" {
		t.Fatalf("studio aliases = %#v, want Alias Studio", updated.Aliases)
	}

	items, total, err := deps.store.ListJavStudios(ctx, "Alias Studio", "", 20, 0, nil)
	if err != nil {
		t.Fatalf("ListJavStudios by alias: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != studio.ID {
		t.Fatalf("unexpected studio alias search: total=%d items=%#v", total, items)
	}

	rec, err := deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "STU-EDIT-002",
		Title:    "Alias scraped studio",
		Studio:   "Alias Studio",
		Provider: metadata.ProviderJavBus,
	})
	if err != nil {
		t.Fatalf("SaveJavInfo alias: %v", err)
	}
	if updated, err := deps.store.UpdateJavStudioIfMissing(ctx, rec.ID, "Alias Studio"); err != nil || !updated {
		t.Fatalf("fill studio by alias: updated=%v err=%v", updated, err)
	}
	assertJavStudio(t, db, "STU-EDIT-002", "Main Studio")
}

func TestMergeJavStudiosMovesWorksSeriesFavoritesAndAliases(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	canonical := models.JavStudio{Name: "Main Studio"}
	source := models.JavStudio{Name: "Source Studio"}
	if err := db.Create(&canonical).Error; err != nil {
		t.Fatalf("create canonical studio: %v", err)
	}
	if err := db.Create(&source).Error; err != nil {
		t.Fatalf("create source studio: %v", err)
	}
	if err := db.Create(&models.JavStudioAlias{
		JavStudioID: source.ID,
		Alias:       "Legacy Source",
	}).Error; err != nil {
		t.Fatalf("create source alias: %v", err)
	}
	series := models.JavSeries{Name: "Source Series", StudioID: &source.ID}
	if err := db.Create(&series).Error; err != nil {
		t.Fatalf("create source series: %v", err)
	}
	javs := []models.Jav{
		{Code: "STU-MRG-001", Title: "Canonical work", StudioID: &canonical.ID, FetchedAt: now},
		{Code: "STU-MRG-002", Title: "Source work", StudioID: &source.ID, SeriesID: &series.ID, FetchedAt: now},
	}
	if err := db.Create(&javs).Error; err != nil {
		t.Fatalf("create javs: %v", err)
	}
	group := models.JavFavoriteGroup{Name: "Studio Favorites", EntityType: JavFavoriteEntityStudio}
	if err := db.Create(&group).Error; err != nil {
		t.Fatalf("create favorite group: %v", err)
	}
	if err := db.Create(&models.JavFavoriteMap{
		JavFavoriteGroupID: group.ID,
		EntityType:         JavFavoriteEntityStudio,
		EntityID:           source.ID,
		SortOrder:          7,
	}).Error; err != nil {
		t.Fatalf("create favorite map: %v", err)
	}
	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "stu-mrg-001.mp4", Filename: "stu-mrg-001.mp4", Fingerprint: "fp-stu-mrg-001", JavID: &javs[0].ID, ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "stu-mrg-002.mp4", Filename: "stu-mrg-002.mp4", Fingerprint: "fp-stu-mrg-002", JavID: &javs[1].ID, ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	preset := models.JavFilterPreset{Name: "Merged", Filters: models.JavPresetFilters{StudioID: &source.ID}}
	if err := db.Create(&preset).Error; err != nil {
		t.Fatal(err)
	}
	updated, err := deps.store.MergeJavStudios(ctx, canonical.ID, []int64{source.ID}, nil)
	if err != nil {
		t.Fatalf("MergeJavStudios: %v", err)
	}
	if err := db.First(&preset, preset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if preset.Filters.StudioID == nil || *preset.Filters.StudioID != canonical.ID {
		t.Fatalf("merged preset: %+v", preset.Filters)
	}
	if updated.ID != canonical.ID || updated.WorkCount != 2 {
		t.Fatalf("unexpected merged studio: %#v", updated)
	}
	if len(updated.Aliases) != 2 || updated.Aliases[0] != "Legacy Source" || updated.Aliases[1] != "Source Studio" {
		t.Fatalf("merged aliases = %#v", updated.Aliases)
	}

	var sourceCount int64
	if err := db.Model(&models.JavStudio{}).Where("id = ?", source.ID).Count(&sourceCount).Error; err != nil {
		t.Fatalf("count source studio: %v", err)
	}
	if sourceCount != 0 {
		t.Fatal("source studio still exists")
	}
	var movedJav models.Jav
	if err := db.Where("code = ?", "STU-MRG-002").First(&movedJav).Error; err != nil {
		t.Fatalf("load moved jav: %v", err)
	}
	if movedJav.StudioID == nil || *movedJav.StudioID != canonical.ID {
		t.Fatalf("moved jav studio id = %v, want %d", movedJav.StudioID, canonical.ID)
	}
	var movedSeries models.JavSeries
	if err := db.Where("id = ?", series.ID).First(&movedSeries).Error; err != nil {
		t.Fatalf("load moved series: %v", err)
	}
	if movedSeries.StudioID == nil || *movedSeries.StudioID != canonical.ID {
		t.Fatalf("moved series studio id = %v, want %d", movedSeries.StudioID, canonical.ID)
	}
	var favorite models.JavFavoriteMap
	if err := db.Where("entity_type = ? AND entity_id = ?", JavFavoriteEntityStudio, canonical.ID).First(&favorite).Error; err != nil {
		t.Fatalf("find moved favorite: %v", err)
	}
}

func TestMergeJavIdolsMovesRelationshipsAndAliases(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}

	canonical := models.JavIdol{Name: "Main Idol"}
	source := models.JavIdol{Name: "Alias Idol", RomanName: "Alias Roman", CoverCropLeft: 0.21}
	if err := db.Create(&canonical).Error; err != nil {
		t.Fatalf("create canonical idol: %v", err)
	}
	if err := db.Create(&source).Error; err != nil {
		t.Fatalf("create source idol: %v", err)
	}

	canonicalJav := models.Jav{Code: "MRG-001", Title: "Canonical Work", FetchedAt: now}
	sourceJav := models.Jav{Code: "MRG-002", Title: "Source Work", FetchedAt: now}
	if err := db.Create(&canonicalJav).Error; err != nil {
		t.Fatalf("create canonical jav: %v", err)
	}
	if err := db.Create(&sourceJav).Error; err != nil {
		t.Fatalf("create source jav: %v", err)
	}
	source.CoverJavID = &sourceJav.ID
	if err := db.Save(&source).Error; err != nil {
		t.Fatalf("save source cover: %v", err)
	}

	if err := db.Create(&[]models.JavIdolMap{
		{JavID: canonicalJav.ID, JavIdolID: canonical.ID},
		{JavID: sourceJav.ID, JavIdolID: source.ID},
	}).Error; err != nil {
		t.Fatalf("create idol maps: %v", err)
	}
	group := models.JavFavoriteGroup{Name: "Favorites", EntityType: JavFavoriteEntityIdol}
	if err := db.Create(&group).Error; err != nil {
		t.Fatalf("create favorite group: %v", err)
	}
	if err := db.Create(&models.JavFavoriteMap{
		JavFavoriteGroupID: group.ID,
		EntityType:         JavFavoriteEntityIdol,
		EntityID:           source.ID,
		SortOrder:          7,
	}).Error; err != nil {
		t.Fatalf("create favorite map: %v", err)
	}

	videos := []models.Video{
		{DirectoryID: dir.ID, Path: "mrg-001.mp4", Filename: "mrg-001.mp4", Fingerprint: "fp-mrg-001", JavID: &canonicalJav.ID, ModifiedAt: now},
		{DirectoryID: dir.ID, Path: "mrg-002.mp4", Filename: "mrg-002.mp4", Fingerprint: "fp-mrg-002", JavID: &sourceJav.ID, ModifiedAt: now},
	}
	if err := db.Create(&videos).Error; err != nil {
		t.Fatalf("create videos: %v", err)
	}
	createVideoLocationsForVideos(t, db, videos...)

	preset := models.JavFilterPreset{Name: "Merged", Filters: models.JavPresetFilters{IdolIDs: []int64{source.ID, canonical.ID}}}
	if err := db.Create(&preset).Error; err != nil {
		t.Fatal(err)
	}
	updated, err := deps.store.MergeJavIdols(ctx, canonical.ID, []int64{source.ID}, nil)
	if err != nil {
		t.Fatalf("MergeJavIdols: %v", err)
	}
	if err := db.First(&preset, preset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(preset.Filters.IdolIDs) != 1 || preset.Filters.IdolIDs[0] != canonical.ID {
		t.Fatalf("merged preset: %+v", preset.Filters)
	}
	if updated.ID != canonical.ID {
		t.Fatalf("merged idol id = %d, want %d", updated.ID, canonical.ID)
	}
	if updated.WorkCount != 2 {
		t.Fatalf("merged work count = %d, want 2", updated.WorkCount)
	}
	if updated.CoverJavID == nil || *updated.CoverJavID != sourceJav.ID {
		t.Fatalf("merged cover jav id = %v, want %d", updated.CoverJavID, sourceJav.ID)
	}

	var sourceCount int64
	if err := db.Model(&models.JavIdol{}).Where("id = ?", source.ID).Count(&sourceCount).Error; err != nil {
		t.Fatalf("count source idol: %v", err)
	}
	if sourceCount != 0 {
		t.Fatalf("source idol still exists")
	}
	assertJavIdolMaps(t, db, "MRG-002", map[string]bool{"Main Idol": false})

	var alias models.JavIdolAlias
	if err := db.Where("jav_idol_id = ? AND alias = ?", canonical.ID, "Alias Idol").First(&alias).Error; err != nil {
		t.Fatalf("find alias: %v", err)
	}
	var romanAliasCount int64
	if err := db.Model(&models.JavIdolAlias{}).
		Where("jav_idol_id = ? AND alias = ?", canonical.ID, "Alias Roman").
		Count(&romanAliasCount).Error; err != nil {
		t.Fatalf("count roman alias: %v", err)
	}
	if romanAliasCount != 0 {
		t.Fatalf("roman name was added as alias")
	}
	var favorite models.JavFavoriteMap
	if err := db.Where("entity_type = ? AND entity_id = ?", JavFavoriteEntityIdol, canonical.ID).First(&favorite).Error; err != nil {
		t.Fatalf("find moved favorite: %v", err)
	}
}

func TestMergeJavIdolsOnlyUsesSourceNameAsAlias(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	canonical := models.JavIdol{Name: "Main Idol"}
	source := models.JavIdol{
		Name:        "Alias Idol",
		ChineseName: "合并中文名",
	}
	if err := db.Create(&canonical).Error; err != nil {
		t.Fatalf("create canonical idol: %v", err)
	}
	if err := db.Create(&source).Error; err != nil {
		t.Fatalf("create source idol: %v", err)
	}
	sourceJav := models.Jav{Code: "EN-MRG-001", Title: "Source Work", FetchedAt: now}
	if err := db.Create(&sourceJav).Error; err != nil {
		t.Fatalf("create source jav: %v", err)
	}
	if err := db.Create(&models.JavIdolMap{JavID: sourceJav.ID, JavIdolID: source.ID}).Error; err != nil {
		t.Fatalf("create source idol map: %v", err)
	}
	video := models.Video{DirectoryID: dir.ID, Path: "en-mrg-001.mp4", Filename: "en-mrg-001.mp4", Fingerprint: "fp-en-mrg-001", JavID: &sourceJav.ID, ModifiedAt: now}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)

	if _, err := deps.store.MergeJavIdols(ctx, canonical.ID, []int64{source.ID}, nil); err != nil {
		t.Fatalf("MergeJavIdols: %v", err)
	}

	var nameAlias models.JavIdolAlias
	if err := db.Where("jav_idol_id = ? AND alias = ?", canonical.ID, "Alias Idol").First(&nameAlias).Error; err != nil {
		t.Fatalf("find name alias: %v", err)
	}
	var chineseAliasCount int64
	if err := db.Model(&models.JavIdolAlias{}).
		Where("jav_idol_id = ? AND alias = ?", canonical.ID, "合并中文名").
		Count(&chineseAliasCount).Error; err != nil {
		t.Fatalf("count chinese alias: %v", err)
	}
	if chineseAliasCount != 0 {
		t.Fatalf("chinese name was added as alias")
	}
}

func TestSaveJavInfoUsesIdolAliasInsteadOfCreatingDuplicate(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	idol := models.JavIdol{Name: "Main Idol"}
	if err := db.Create(&idol).Error; err != nil {
		t.Fatalf("create idol: %v", err)
	}
	if err := db.Create(&models.JavIdolAlias{JavIdolID: idol.ID, Alias: "Alias Idol"}).Error; err != nil {
		t.Fatalf("create alias: %v", err)
	}

	_, err := deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "ALS-001",
		Title:    "Alias Work",
		Actors:   []string{"Alias Idol"},
		Provider: metadata.ProviderJavBus,
	})
	if err != nil {
		t.Fatalf("SaveJavInfo: %v", err)
	}

	var count int64
	if err := db.Model(&models.JavIdol{}).Count(&count).Error; err != nil {
		t.Fatalf("count idols: %v", err)
	}
	if count != 1 {
		t.Fatalf("idol count = %d, want 1", count)
	}
	assertJavIdolMaps(t, db, "ALS-001", map[string]bool{"Main Idol": false})
}

func TestUpdateJavIdolUpdatesProfileAndAliases(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()
	now := time.Unix(1710000000, 0).UTC()
	birth := time.Date(1998, 4, 3, 0, 0, 0, 0, time.UTC)

	dir := models.Directory{Path: "/tmp/media"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("create directory: %v", err)
	}
	idol := models.JavIdol{Name: "Old Idol", HeightCM: intPtr(160)}
	if err := db.Create(&idol).Error; err != nil {
		t.Fatalf("create idol: %v", err)
	}
	if err := db.Create(&models.JavIdolAlias{JavIdolID: idol.ID, Alias: "Old Alias"}).Error; err != nil {
		t.Fatalf("create alias: %v", err)
	}
	javRec := models.Jav{Code: "EDT-001", Title: "Edit Work", FetchedAt: now}
	if err := db.Create(&javRec).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	if err := db.Create(&models.JavIdolMap{JavID: javRec.ID, JavIdolID: idol.ID}).Error; err != nil {
		t.Fatalf("create idol map: %v", err)
	}
	video := models.Video{DirectoryID: dir.ID, Path: "edt-001.mp4", Filename: "edt-001.mp4", Fingerprint: "fp-edt-001", JavID: &javRec.ID, ModifiedAt: now}
	if err := db.Create(&video).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}
	createVideoLocationsForVideos(t, db, video)

	updated, err := deps.store.UpdateJavIdol(ctx, idol.ID, JavIdolUpdateInput{
		Name:        "New Idol",
		RomanName:   "New Roman",
		ChineseName: "新女优",
		HeightCM:    nil,
		BirthDate:   &birth,
		Bust:        intPtr(88),
		Waist:       intPtr(57),
		Hips:        intPtr(86),
		Cup:         intPtr(5),
		Aliases:     []string{"New Alias", "New Idol", "New Alias"},
	}, nil)
	if err != nil {
		t.Fatalf("UpdateJavIdol: %v", err)
	}
	if updated.Name != "New Idol" || updated.RomanName != "New Roman" || updated.HeightCM != nil {
		t.Fatalf("unexpected updated idol: %#v", updated)
	}
	if updated.BirthDate == nil || !updated.BirthDate.Equal(birth) {
		t.Fatalf("birth date = %v, want %v", updated.BirthDate, birth)
	}
	if !reflect.DeepEqual(updated.Aliases, []string{"New Alias"}) {
		t.Fatalf("aliases = %#v, want New Alias", updated.Aliases)
	}

	profiles, err := deps.store.ListIdolsMissingProfile(ctx)
	if err != nil || len(profiles) != 1 || profiles[0].Name != updated.Name || !reflect.DeepEqual(profiles[0].Aliases, updated.Aliases) {
		t.Fatalf("profile lookup candidates = %#v, err = %v", profiles, err)
	}

	var oldAliasCount int64
	if err := db.Model(&models.JavIdolAlias{}).Where("alias = ?", "Old Alias").Count(&oldAliasCount).Error; err != nil {
		t.Fatalf("count old alias: %v", err)
	}
	if oldAliasCount != 0 {
		t.Fatalf("old alias still exists")
	}

	_, err = deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "EDT-002",
		Title:    "Alias Scraped Work",
		Actors:   []string{"New Alias"},
		Provider: metadata.ProviderJavBus,
	})
	if err != nil {
		t.Fatalf("SaveJavInfo alias: %v", err)
	}
	assertJavIdolMaps(t, db, "EDT-002", map[string]bool{"New Idol": false})
}

func TestSetJavSampleImagesIfEmpty(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	item := models.Jav{Code: "SAMPLE-001", Title: "Sample images"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}

	first, err := deps.store.SetJavSampleImagesIfEmpty(ctx, item.ID, models.JavSampleImages{
		{
			ThumbnailURL: " https://example.com/thumb-1.jpg ",
			DetailURL:    "https://example.com/detail-1.jpg",
		},
		{
			DetailURL: "https://example.com/detail-2.jpg",
		},
		{
			ThumbnailURL: "https://example.com/thumb-1.jpg",
			DetailURL:    "https://example.com/detail-1.jpg",
		},
	})
	if err != nil {
		t.Fatalf("SetJavSampleImagesIfEmpty first call: %v", err)
	}
	want := models.JavSampleImages{
		{
			ThumbnailURL: "https://example.com/thumb-1.jpg",
			DetailURL:    "https://example.com/detail-1.jpg",
		},
		{
			ThumbnailURL: "https://example.com/detail-2.jpg",
			DetailURL:    "https://example.com/detail-2.jpg",
		},
	}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first sample images = %#v, want %#v", first, want)
	}

	second, err := deps.store.SetJavSampleImagesIfEmpty(ctx, item.ID, models.JavSampleImages{
		{
			ThumbnailURL: "https://example.com/replacement-thumb.jpg",
			DetailURL:    "https://example.com/replacement-detail.jpg",
		},
	})
	if err != nil {
		t.Fatalf("SetJavSampleImagesIfEmpty second call: %v", err)
	}
	if !reflect.DeepEqual(second, want) {
		t.Fatalf("existing sample images were replaced: %#v", second)
	}

	var stored models.Jav
	if err := db.First(&stored, item.ID).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	if !reflect.DeepEqual(stored.SampleImages, want) {
		t.Fatalf("stored sample images = %#v, want %#v", stored.SampleImages, want)
	}

	refreshed, err := deps.store.SaveJavSampleImages(ctx, item.ID, want[1:], true)
	if err != nil || !reflect.DeepEqual(refreshed, want[1:]) {
		t.Fatalf("refresh returned %#v, err=%v", refreshed, err)
	}
}

func TestSaveJavInfoDoesNotWriteSampleImages(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	_, err := deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "SAMPLE-SCAN-001",
		Title:    "Scanned metadata",
		Provider: metadata.ProviderJavBus,
		SampleImages: []metadata.SampleImage{{
			ThumbnailURL: "https://provider.example/scanned-thumb.jpg",
			DetailURL:    "https://provider.example/scanned-detail.jpg",
		}},
	})
	if err != nil {
		t.Fatalf("SaveJavInfo create: %v", err)
	}

	var stored models.Jav
	if err := db.Where("code = ?", "SAMPLE-SCAN-001").First(&stored).Error; err != nil {
		t.Fatalf("load created jav: %v", err)
	}
	if len(stored.SampleImages) != 0 {
		t.Fatalf("provider sample images were persisted: %#v", stored.SampleImages)
	}

	want := models.JavSampleImages{{
		ThumbnailURL: "https://lazy.example/thumb.jpg",
		DetailURL:    "https://lazy.example/detail.jpg",
	}}
	if _, err := deps.store.SetJavSampleImagesIfEmpty(ctx, stored.ID, want); err != nil {
		t.Fatalf("SetJavSampleImagesIfEmpty: %v", err)
	}

	_, err = deps.store.SaveJavInfo(ctx, &metadata.JavInfo{
		Code:     "SAMPLE-SCAN-001",
		Title:    "Refreshed metadata",
		Provider: metadata.ProviderJavBus,
		SampleImages: []metadata.SampleImage{{
			ThumbnailURL: "https://provider.example/replacement-thumb.jpg",
			DetailURL:    "https://provider.example/replacement-detail.jpg",
		}},
	})
	if err != nil {
		t.Fatalf("SaveJavInfo update: %v", err)
	}

	stored = models.Jav{}
	if err := db.Where("code = ?", "SAMPLE-SCAN-001").First(&stored).Error; err != nil {
		t.Fatalf("load updated jav: %v", err)
	}
	if stored.Title != "Refreshed metadata" {
		t.Fatalf("title = %q, want refreshed metadata", stored.Title)
	}
	if !reflect.DeepEqual(stored.SampleImages, want) {
		t.Fatalf("resolved sample images were overwritten: %#v", stored.SampleImages)
	}
}

func TestMarkJavSampleImagesNotFound(t *testing.T) {
	deps := newTestDependencies()
	db := openTestDB(deps, t)
	ctx := context.Background()

	item := models.Jav{Code: "SAMPLE-MISS-001", Title: "Missing sample images"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create jav: %v", err)
	}
	if err := deps.store.MarkJavSampleImagesNotFound(ctx, item.ID); err != nil {
		t.Fatalf("MarkJavSampleImagesNotFound: %v", err)
	}

	var stored models.Jav
	if err := db.First(&stored, item.ID).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	if !stored.SampleImages.IsNotFound() {
		t.Fatalf("sample image sentinel was not stored: %#v", stored.SampleImages)
	}

	want := models.JavSampleImages{{
		ThumbnailURL: "https://example.com/thumb.jpg",
		DetailURL:    "https://example.com/detail.jpg",
	}}
	images, err := deps.store.SetJavSampleImagesIfEmpty(ctx, item.ID, want)
	if err != nil {
		t.Fatalf("SetJavSampleImagesIfEmpty: %v", err)
	}
	if !reflect.DeepEqual(images, want) {
		t.Fatalf("sample image sentinel was not replaced: %#v", images)
	}
	if err := db.First(&stored, item.ID).Error; err != nil {
		t.Fatalf("load jav: %v", err)
	}
	if !reflect.DeepEqual(stored.SampleImages, want) {
		t.Fatalf("stored sample images = %#v, want %#v", stored.SampleImages, want)
	}
}

func openTestDB(deps *testDependencies, t *testing.T) *gorm.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}

	deps.database = db
	deps.bindDatabase()

	t.Cleanup(func() {

		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func int64Ptr(v int64) *int64 {
	return &v
}

func intPtr(v int) *int {
	return &v
}

func assertJavIdolMaps(t *testing.T, db *gorm.DB, code string, want map[string]bool) {
	t.Helper()

	var rows []struct {
		Name string
	}
	if err := db.Table("jav_idol_map jim").
		Select("ji.name").
		Joins("JOIN jav j ON j.id = jim.jav_id").
		Joins("JOIN jav_idol ji ON ji.id = jim.jav_idol_id").
		Where("j.code = ?", code).
		Order("ji.name").
		Scan(&rows).Error; err != nil {
		t.Fatalf("list jav idol maps: %v", err)
	}
	if len(rows) != len(want) {
		t.Fatalf("unexpected idol map count: got %d want %d rows=%#v", len(rows), len(want), rows)
	}
	for _, row := range rows {
		_, ok := want[row.Name]
		if !ok {
			t.Fatalf("unexpected idol map row: %#v", row)
		}
	}
}

func assertJavTitle(t *testing.T, db *gorm.DB, code, wantTitle string) {
	t.Helper()

	var rec models.Jav
	if err := db.Where("code = ?", code).First(&rec).Error; err != nil {
		t.Fatalf("load jav %q: %v", code, err)
	}
	if rec.Title != wantTitle {
		t.Fatalf("unexpected title for %q: got %q want %q", code, rec.Title, wantTitle)
	}
}

func assertJavStudio(t *testing.T, db *gorm.DB, code, want string) {
	t.Helper()

	var rec models.Jav
	if err := db.Preload("Studio").Where("code = ?", code).First(&rec).Error; err != nil {
		t.Fatalf("load jav %q: %v", code, err)
	}
	if rec.Studio == nil {
		t.Fatalf("missing studio for %q", code)
	}
	if rec.Studio.Name != want {
		t.Fatalf("unexpected studio for %q: got %q want %q", code, rec.Studio.Name, want)
	}
}

func assertJavSeries(t *testing.T, db *gorm.DB, code, want string) {
	t.Helper()

	var rec models.Jav
	if err := db.Preload("Series").Where("code = ?", code).First(&rec).Error; err != nil {
		t.Fatalf("load jav %q: %v", code, err)
	}
	series := rec.Series
	if series == nil {
		t.Fatalf("expected series for %q", code)
	}
	if series.Name != want {
		t.Fatalf("unexpected series for %q: got %q want %q", code, series.Name, want)
	}
}

func assertJavIdolNames(t *testing.T, idols []models.JavIdol, want []string) {
	t.Helper()

	if len(idols) != len(want) {
		t.Fatalf("unexpected idol count: got %d want %d idols=%#v", len(idols), len(want), idols)
	}
	for i, name := range want {
		if idols[i].Name != name {
			t.Fatalf("unexpected idol at %d: got %q want %q", i, idols[i].Name, name)
		}
	}
}

func assertJavTagMaps(t *testing.T, db *gorm.DB, code string, want map[string]int) {
	t.Helper()

	var rows []struct {
		Name     string
		Provider int
	}
	if err := db.Table("jav_tag_map jtm").
		Select("jt.name, jtm.provider").
		Joins("JOIN jav j ON j.id = jtm.jav_id").
		Joins("JOIN jav_tag jt ON jt.id = jtm.jav_tag_id").
		Where("j.code = ?", code).
		Order("jt.name").
		Scan(&rows).Error; err != nil {
		t.Fatalf("list jav tag maps: %v", err)
	}
	if len(rows) != len(want) {
		t.Fatalf("unexpected tag map count: got %d want %d rows=%#v", len(rows), len(want), rows)
	}
	for _, row := range rows {
		wantProvider, ok := want[row.Name]
		if !ok {
			t.Fatalf("unexpected tag map row: %#v", row)
		}
		if row.Provider != wantProvider {
			t.Fatalf("unexpected provider for %q: got %d want %d", row.Name, row.Provider, wantProvider)
		}
	}
}

func assertJavTagProviderNames(t *testing.T, tags []JavTagCount, want map[int][]string) {
	t.Helper()

	got := map[int][]string{}
	for _, tag := range tags {
		got[tag.Provider] = append(got[tag.Provider], tag.Name)
	}
	if len(got) != len(want) {
		t.Fatalf("unexpected provider count: got=%#v want=%#v", got, want)
	}
	for provider, wantNames := range want {
		gotNames := got[provider]
		if len(gotNames) != len(wantNames) {
			t.Fatalf("unexpected names for provider %d: got=%#v want=%#v", provider, gotNames, wantNames)
		}
		for i, wantName := range wantNames {
			if gotNames[i] != wantName {
				t.Fatalf("unexpected name for provider %d at %d: got=%q want=%q all=%#v", provider, i, gotNames[i], wantName, got)
			}
		}
	}
}

func assertJavTagCounts(t *testing.T, tags []JavTagCount, want map[string]int64) {
	t.Helper()

	got := map[string]int64{}
	for _, tag := range tags {
		got[tag.Name] = tag.Count
	}
	for name, wantCount := range want {
		if got[name] != wantCount {
			t.Fatalf("unexpected count for %q: got=%d want=%d all=%#v", name, got[name], wantCount, got)
		}
	}
}

func assertSearchJavIdols(t *testing.T, items []models.Jav, total int64, want []string) {
	t.Helper()

	if total != 1 || len(items) != 1 {
		t.Fatalf("unexpected jav result size: len=%d total=%d", len(items), total)
	}
	if len(items[0].Idols) != len(want) {
		t.Fatalf("unexpected idol count: got %d want %d idols=%#v", len(items[0].Idols), len(want), items[0].Idols)
	}
	for i, name := range want {
		if items[0].Idols[i].Name != name {
			t.Fatalf("unexpected idol at %d: got %q want %q", i, items[0].Idols[i].Name, name)
		}
	}
}

func assertJavIdolSummaries(t *testing.T, items []JavIdolSummary, total int64, want []string) {
	t.Helper()

	if total != int64(len(want)) || len(items) != len(want) {
		t.Fatalf("unexpected idol result size: len=%d total=%d want=%d items=%#v", len(items), total, len(want), items)
	}
	for i, name := range want {
		if items[i].Name != name {
			t.Fatalf("unexpected idol at %d: got %q want %q", i, items[i].Name, name)
		}
	}
}

func TestEnrichmentDiscardsResultsAfterMovieEdit(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := t.Context()
	row := models.Jav{Code: "EDIT-001", ReleaseUnix: 1704067200}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		column string
		value  any
	}{
		{"release_unix", row.ReleaseUnix + 86400},
		{"code", "EDIT-002"},
		{"release_unix", int64(0)},
	} {
		t.Run(change.column, func(t *testing.T) {
			item := enrichmentItem(row)
			if err := gdb.Model(&row).Update(change.column, change.value).Error; err != nil {
				t.Fatal(err)
			}
			if updated, err := deps.store.UpdateJavSeriesIfMissing(ctx, item, "Old Series"); err != nil || updated {
				t.Fatalf("series updated=%t err=%v", updated, err)
			}
			if updated, err := deps.store.AppendJavIdolsIfMissingForProvider(ctx, item, []string{"Old Idol"}, metadata.ProviderJPHoo); err != nil || updated {
				t.Fatalf("idols updated=%t err=%v", updated, err)
			}
			if updated, err := deps.store.ReconcileJavStudioNames(ctx, item, []string{"Old Studio"}); err != nil || updated {
				t.Fatalf("studio updated=%t err=%v", updated, err)
			}
		})
	}
	for _, model := range []any{&models.JavSeries{}, &models.JavIdol{}, &models.JavStudio{}} {
		var count int64
		if err := gdb.Model(model).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("created stale %T count=%d err=%v", model, count, err)
		}
	}
}

func TestIdolProfileAddsOnlyUnambiguousAliases(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	idols := []models.JavIdol{{Name: "Primary"}, {Name: "Other"}}
	if err := database.Create(&idols).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Create(&models.JavIdolAlias{JavIdolID: idols[1].ID, Alias: "Taken"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Primary", false}, {"Other", false}, {"Taken", false}, {" かな ", true}, {"かな", false},
	} {
		updated, err := deps.store.UpdateIdolProfile(t.Context(), idols[0].ID, &metadata.ActressInfo{JapaneseName: tc.name})
		if err != nil || updated != tc.want {
			t.Fatalf("profile %q: updated=%v err=%v", tc.name, updated, err)
		}
	}
	got, err := deps.store.CreateJavIdol(t.Context(), "かな")
	if err != nil || got.ID != idols[0].ID {
		t.Fatalf("alias lookup: %#v, %v", got, err)
	}
}
