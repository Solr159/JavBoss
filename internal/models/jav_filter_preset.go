package models

import "time"

type JavFilterPreset struct {
	ID        int64            `json:"id" gorm:"primaryKey"`
	Name      string           `json:"name" gorm:"not null;uniqueIndex:idx_jav_filter_preset_name,where:name <> ''"`
	Filters   JavPresetFilters `json:"filters" gorm:"type:text;not null;serializer:json"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// JavPresetFilters contains only constraints on works. Empty ratings include unrated works.
type JavPresetFilters struct {
	Search          string    `json:"search"`
	IdolIDs         []int64   `json:"idol_ids"`
	TagIDs          []int64   `json:"tag_ids"`
	StudioID        *int64    `json:"studio_id"`
	SeriesID        *int64    `json:"series_id"`
	Prefix          string    `json:"prefix"`
	ActorCounts     []int64   `json:"actor_counts"`
	MovieType       string    `json:"movie_type"`
	FavoriteGroupID *int64    `json:"favorite_group_id"`
	FavoriteRatings []float64 `json:"favorite_ratings"`
}
