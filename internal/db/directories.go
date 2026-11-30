package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"javboss/internal/models"

	"gorm.io/gorm"
)

func normalizeDirectoryPath(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("directory path cannot be empty")
	}
	cleaned := filepath.Clean(p)
	if !filepath.IsAbs(cleaned) {
		abs, err := filepath.Abs(cleaned)
		if err != nil {
			return "", fmt.Errorf("resolve directory: %w", err)
		}
		cleaned = abs
	}
	if info, err := os.Stat(cleaned); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("directory %q does not exist", cleaned)
		}
		return "", fmt.Errorf("stat directory: %w", err)
	} else if !info.IsDir() {
		return "", fmt.Errorf("path %q is not a directory", cleaned)
	}
	return cleaned, nil
}

// ListDirectories returns all directories regardless of status.
func (store *Store) ListDirectories(ctx context.Context) ([]models.Directory, error) {
	var dirs []models.Directory
	if err := store.conn.WithContext(ctx).
		Model(&models.Directory{}).
		Select(`directory.*,
			COUNT(video_location.id) AS scanned_video_count,
			COALESCE(SUM(CASE WHEN video_location.jav_id IS NOT NULL THEN 1 ELSE 0 END), 0) AS scraped_video_count`).
		Joins(`LEFT JOIN video_location
			ON video_location.directory_id = directory.id`).
		Group("directory.id").
		Order("directory.id").
		Find(&dirs).Error; err != nil {
		return nil, fmt.Errorf("list directories: %w", err)
	}
	return dirs, nil
}

// ListActiveDirectories returns directories that are not marked as deleted.
func (store *Store) ListActiveDirectories(ctx context.Context) ([]models.Directory, error) {
	var dirs []models.Directory
	if err := store.conn.WithContext(ctx).
		Where("COALESCE(is_delete, 0) = 0").
		Order("id").
		Find(&dirs).Error; err != nil {
		return nil, fmt.Errorf("list active directories: %w", err)
	}
	return dirs, nil
}

// GetDirectory fetches a single directory by id.
func (store *Store) GetDirectory(ctx context.Context, id int64) (*models.Directory, error) {
	if id == 0 {
		return nil, errors.New("directory id cannot be zero")
	}
	var dir models.Directory
	if err := store.conn.WithContext(ctx).First(&dir, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get directory: %w", err)
	}
	return &dir, nil
}

// CreateDirectory registers a new directory.
func (store *Store) CreateDirectory(ctx context.Context, path string, cloudScanMode bool) (*models.Directory, error) {
	normalized, err := normalizeDirectoryPath(path)
	if err != nil {
		return nil, err
	}

	var existing models.Directory
	err = store.conn.WithContext(ctx).Where("path = ?", normalized).First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("create directory: %w", err)
	}

	// If directory exists but was soft-deleted, restore it instead of inserting a new row.
	if err == nil {
		if existing.IsDelete {
			dir, updErr := store.updateDirectoryWithVisibility(ctx, existing.ID, func(tx *gorm.DB, dir *models.Directory) error {
				dir.Path = normalized
				dir.IsDelete = false
				dir.Missing = false
				dir.Enabled = true
				dir.CloudScanMode = cloudScanMode
				return nil
			})
			if updErr != nil {
				return nil, fmt.Errorf("restore directory: %w", updErr)
			}
			return dir, nil
		}
		return nil, fmt.Errorf("directory %q already exists", normalized)
	}

	dir := models.Directory{
		Path:          normalized,
		CloudScanMode: cloudScanMode,
	}
	if err := store.conn.WithContext(ctx).Create(&dir).Error; err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}
	return &dir, nil
}

// CreateDirectoryWithScanSettings commits the directory and its initial scan settings together,
// so background scanners cannot observe the directory with temporary default settings.
func (store *Store) CreateDirectoryWithScanSettings(ctx context.Context, path string, cloudScanMode bool, autoScanEnabled *bool, autoScanIntervalMinutes *int) (*models.Directory, error) {
	var dir *models.Directory
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txStore := NewStore(tx)
		var err error
		dir, err = txStore.CreateDirectory(ctx, path, cloudScanMode)
		if err != nil {
			return err
		}
		dir, err = txStore.UpdateDirectoryScanSettings(ctx, dir.ID, autoScanEnabled, autoScanIntervalMinutes, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return dir, nil
}

// UpdateDirectory updates a directory's attributes. Pass nil to leave a field untouched.
func (store *Store) UpdateDirectory(ctx context.Context, id int64, path *string, isDelete *bool, enabled *bool) (*models.Directory, error) {
	var normalizedPath *string
	if path != nil {
		normalized, err := normalizeDirectoryPath(*path)
		if err != nil {
			return nil, err
		}
		normalizedPath = &normalized
	}

	return store.updateDirectoryWithVisibility(ctx, id, func(tx *gorm.DB, dir *models.Directory) error {
		if normalizedPath != nil && dir.Path != *normalizedPath {
			var other models.Directory
			if err := tx.Where("path = ?", *normalizedPath).First(&other).Error; err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("lookup conflicting directory: %w", err)
				}
			} else if other.ID != dir.ID {
				if other.IsDelete {
					// Restore the soft-deleted record (other) and mark current dir as deleted instead.
					if err := tx.Model(&models.Directory{}).
						Where("id = ?", other.ID).
						Updates(map[string]any{"is_delete": false, "missing": false}).Error; err != nil {
						return fmt.Errorf("restore deleted directory: %w", err)
					}
					dir.IsDelete = true
					// Keep dir.Path unchanged to avoid uniqueness conflict; caller attempted to reuse other's path.
					normalizedPath = nil
				} else {
					return fmt.Errorf("directory %q already exists", *normalizedPath)
				}
			}
			if normalizedPath != nil {
				dir.Path = *normalizedPath
				if err := deleteVideoLocationsByDirectoryID(tx, dir.ID); err != nil {
					return err
				}
			}
			dir.Missing = false
		}
		if isDelete != nil {
			dir.IsDelete = *isDelete
		}
		if enabled != nil {
			dir.Enabled = *enabled
		}
		return nil
	})
}

