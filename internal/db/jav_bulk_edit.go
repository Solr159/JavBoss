package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"javboss/internal/models"

	"gorm.io/gorm"
)

// Resolve names once per save. A new series in a batch only inherits a studio
// explicitly supplied in that batch, since selected works may have different studios.
func resolveJavMetadataTx(tx *gorm.DB, input JavUpdateInput, studioIDForSeries *int64, updates map[string]any) error {
	if input.IsUncensored != nil {
		updates["is_uncensored"] = *input.IsUncensored
	} else if input.ClearMovieType {
		updates["is_uncensored"] = nil
	}
	// Resolve draft names in the same transaction as the edited associations.
	if input.StudioID == nil && strings.TrimSpace(input.StudioName) != "" {
		studio, err := ensureStudioTx(tx, input.StudioName)
		if err != nil {
			return err
		}
		updates["studio_id"] = studio.ID
		studioIDForSeries = &studio.ID
	} else if input.StudioID != nil {
		studioID := *input.StudioID
		if studioID <= 0 {
			updates["studio_id"] = nil
			studioIDForSeries = nil
		} else {
			var studio models.JavStudio
			if err := tx.Select("id").Where("id = ?", studioID).First(&studio).Error; err != nil {
				return fmt.Errorf("find jav studio: %w", err)
			}
			updates["studio_id"] = studio.ID
			studioIDForSeries = &studio.ID
		}
	}
	if input.NoSeries != nil {
		updates["no_series"] = *input.NoSeries
	}
	if input.NoSeries != nil && *input.NoSeries {
		if (input.SeriesID != nil && *input.SeriesID != 0) || strings.TrimSpace(input.SeriesName) != "" {
			return errors.New("no_series conflicts with a series")
		}
		updates["series_id"] = nil
	} else if input.SeriesID == nil && strings.TrimSpace(input.SeriesName) != "" {
		series, err := ensureSeriesWithStudioTx(tx, input.SeriesName, studioIDForSeries)
		if err != nil {
			return err
		}
		updates["series_id"] = series.ID
		updates["no_series"] = false
	} else if input.SeriesID != nil {
		seriesID := *input.SeriesID
		if seriesID <= 0 {
			updates["series_id"] = nil
		} else {
			var series models.JavSeries
			if err := tx.Select("id").Where("id = ?", seriesID).First(&series).Error; err != nil {
				return fmt.Errorf("find jav series: %w", err)
			}
			updates["series_id"] = series.ID
			updates["no_series"] = false
		}
	}
	return nil
}

// UpdateJavMetadataBatch applies only studio, series and movie type to the selected works.
func (store *Store) UpdateJavMetadataBatch(ctx context.Context, ids []int64, input JavUpdateInput) (int, error) {
	if len(ids) == 0 || slices.ContainsFunc(ids, func(id int64) bool { return id <= 0 }) {
		return 0, errors.New("invalid jav ids")
	}
	if input.StudioID != nil && (*input.StudioID < 0 || strings.TrimSpace(input.StudioName) != "") ||
		input.SeriesID != nil && (*input.SeriesID < 0 || strings.TrimSpace(input.SeriesName) != "") {
		return 0, errors.New("invalid studio or series selection")
	}
	ids = uniqueInt64s(ids)
	err := store.movieWrite(ctx, func(tx *gorm.DB) error {
		updates := map[string]any{}
		if err := resolveJavMetadataTx(tx, input, nil, updates); err != nil {
			return err
		}
		if len(updates) == 0 {
			return errors.New("no metadata changes selected")
		}
		// Stay below SQLite's variable limit even for cross-page selections.
		for chunk := range slices.Chunk(ids, 500) {
			result := tx.Model(&models.Jav{}).Where("id IN ?", chunk).Updates(updates)
			if result.Error != nil {
				return fmt.Errorf("update jav metadata batch: %w", result.Error)
			}
			if result.RowsAffected != int64(len(chunk)) {
				return fmt.Errorf("selected jav no longer exists: %w", gorm.ErrRecordNotFound)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}
