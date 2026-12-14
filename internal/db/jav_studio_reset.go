package db

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// ResetJavStudios keeps works, series and favorite groups, including empty groups.
func (store *Store) ResetJavStudios(ctx context.Context) error {
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM jav_favorite_map WHERE entity_type = ?", JavFavoriteEntityStudio).Error; err != nil {
			return fmt.Errorf("clear studio favorites: %w", err)
		}
		for _, stmt := range []string{
			"UPDATE jav SET studio_id = NULL WHERE studio_id IS NOT NULL",
			"UPDATE jav_series SET studio_id = NULL WHERE studio_id IS NOT NULL",
			"DELETE FROM jav_studio_alias",
			"DELETE FROM jav_studio",
		} {
			if err := tx.Exec(stmt).Error; err != nil {
				return fmt.Errorf("reset jav studios: %w", err)
			}
		}
		return nil
	})
}
