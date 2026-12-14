package db

import (
	"context"
	"testing"

	"javboss/internal/models"
)

func TestReconcileJavStudioNames(t *testing.T) {
	deps := newTestDependencies()
	for _, tc := range []struct {
		name, current, want string
		names               []string
	}{
		{"fill English", "", "English Studio", []string{"日本語", " English Studio "}},
		{"English first", "", "English Studio", []string{"English Studio", "日本語"}},
		{"fill local", "", "一本道", []string{"", " 一本道 "}},
		{"English conflict", "", "", []string{"First Studio", "Second Studio"}},
		{"local conflict", "", "", []string{"カリビアンコム", "一本道"}},
		{"keep local", "元の片商", "元の片商", []string{"English Studio"}},
		{"deduplicate", "", "English Studio", []string{"", " ", " English Studio ", "English Studio"}},
		{"keep existing English", "Stable Studio", "Stable Studio", []string{"Different Studio"}},
		{"empty results", "", "", []string{"", " "}},
		{"accented Latin", "", "Café Studio", []string{"片商", "Café Studio"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gdb := openTestDB(deps, t)
			row := models.Jav{Code: "STUDIO-001", ReleaseUnix: 1704067200}
			if tc.current != "" {
				studio := models.JavStudio{Name: tc.current}
				if err := gdb.Create(&studio).Error; err != nil {
					t.Fatal(err)
				}
				row.StudioID = &studio.ID
			}
			if err := gdb.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			updated, err := deps.store.ReconcileJavStudioNames(t.Context(), enrichmentItem(row), tc.names)
			if err != nil || updated != (tc.want != "" && tc.current == "") {
				t.Fatalf("updated=%v err=%v", updated, err)
			}
			if tc.want != "" {
				assertJavStudio(t, gdb, row.Code, tc.want)
			}
			var aliases, studios int64
			if err := gdb.Model(&models.JavStudioAlias{}).Count(&aliases).Error; err != nil || aliases != 0 {
				t.Fatalf("aliases=%d err=%v", aliases, err)
			}
			wantCount := int64(0)
			if tc.want != "" {
				wantCount = 1
			}
			if err := gdb.Model(&models.JavStudio{}).Count(&studios).Error; err != nil || studios != wantCount {
				t.Fatalf("studios=%d err=%v", studios, err)
			}
			if err := gdb.First(&row, row.ID).Error; err != nil {
				t.Fatal(err)
			}
			if updated, err := deps.store.ReconcileJavStudioNames(context.Background(), enrichmentItem(row), tc.names); err != nil || updated {
				t.Fatalf("repeat updated=%v err=%v", updated, err)
			}
		})
	}
}

func TestReconcileJavStudioNamesPreservesRelationships(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	local := models.JavStudio{Name: "元の片商"}
	canonical := models.JavStudio{Name: "Stable English"}
	other := models.JavStudio{Name: "Other English"}
	for _, studio := range []*models.JavStudio{&local, &canonical, &other} {
		if err := gdb.Create(studio).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []models.JavStudioAlias{
		{JavStudioID: canonical.ID, Alias: "Provider English"},
		{JavStudioID: local.ID, Alias: "旧別名"},
		{JavStudioID: other.ID, Alias: "Other Alias"},
	} {
		if err := gdb.Create(&alias).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows := []models.Jav{{Code: "ONE-001", ReleaseUnix: 1704067200, StudioID: &local.ID}, {Code: "TWO-001", StudioID: &other.ID}}
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	series := models.JavSeries{Name: "Series", StudioID: &local.ID}
	group := models.JavFavoriteGroup{Name: "Favorites", EntityType: JavFavoriteEntityStudio}
	for _, record := range []any{&series, &group} {
		if err := gdb.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	favorite := models.JavFavoriteMap{JavFavoriteGroupID: group.ID, EntityType: JavFavoriteEntityStudio, EntityID: other.ID, SortOrder: 7}
	if err := gdb.Create(&favorite).Error; err != nil {
		t.Fatal(err)
	}
	if updated, err := deps.store.ReconcileJavStudioNames(ctx, enrichmentItem(rows[0]), []string{"Provider English", "Other English", "元の片商", "New Alias"}); err != nil || updated {
		t.Fatalf("updated=%v err=%v", updated, err)
	}
	assertJavStudio(t, gdb, rows[0].Code, local.Name)
	assertJavStudio(t, gdb, rows[1].Code, other.Name)
	var gotSeries models.JavSeries
	if err := gdb.First(&gotSeries, series.ID).Error; err != nil || gotSeries.StudioID == nil || *gotSeries.StudioID != local.ID {
		t.Fatalf("series=%+v err=%v", gotSeries, err)
	}
	var gotFavorite models.JavFavoriteMap
	if err := gdb.First(&gotFavorite).Error; err != nil || gotFavorite.EntityID != other.ID {
		t.Fatalf("favorite=%+v err=%v", gotFavorite, err)
	}
	var aliases []models.JavStudioAlias
	if err := gdb.Order("id").Find(&aliases).Error; err != nil || len(aliases) != 3 || aliases[0].JavStudioID != canonical.ID || aliases[1].JavStudioID != local.ID || aliases[2].JavStudioID != other.ID {
		t.Fatalf("aliases=%+v err=%v", aliases, err)
	}
}

func TestReconcileJavStudioNamesUsesExistingAliasesWithoutRenaming(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	studio := models.JavStudio{Name: "1Pondo"}
	if err := gdb.Create(&studio).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&models.JavStudioAlias{JavStudioID: studio.ID, Alias: "一本道"}).Error; err != nil {
		t.Fatal(err)
	}
	row := models.Jav{Code: "STUDIO-001", ReleaseUnix: 1704067200}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := deps.store.ReconcileJavStudioNames(context.Background(), enrichmentItem(row), []string{"一本道"}); err != nil {
		t.Fatal(err)
	}
	assertJavStudio(t, gdb, row.Code, "1Pondo")
	var aliases []models.JavStudioAlias
	if err := gdb.Find(&aliases).Error; err != nil || len(aliases) != 1 || aliases[0].Alias != "一本道" {
		t.Fatalf("aliases=%+v err=%v", aliases, err)
	}
}

func TestStudioConflictRequiresSharedIdentity(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	studio := models.JavStudio{Name: "1Pondo"}
	if err := gdb.Create(&studio).Error; err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"一本道", "いっぽんどう"} {
		if err := gdb.Create(&models.JavStudioAlias{JavStudioID: studio.ID, Alias: alias}).Error; err != nil {
			t.Fatal(err)
		}
	}
	row := models.Jav{Code: "053026_001", ReleaseUnix: 1780099200}
	if err := gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"一本道", "カリビアンコム"}, {"カリビアンコム", "一本道"}} {
		if updated, err := deps.store.ReconcileJavStudioNames(t.Context(), enrichmentItem(row), names); err != nil || updated {
			t.Fatalf("conflict updated=%v err=%v", updated, err)
		}
	}
	if updated, err := deps.store.ReconcileJavStudioNames(t.Context(), enrichmentItem(row), []string{"一本道", "いっぽんどう"}); err != nil || !updated {
		t.Fatalf("shared aliases updated=%v err=%v", updated, err)
	}
	assertJavStudio(t, gdb, row.Code, studio.Name)
}
