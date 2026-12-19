package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"

	"gorm.io/gorm"
)

// Bound both sides of the join to stay below SQLite's variable limit.
const tagBatchSize = 400

func checkSelectionIDs(query *gorm.DB, ids []int64) error {
	for chunk := range slices.Chunk(ids, tagBatchSize) {
		var count int64
		if err := query.Session(&gorm.Session{}).Where("id IN ?", chunk).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(chunk)) {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

// Validate all targets before changing any links. Scraped JAV tags cannot be assigned manually.
func (store *Store) updateSelectionTags(ctx context.Context, items, tags []int64, jav bool, apply func(*gorm.DB, []int64, []int64) error) error {
	invalid := func(id int64) bool { return id <= 0 }
	if len(items) == 0 || len(tags) == 0 || slices.ContainsFunc(items, invalid) || slices.ContainsFunc(tags, invalid) {
		return errors.New("invalid item or tag ids")
	}
	items, tags = uniqueInt64s(items), uniqueInt64s(tags)
	return store.movieWrite(ctx, func(tx *gorm.DB) error {
		targets := tx.Model(&models.Video{})
		labels := tx.Model(&models.Tag{})
		if jav {
			targets = tx.Model(&models.Jav{})
			labels = tx.Model(&models.JavTag{}).Where("is_user = ?", true)
		}
		if err := checkSelectionIDs(targets, items); err != nil {
			return fmt.Errorf("find selected items: %w", err)
		}
		if err := checkSelectionIDs(labels, tags); err != nil {
			return fmt.Errorf("find selected tags: %w", err)
		}
		for ids := range slices.Chunk(items, tagBatchSize) {
			for tagIDs := range slices.Chunk(tags, tagBatchSize) {
				if err := apply(tx, ids, tagIDs); err != nil {
					return fmt.Errorf("update tag links: %w", err)
				}
			}
		}
		return nil
	})
}

func (store *Store) UpdateVideoTagsBatch(ctx context.Context, videoIDs, tagIDs []int64, remove bool) error {
	now := time.Now()
	return store.updateSelectionTags(ctx, videoIDs, tagIDs, false, func(tx *gorm.DB, videos, tags []int64) error {
		if remove {
			return tx.Where("video_id IN ? AND tag_id IN ?", videos, tags).Delete(&models.VideoTag{}).Error
		}
		return tx.Exec(`INSERT INTO video_tag(video_id, tag_id, created_at)
   SELECT v.id, t.id, ? FROM video v CROSS JOIN tag t
   WHERE v.id IN ? AND t.id IN ? ON CONFLICT DO NOTHING`, now, videos, tags).Error
	})
}

func (store *Store) AddJavTagsBatch(ctx context.Context, javIDs, tagIDs []int64) error {
	now := time.Now()
	return store.updateSelectionTags(ctx, javIDs, tagIDs, true, func(tx *gorm.DB, works, tags []int64) error {
		return tx.Exec(`INSERT INTO jav_tag_map(jav_id, jav_tag_id, provider, created_at)
   SELECT j.id, t.id, ?, ? FROM jav j CROSS JOIN jav_tag t
   WHERE j.id IN ? AND t.id IN ? AND t.is_user=1 ON CONFLICT DO NOTHING`, int(metadata.ProviderUser), now, works, tags).Error
	})
}
