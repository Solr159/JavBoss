package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"javboss/internal/models"
	"javboss/internal/util"

	"github.com/mattn/go-sqlite3"
	"gorm.io/gorm"
)

var ErrInvalidJavPreset = errors.New("invalid jav filter preset")

func presetSet[T int64 | float64](values []T) []T {
	if values == nil {
		return []T{}
	}
	slices.Sort(values)
	return slices.Compact(values)
}

func normalizePresetFilters(filters *models.JavPresetFilters) bool {
	filters.Search = strings.TrimSpace(filters.Search)
	prefix := normalizeJavCodePrefix(filters.Prefix)
	if prefix == "" && strings.TrimSpace(filters.Prefix) != "" {
		return false
	}
	filters.Prefix = prefix
	switch filters.MovieType {
	case "", "censored", "uncensored", "unknown":
	default:
		return false
	}
	if filters.StudioID != nil && *filters.StudioID < 0 ||
		filters.SeriesID != nil && *filters.SeriesID < UnknownSeriesID ||
		filters.FavoriteGroupID != nil && *filters.FavoriteGroupID <= 0 {
		return false
	}
	filters.IdolIDs = presetSet(filters.IdolIDs)
	filters.TagIDs = presetSet(filters.TagIDs)
	filters.ActorCounts = presetSet(filters.ActorCounts)
	filters.FavoriteRatings = presetSet(filters.FavoriteRatings)
	if len(filters.IdolIDs) > 0 && filters.IdolIDs[0] <= 0 ||
		len(filters.TagIDs) > 0 && filters.TagIDs[0] <= 0 {
		return false
	}
	for _, count := range filters.ActorCounts {
		if count < 0 || count > 5 {
			return false
		}
	}
	// The current search endpoint can only represent contiguous half-star sets.
	for index, rating := range filters.FavoriteRatings {
		if rating < 0.5 || rating > 5 || math.Trunc(rating*2) != rating*2 ||
			index > 0 && rating != filters.FavoriteRatings[index-1]+0.5 {
			return false
		}
	}
	return filters.Search != "" || filters.Prefix != "" || filters.MovieType != "" ||
		filters.StudioID != nil || filters.SeriesID != nil || filters.FavoriteGroupID != nil ||
		len(filters.IdolIDs)+len(filters.TagIDs)+len(filters.ActorCounts)+len(filters.FavoriteRatings) > 0
}

