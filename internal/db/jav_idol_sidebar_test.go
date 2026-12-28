package db

import (
	"fmt"
	"slices"
	"testing"

	"gorm.io/gorm"
	"javboss/internal/models"
)

func TestListJavIdolSidebarReturnsVisibleRowsWithOneQuery(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	create := func(value any) {
		t.Helper()
		if err := database.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	idols := []models.JavIdol{
		{Name: "A zero"},
		{Name: "Z popular", ChineseName: "中文名", RomanName: "Roman Name"},
		{Name: "B one"},
		{Name: "C disabled"},
		{Name: "D deleted"},
		{Name: "Group only"},
	}
	create(&idols)
	create(&models.JavIdolAlias{JavIdolID: idols[1].ID, Alias: "Former Name"})
	create(&models.JavIdolAlias{JavIdolID: idols[1].ID, Alias: "かな"})
	create(&models.JavIdolAlias{JavIdolID: idols[1].ID, Alias: "三上悠亚"})
	dirs := []models.Directory{{Path: "/sidebar/active"}, {Path: "/sidebar/disabled"}, {Path: "/sidebar/deleted", IsDelete: true}}
	create(&dirs)
	if err := database.Model(&dirs[1]).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	works := []models.Jav{{Code: "SIDE-001"}, {Code: "SIDE-002"}, {Code: "SIDE-003"}, {Code: "SIDE-004"}, {Code: "SIDE-005"}}
	casts := [][2]int{{0, 1}, {0, 5}, {1, 1}, {2, 3}, {3, 4}, {4, 2}}
	locations := [][2]int{{0, 0}, {0, 0}, {1, 0}, {2, 1}, {3, 2}, {4, 0}}
	// Keep enough eligible idols to catch unintended pagination.
	for index := range 205 {
		idol := models.JavIdol{Name: fmt.Sprintf("Extra %03d", index)}
		create(&idol)
		idols = append(idols, idol)
		casts = append(casts, [2]int{len(works), len(idols) - 1})
		locations = append(locations, [2]int{len(works), 0})
		works = append(works, models.Jav{Code: fmt.Sprintf("EXTRA-%03d", index)})
	}
	for index := range works {
		create(&works[index])
	}
	for _, pair := range casts {
		create(&models.JavIdolMap{JavID: works[pair[0]].ID, JavIdolID: idols[pair[1]].ID})
	}
	for i, pair := range locations {
		video := models.Video{Fingerprint: fmt.Sprintf("sidebar-%d", i)}
		create(&video)
		create(&models.VideoLocation{
			VideoID: video.ID, DirectoryID: dirs[pair[1]].ID, JavID: &works[pair[0]].ID,
			RelativePath: fmt.Sprintf("video-%d.mp4", i), Filename: fmt.Sprintf("video-%d.mp4", i),
		})
	}

	groups := []models.JavFavoriteGroup{
		{Name: "Idols", EntityType: JavFavoriteEntityIdol},
		{Name: "Works", EntityType: JavFavoriteEntityJav},
	}
	create(&groups)
	create(&[]models.JavFavoriteMap{
		{JavFavoriteGroupID: groups[0].ID, EntityType: JavFavoriteEntityIdol, EntityID: idols[0].ID},
		{JavFavoriteGroupID: groups[0].ID, EntityType: JavFavoriteEntityIdol, EntityID: idols[1].ID},
		{JavFavoriteGroupID: groups[0].ID, EntityType: JavFavoriteEntityIdol, EntityID: idols[5].ID},
		{JavFavoriteGroupID: groups[1].ID, EntityType: JavFavoriteEntityJav, EntityID: works[0].ID},
	})

	queries := 0
	count := func(tx *gorm.DB) {
		// GORM also runs callbacks while building the joined subquery SQL.
		if !tx.DryRun {
			queries++
		}
	}
	if err := database.Callback().Query().After("gorm:query").Register("test:sidebar-query", count); err != nil {
		t.Fatal(err)
	}
	if err := database.Callback().Row().After("gorm:row").Register("test:sidebar-row", count); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		search  string
		groupID int64
		count   int
	}{
		{"", 0, 207}, {"Group only", 0, 0}, {"A zero", 0, 0}, {"C disabled", 0, 0}, {"D deleted", 0, 0}, {"中文名", 0, 1}, {"かな", 0, 1}, {"Roman Name", 0, 1}, {"Former Name", 0, 1}, {"not found", 0, 0},
		{"", groups[0].ID, 1}, {"Group only", groups[0].ID, 0}, {"A zero", groups[0].ID, 0}, {"Former Name", groups[0].ID, 1}, {"B one", groups[0].ID, 0},
		{"", groups[1].ID, 0},
	} {
		t.Run(fmt.Sprintf("group=%d/search=%s", tc.groupID, tc.search), func(t *testing.T) {
			queries = 0
			items, err := deps.store.ListJavIdolSidebar(t.Context(), tc.search, tc.groupID, true)
			if err != nil {
				t.Fatal(err)
			}
			if queries != 1 {
				t.Fatalf("executed %d queries, want 1", queries)
			}
			if items == nil || len(items) != tc.count {
				t.Fatalf("got %d rows, want %d non-nil rows", len(items), tc.count)
			}
			if len(items) > 0 && (items[0].ID != idols[1].ID || items[0].WorkCount != 2 || items[0].ChineseName != "中文名") {
				t.Fatalf("unexpected leading row: %+v", items[0])
			}
			if len(items) > 0 {
				terms := items[0].SearchTerms
				for _, term := range []string{"かな", "Roman Name", "Former Name", "三上悠亚", "sanshangyouya", "ssyy", "zhongwenming", "zwm"} {
					if !slices.Contains(terms, term) {
						t.Errorf("missing search term %q in %v", term, terms)
					}
				}
			}
			if tc.search == "" && tc.groupID == 0 {
				if items[1].ID != idols[2].ID || items[1].WorkCount != 1 {
					t.Fatalf("unexpected count/name order: %+v", items[:2])
				}
				for _, item := range items {
					if item.WorkCount <= 0 {
						t.Fatalf("idol without visible works: %+v", item)
					}
				}
			}
		})
	}
	items, err := deps.store.ListJavIdolSidebar(t.Context(), "", groups[0].ID, false)
	if err != nil || len(items) != 2 || items[1].ID != idols[5].ID || items[1].WorkCount != 1 {
		t.Fatalf("favorite group with solo filter off: %+v err=%v", items, err)
	}

}

func TestIdolSidebarSearchTerms(t *testing.T) {
	for _, tc := range []struct {
		name        string
		chineseName string
		extra       []string
		want        []string
	}{
		{"三上悠亜", "", nil, []string{"sanshangyouya", "ssyy"}},
		{"かな", "", []string{"Kana", "かな"}, []string{"Kana"}},
		{"三上悠亜", "三上悠亚", []string{"三上悠亜", "三上悠亚", "Mikami Yua"}, []string{"Mikami Yua", "sanshangyouya", "ssyy"}},
		{"Alice", "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := JavIdolSidebarItem{Name: tc.name, ChineseName: tc.chineseName}
			item.addSearchTerms(tc.extra, make(map[rune]string))
			if !slices.Equal(item.SearchTerms, tc.want) {
				t.Errorf("search terms = %v, want %v", item.SearchTerms, tc.want)
			}
		})
	}
}
