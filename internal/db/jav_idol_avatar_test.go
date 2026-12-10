package db

import (
	"reflect"
	"testing"
	"time"

	"javboss/internal/models"
)

func TestListIdolAvatarCandidatesIncludesCompleteProfilesAndAliasesWithoutWorks(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	value, birthday := 1, time.Now()
	idol := models.JavIdol{
		Name: "Primary", JapaneseName: "日文名", ChineseName: "中文名", RomanName: "Roman",
		HeightCM: &value, BirthDate: &birthday, Bust: &value, Waist: &value, Hips: &value, Cup: &value,
	}
	if err := database.Create(&idol).Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alias", " primary ", "日文名"} {
		if err := database.Create(&models.JavIdolAlias{JavIdolID: idol.ID, Alias: name}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Create(&models.JavIdol{Name: "No profile"}).Error; err != nil {
		t.Fatal(err)
	}
	got, err := deps.store.ListIdolAvatarCandidates(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []JavIdolAvatarCandidate{
		{ID: idol.ID, Names: []string{"日文名", "Primary", "Alias", "中文名", "Roman"}},
		{ID: idol.ID + 1, Names: []string{"No profile"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %#v, want %#v", got, want)
	}
}