// SaveJavFilterPreset creates a preset for id zero. PATCH only changes supplied fields.
func (store *Store) SaveJavFilterPreset(ctx context.Context, id int64, name *string, filters *models.JavPresetFilters) (*models.JavFilterPreset, error) {
	if id < 0 || filters == nil && (id == 0 || name == nil) {
		return nil, ErrInvalidJavPreset
	}
	preset := models.JavFilterPreset{ID: id}
	var fields []string
	if name != nil {
		preset.Name = strings.TrimSpace(*name)
		fields = append(fields, "name")
	}
	if filters != nil {
		if !normalizePresetFilters(filters) {
			return nil, ErrInvalidJavPreset
		}
		preset.Filters = *filters
		fields = append(fields, "filters")
	}
	conn := store.conn.WithContext(ctx)
	var result *gorm.DB
	if id == 0 {
		result = conn.Create(&preset)
	} else {
		result = conn.Model(&preset).Select(fields).Updates(&preset)
	}
	var sqlErr sqlite3.Error
	if errors.As(result.Error, &sqlErr) && sqlErr.ExtendedCode == sqlite3.ErrConstraintUnique {
		return nil, gorm.ErrDuplicatedKey
	}
	if result.Error != nil {
		return nil, fmt.Errorf("save jav filter preset: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &preset, nil
}

func (store *Store) DeleteJavFilterPreset(ctx context.Context, id int64) error {
	result := store.conn.WithContext(ctx).Delete(&models.JavFilterPreset{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete jav filter preset: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

type JavPresetReference struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	ChineseName    string `json:"chinese_name,omitempty"`
	ZhName         string `json:"zh_name,omitempty"`
	IsUser         bool   `json:"is_user,omitempty"`
	SimplifiedName string `json:"simplified_name,omitempty" gorm:"-"`
}

type JavFilterPresetList struct {
	Items   []models.JavFilterPreset     `json:"items"`
	Idols   map[int64]JavPresetReference `json:"idols"`
	Tags    map[int64]JavPresetReference `json:"tags"`
	Studios map[int64]JavPresetReference `json:"studios"`
	Series  map[int64]JavPresetReference `json:"series"`
	Groups  map[int64]JavPresetReference `json:"groups"`
}

// Resolve references across the entire library. Scoped options may omit valid entities.
func (store *Store) ListJavFilterPresets(ctx context.Context) (*JavFilterPresetList, error) {
	conn := store.conn.WithContext(ctx)
	var list JavFilterPresetList
	if err := conn.Order("id DESC").Find(&list.Items).Error; err != nil {
		return nil, fmt.Errorf("list jav filter presets: %w", err)
	}
	var idols, tags, studios, series, groups []int64
	for _, preset := range list.Items {
		filters := preset.Filters
		idols = append(idols, filters.IdolIDs...)
		tags = append(tags, filters.TagIDs...)
		if filters.StudioID != nil && *filters.StudioID > 0 {
			studios = append(studios, *filters.StudioID)
		}
		if filters.SeriesID != nil && *filters.SeriesID > 0 {
			series = append(series, *filters.SeriesID)
		}
		if filters.FavoriteGroupID != nil {
			groups = append(groups, *filters.FavoriteGroupID)
		}
	}
	for _, lookup := range []struct {
		query  *gorm.DB
		ids    []int64
		target *map[int64]JavPresetReference
	}{
		{conn.Model(&models.JavIdol{}).Select("id, name, chinese_name"), idols, &list.Idols},
		{conn.Model(&models.JavTag{}).Select("id, name, is_user"), tags, &list.Tags},
		{conn.Model(&models.JavStudio{}).Select("id, name"), studios, &list.Studios},
		{conn.Model(&models.JavSeries{}).Select("id, name, zh_name"), series, &list.Series},
		{conn.Model(&models.JavFavoriteGroup{}).Select("id, name").Where("entity_type = ?", JavFavoriteEntityJav), groups, &list.Groups},
	} {
		refs := make(map[int64]JavPresetReference)
		*lookup.target = refs
		if len(lookup.ids) == 0 {
			continue
		}
		var rows []JavPresetReference
		if err := lookup.query.Where("id IN ?", uniqueInt64s(lookup.ids)).Find(&rows).Error; err != nil {
			return nil, fmt.Errorf("resolve jav preset references: %w", err)
		}
		for _, row := range rows {
			refs[row.ID] = row
		}
	}
	for id, tag := range list.Tags {
		if !tag.IsUser {
			tag.SimplifiedName = util.SimplifyChineseName(tag.Name)
			list.Tags[id] = tag
		}
	}
	return &list, nil
}

func moveJavPresetReferencesTx(tx *gorm.DB, entity string, canonicalID int64, sourceIDs []int64) error {
	var presets []models.JavFilterPreset
	if err := tx.Find(&presets).Error; err != nil {
		return fmt.Errorf("load jav presets for merge: %w", err)
	}
	for _, preset := range presets {
		filters := &preset.Filters
		switch entity {
		case JavFavoriteEntityStudio:
			if filters.StudioID == nil || !slices.Contains(sourceIDs, *filters.StudioID) {
				continue
			}
			filters.StudioID = &canonicalID
		case JavFavoriteEntityIdol:
			changed := false
			for index, id := range filters.IdolIDs {
				if slices.Contains(sourceIDs, id) {
					filters.IdolIDs[index] = canonicalID
					changed = true
				}
			}
			if !changed {
				continue
			}
			filters.IdolIDs = presetSet(filters.IdolIDs)
		}
		if err := tx.Model(&preset).Select("filters").Updates(&preset).Error; err != nil {
			return fmt.Errorf("merge jav preset references: %w", err)
		}
	}
	return nil
}
