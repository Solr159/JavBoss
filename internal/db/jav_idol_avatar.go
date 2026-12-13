package db

import (
	"context"
	"fmt"
	"strings"

	"javboss/internal/models"
)

// JavIdolAvatarCandidate supplies names for an independent portrait lookup.
type JavIdolAvatarCandidate struct {
	ID    int64
	Names []string
}

// ListIdolAvatarCandidates prioritizes idols with more visible works, including
// idols with no works last. Local image availability is checked by the caller.
func (store *Store) ListIdolAvatarCandidates(ctx context.Context) ([]JavIdolAvatarCandidate, error) {
	var idols []models.JavIdol
	if err := store.conn.WithContext(ctx).
		Table("jav_idol ji").
		Select("ji.id, ji.name, ji.chinese_name, ji.roman_name").
		Joins("LEFT JOIN (?) counts ON counts.jav_idol_id = ji.id", store.buildVisibleIdolWorkCountQuery(ctx, nil)).
		Order("COALESCE(counts.work_count, 0) DESC, ji.id ASC").
		Find(&idols).Error; err != nil {
		return nil, fmt.Errorf("list idol avatar candidates: %w", err)
	}
	var aliases []models.JavIdolAlias
	if err := store.conn.WithContext(ctx).Select("jav_idol_id", "alias").Order("id").Find(&aliases).Error; err != nil {
		return nil, fmt.Errorf("list idol avatar aliases: %w", err)
	}
	byID := make(map[int64][]string)
	for _, alias := range aliases {
		byID[alias.JavIdolID] = append(byID[alias.JavIdolID], alias.Alias)
	}
	items := make([]JavIdolAvatarCandidate, 0, len(idols))
	for _, idol := range idols {
		names := append([]string{idol.Name}, byID[idol.ID]...)
		names = append(names, idol.ChineseName, idol.RomanName)
		item := JavIdolAvatarCandidate{ID: idol.ID}
		seen := make(map[string]bool)
		for _, name := range names {
			name = strings.TrimSpace(name)
			key := strings.ToLower(name)
			if name != "" && !seen[key] {
				item.Names = append(item.Names, name)
				seen[key] = true
			}
		}
		items = append(items, item)
	}
	return items, nil
}
