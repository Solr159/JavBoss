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
		Name: "Primary", ChineseName: "中文名", RomanName: "Roman",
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
		{ID: idol.ID, Names: []string{"Primary", "Alias", "日文名", "中文名", "Roman"}},
		{ID: idol.ID + 1, Names: []string{"No profile"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %#v, want %#v", got, want)
	}
}

func TestListIdolAvatarCandidatesOrdersByVisibleWorkCount(t *testing.T) {
	deps := newTestDependencies()
	database := openTestDB(deps, t)
	create := func(value any) {
		t.Helper()
		if err := database.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	idols := []models.JavIdol{{Name: "None"}, {Name: "Z"}, {Name: "A"}, {Name: "Most"}}
	works := []models.Jav{{Code: "AVT-001"}, {Code: "AVT-002"}, {Code: "AVT-003"}}
	dir := models.Directory{Path: "/avatars"}
	create(&idols)
	create(&works)
	create(&dir)
	create(&[]models.JavIdolMap{
		{JavIdolID: idols[1].ID, JavID: works[0].ID},
		{JavIdolID: idols[2].ID, JavID: works[1].ID},
		{JavIdolID: idols[2].ID, JavID: works[2].ID},
		{JavIdolID: idols[3].ID, JavID: works[0].ID},
		{JavIdolID: idols[3].ID, JavID: works[1].ID},
	})
	// Two files for the second work count once. The third has no visible file.
	for i, work := range []int{0, 1, 1} {
		name := []string{"one.mp4", "two.mp4", "copy.mp4"}[i]
		video := models.Video{Fingerprint: name}
		create(&video)
		create(&models.VideoLocation{
			VideoID: video.ID, DirectoryID: dir.ID, JavID: &works[work].ID,
			RelativePath: name, Filename: name,
		})
	}

	got, err := deps.store.ListIdolAvatarCandidates(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, candidate := range got {
		ids = append(ids, candidate.ID)
	}
	want := []int64{idols[3].ID, idols[1].ID, idols[2].ID, idols[0].ID}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("avatar candidate IDs = %v, want %v", ids, want)
	}
}
