package db

import (
	"context"
	"fmt"
)

// JavIdolSidebarItem contains only the data needed to render an idol sidebar row.
type JavIdolSidebarItem struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ChineseName string `json:"chinese_name"`
	WorkCount   int64  `json:"work_count"`
}

// ListJavIdolSidebar returns every matching idol in a single query, including
// idols without visible works. Search includes the existing name and alias rules.
func (store *Store) ListJavIdolSidebar(ctx context.Context, search string, favoriteGroupID int64) ([]JavIdolSidebarItem, error) {
	items := make([]JavIdolSidebarItem, 0)
	query := applyJavIdolSearch(store.conn.WithContext(ctx).Table("jav_idol ji"), search)
	query = applyJavIdolFavoriteGroup(query, favoriteGroupID)
	if err := query.
		Select("ji.id, ji.name, ji.chinese_name, COALESCE(idol_work_counts.work_count, 0) AS work_count").
		Joins("LEFT JOIN (?) idol_work_counts ON idol_work_counts.jav_idol_id = ji.id", store.buildVisibleIdolWorkCountQuery(ctx, nil)).
		Order("work_count DESC, ji.name ASC, ji.id ASC").
		Scan(&items).Error; err != nil {
		return nil, fmt.Errorf("list jav idol sidebar: %w", err)
	}
	return items, nil
}
