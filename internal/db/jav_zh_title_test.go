package db

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
)

func TestSaveJavInfoInvalidatesTranslationOnlyWhenOriginalChanges(t *testing.T) {
	deps := newTestDependencies()
	for _, provider := range []metadata.Provider{metadata.ProviderJavDBAPI, metadata.ProviderJavDB, metadata.ProviderJavBus} {
		t.Run(provider.String(), func(t *testing.T) {
			gdb := openTestDB(deps, t)
			ctx := context.Background()
			info := &metadata.JavInfo{Code: "ABC-001", Title: "日本語の原題", Provider: provider}
			item, err := deps.store.SaveJavInfo(ctx, info)
			if err != nil {
				t.Fatal(err)
			}
			if item.ZhTitle != "" {
				t.Fatalf("unexpected Chinese title: %q", item.ZhTitle)
			}
			if saved, err := deps.store.SaveJavTitleTranslation(ctx, item, "AI 中文标题"); err != nil || !saved {
				t.Fatalf("save translation: saved=%v err=%v", saved, err)
			}
			manual := "人工校对的中文标题"
			for _, want := range []string{"AI 中文标题", manual} {
				if want == manual {
					if _, err := deps.store.UpdateJav(ctx, item.ID, JavUpdateInput{ZhTitle: &manual}, nil); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := deps.store.SaveJavInfo(ctx, info); err != nil {
					t.Fatal(err)
				}
				var stored models.Jav
				if err := gdb.First(&stored, item.ID).Error; err != nil {
					t.Fatal(err)
				}
				if stored.Title != info.Title || stored.ZhTitle != want {
					t.Fatalf("scrape replaced existing titles: %q, %q", stored.Title, stored.ZhTitle)
				}
				payload, err := json.Marshal(stored)
				if err != nil {
					t.Fatal(err)
				}
				var fields map[string]any
				if err := json.Unmarshal(payload, &fields); err != nil {
					t.Fatal(err)
				}
				if fields["title"] != stored.Title || fields["zh_title"] != want {
					t.Fatalf("API title fields: %s", payload)
				}
			}
			info.Title = "更新した原題"
			updated, err := deps.store.SaveJavInfo(ctx, info)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Title != info.Title || updated.ZhTitle != "" {
				t.Fatalf("source change retained stale translation: %+v", updated)
			}
		})
	}
}

func TestSearchJavMatchesChineseTitlesAndKeepsFilters(t *testing.T) {
	deps := newTestDependencies()
	gdb := openTestDB(deps, t)
	ctx := context.Background()
	dir := models.Directory{Path: "/media/title-search"}
	video := models.Video{Fingerprint: "title-search"}
	item := models.Jav{Code: "ABC-001", Title: "Rainy day", ZhTitle: "雨天相遇"}
	unlinked := models.Jav{Code: "ABC-002", Title: "Unlinked", ZhTitle: item.ZhTitle}
	for _, record := range []any{&dir, &video, &item, &unlinked} {
		if err := gdb.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	location, err := deps.store.UpsertVideoLocation(ctx, video.ID, dir.ID, "title.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(location).Update("jav_id", item.ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		search string
		dirs   []int64
		want   int64
	}{
		{"ABC-001", nil, 1},
		{"Rainy", nil, 1},
		{"雨天", nil, 1},
		{"雨天", []int64{dir.ID + 1}, 0},
		{"missing", nil, 0},
	} {
		items, total, err := deps.store.SearchJav(ctx, nil, nil, tc.search, "recent", 25, 0, nil, tc.dirs)
		if err != nil {
			t.Fatal(err)
		}
		if total != tc.want || int64(len(items)) != tc.want {
			t.Fatalf("search=%q dirs=%v: total=%d items=%d want=%d", tc.search, tc.dirs, total, len(items), tc.want)
		}
	}
}

func TestSaveJavInfoMergesTitles(t *testing.T) {
	gdb := openTestDB(newTestDependencies(), t)
	store := NewStore(gdb)
	for i, tc := range []struct {
		name                   string
		original, chinese      string
		title, zhTitle         string
		wantTitle, wantZhTitle string
	}{
		{"new localized only", "", "", "", " 中文名 ", "", "中文名"},
		{"fill translation", "原題", "", "", "中文名", "原題", "中文名"},
		{"preserve translation", "原題", "人工译名", "", "中文名", "原題", "人工译名"},
		{"localized only already present", "", "已有中文名", "", "中文名", "", "已有中文名"},
		{"blank input", "原題", "人工译名", "  ", " ", "原題", "人工译名"},
		{"same original", "原題", "人工译名", "原題", "中文名", "原題", "人工译名"},
		{"new original and translation", "原題", "旧译名", "新原題", "新译名", "新原題", "新译名"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := fmt.Sprintf("ABC-%03d", i+1)
			if tc.original != "" || tc.chinese != "" {
				if err := gdb.Create(&models.Jav{Code: code, Title: tc.original, ZhTitle: tc.chinese}).Error; err != nil {
					t.Fatal(err)
				}
			}
			item, err := store.SaveJavInfo(t.Context(), &metadata.JavInfo{Code: code, Title: tc.title, ZhTitle: tc.zhTitle})
			if err != nil {
				t.Fatal(err)
			}
			var stored models.Jav
			if err := gdb.First(&stored, item.ID).Error; err != nil {
				t.Fatal(err)
			}
			if stored.Title != tc.wantTitle || stored.ZhTitle != tc.wantZhTitle {
				t.Fatalf("titles = (%q, %q), want (%q, %q)", stored.Title, stored.ZhTitle, tc.wantTitle, tc.wantZhTitle)
			}
		})
	}
}
