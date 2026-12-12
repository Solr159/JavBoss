package db

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mozillazg/go-pinyin"
)

// JavIdolSidebarItem contains the display fields and extra local search terms.
type JavIdolSidebarItem struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	ChineseName string   `json:"chinese_name"`
	WorkCount   int64    `json:"work_count"`
	SearchTerms []string `json:"search_terms,omitempty" gorm:"-"`
}

// ListJavIdolSidebar returns every matching idol in a single query, including
// idols without visible works. Search includes the existing name and alias rules.
func (store *Store) ListJavIdolSidebar(ctx context.Context, search string, favoriteGroupID int64) ([]JavIdolSidebarItem, error) {
	var rows []struct {
		JavIdolSidebarItem
		RomanName    string
		JapaneseName string
		Aliases      string
	}
	query := applyJavIdolSearch(store.conn.WithContext(ctx).Table("jav_idol ji"), search)
	query = applyJavIdolFavoriteGroup(query, favoriteGroupID)
	if err := query.
		Select(`ji.id, ji.name, ji.chinese_name, ji.roman_name, ji.japanese_name,
			COALESCE(idol_work_counts.work_count, 0) AS work_count,
			(SELECT GROUP_CONCAT(jia.alias, char(10)) FROM jav_idol_alias jia WHERE jia.jav_idol_id = ji.id) AS aliases`).
		Joins("LEFT JOIN (?) idol_work_counts ON idol_work_counts.jav_idol_id = ji.id", store.buildVisibleIdolWorkCountQuery(ctx, nil)).
		Order("work_count DESC, ji.name ASC, ji.id ASC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list jav idol sidebar: %w", err)
	}

	items := make([]JavIdolSidebarItem, len(rows))
	// Cache readings only for this result set so edits never need invalidation.
	readings := make(map[rune]string)
	for i, row := range rows {
		items[i] = row.JavIdolSidebarItem
		names := []string{row.RomanName, row.JapaneseName}
		if row.Aliases != "" {
			names = append(names, strings.Split(row.Aliases, "\n")...)
		}
		items[i].addSearchTerms(names, readings)
	}
	return items, nil
}

func (item *JavIdolSidebarItem) addSearchTerms(names []string, readings map[rune]string) {
	// The first two names already travel in the display fields.
	terms := []string{item.Name, item.ChineseName}
	add := func(value string) {
		if value != "" && !slices.Contains(terms, value) {
			terms = append(terms, value)
		}
	}
	for _, name := range names {
		add(name)
	}
	for _, name := range terms {
		var full, initials strings.Builder
		for _, r := range name {
			if r < 128 {
				continue
			}
			reading, ok := readings[r]
			if !ok {
				if syllables := pinyin.SinglePinyin(r, pinyin.Args{Style: pinyin.Normal}); len(syllables) > 0 {
					reading = syllables[0]
				}
				readings[r] = reading
			}
			if reading != "" {
				full.WriteString(reading)
				initials.WriteByte(reading[0])
			}
		}
		add(full.String())
		add(initials.String())
	}
	item.SearchTerms = terms[2:]
}