// UpdateDirectoryScanSettings updates only scan settings. The targeted update is safe to
// run while a scan is active because it cannot overwrite scan state or the latest scan summary.
func (store *Store) UpdateDirectoryScanSettings(
	ctx context.Context,
	id int64,
	autoScanEnabled *bool,
	autoScanIntervalMinutes *int,
	cloudScanMode *bool,
) (*models.Directory, error) {
	if id <= 0 {
		return nil, errors.New("directory id cannot be zero")
	}
	updates := map[string]any{}
	if cloudScanMode != nil {
		updates["cloud_scan_mode"] = *cloudScanMode
	}
	if autoScanEnabled != nil {
		updates["auto_scan_enabled"] = *autoScanEnabled
	}
	if autoScanIntervalMinutes != nil {
		if *autoScanIntervalMinutes <= 0 {
			return nil, errors.New("automatic scan interval must be positive")
		}
		updates["auto_scan_interval_minutes"] = *autoScanIntervalMinutes
	}
	if len(updates) > 0 {
		result := store.conn.WithContext(ctx).
			Model(&models.Directory{}).
			Where("id = ?", id).
			Updates(updates)
		if result.Error != nil {
			return nil, fmt.Errorf("update directory scan settings: %w", result.Error)
		}
	}
	return store.GetDirectory(ctx, id)
}

// SetDirectoryMissing updates whether a directory is temporarily unavailable.
// Missing directories and their videos remain visible until explicitly deleted.
func (store *Store) SetDirectoryMissing(ctx context.Context, id int64, missing bool) error {
	if id <= 0 {
		return errors.New("directory id cannot be zero")
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Directory{}).
		Where("id = ?", id).
		Update("missing", missing).Error; err != nil {
		return fmt.Errorf("update directory missing status: %w", err)
	}
	return nil
}

// UpdateDirectoryLastScanSummary stores the latest successfully completed scan result.
func (store *Store) UpdateDirectoryLastScanSummary(
	ctx context.Context,
	id int64,
	summary models.DirectoryScanSummary,
) error {
	if id <= 0 {
		return errors.New("directory id must be positive")
	}
	result := store.conn.WithContext(ctx).
		Model(&models.Directory{}).
		Where("id = ?", id).
		UpdateColumn("last_scan_summary", summary)
	if result.Error != nil {
		return fmt.Errorf("update directory last scan summary: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.New("directory not found")
	}
	return nil
}

func deleteVideoLocationsByDirectoryID(tx *gorm.DB, directoryID int64) error {
	if directoryID <= 0 {
		return errors.New("directory id cannot be zero")
	}
	if err := tx.
		Model(&models.VideoLocation{}).
		Where("directory_id = ?", directoryID).
		Delete(&models.VideoLocation{}).Error; err != nil {
		return fmt.Errorf("delete video locations for directory: %w", err)
	}
	return nil
}

// SetDirectoryDeletedAndHideVideos toggles deletion flag and hides/unhides its videos.
func (store *Store) SetDirectoryDeletedAndHideVideos(ctx context.Context, id int64, deleted bool) (*models.Directory, error) {
	return store.updateDirectoryWithVisibility(ctx, id, func(tx *gorm.DB, dir *models.Directory) error {
		dir.IsDelete = deleted
		return nil
	})
}

func (store *Store) updateDirectoryWithVisibility(ctx context.Context, id int64, mutate func(tx *gorm.DB, dir *models.Directory) error) (*models.Directory, error) {
	if id == 0 {
		return nil, errors.New("directory id cannot be zero")
	}

	var dir models.Directory
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&dir, id).Error; err != nil {
			return err
		}

		if mutate != nil {
			if err := mutate(tx, &dir); err != nil {
				return err
			}
		}

		if err := tx.Save(&dir).Error; err != nil {
			return fmt.Errorf("update directory: %w", err)
		}

		return nil
	})

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &dir, nil
}

// DirectoriesByIDs returns directories matching the provided ids.
func (store *Store) DirectoriesByIDs(ctx context.Context, ids []int64) ([]models.Directory, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var dirs []models.Directory
	if err := store.conn.WithContext(ctx).Where("id IN ?", ids).Order("id").Find(&dirs).Error; err != nil {
		return nil, fmt.Errorf("list directories by ids: %w", err)
	}
	return dirs, nil
}
