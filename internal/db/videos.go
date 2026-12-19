package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"javboss/internal/models"
	"javboss/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ListVideos returns paginated active video locations as video-like rows.
// By default it includes locations already associated with JAV metadata.
func (store *Store) ListVideos(ctx context.Context, limit, offset int, tagNames []string, search, sort string, seed *int64, directoryIDs []int64, filters ...VideoFilter) ([]models.Video, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	hideRecognizedJav := false
	if len(filters) > 0 {
		hideRecognizedJav = filters[0].HideJav
	}

	orderClause := "video.created_at DESC, video_location.id DESC" // default: newest first
	var orderExpr clause.Expr
	useExpr := false
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "filename", "filename_asc":
		orderClause = "video_location.filename COLLATE NOCASE, video_location.id"
	case "filename_desc":
		orderClause = "video_location.filename COLLATE NOCASE DESC, video_location.id DESC"
	case "duration", "duration_desc":
		orderClause = "video.duration_sec DESC, video.created_at DESC, video_location.id DESC"
	case "duration_asc":
		orderClause = "video.duration_sec ASC, video.created_at ASC, video_location.id ASC"
	case "watched", "watched_desc", "play_count", "play_count_desc":
		// Legacy play-count sort values now use watch time.
		orderClause = "video.watched_ms DESC, video.created_at DESC, video_location.id DESC"
	case "watched_asc", "play_count_asc":
		orderClause = "video.watched_ms ASC, video.created_at ASC, video_location.id ASC"
	case "recent_asc":
		orderClause = "video.created_at ASC, video_location.id ASC"
	case "random":
		if seed != nil && *seed > 0 {
			orderExpr = clause.Expr{
				SQL:  "stable_random_rank(video_location.id, ?), video_location.id",
				Vars: []any{*seed},
			}
			useExpr = true
		} else {
			orderClause = "RANDOM()"
		}
	case "recent", "":
		// keep default
	default:
		// unknown value fallback to default
		orderClause = "video.created_at DESC, video_location.id DESC"
	}

	query := store.conn.WithContext(ctx).
		Model(&models.VideoLocation{}).
		Joins("JOIN directory ON directory.id = video_location.directory_id").
		Joins("JOIN video ON video.id = video_location.video_id").
		Where(activeDirectoryWhereSQL("directory")).
		Preload("DirectoryRef").
		Preload("Video").
		Preload("Video.Tags").
		Limit(limit).
		Offset(offset)
	if hideRecognizedJav {
		query = query.Where("video_location.jav_id IS NULL")
	}
	query = applyDirectoryFilter(query, "video_location", directoryIDs)
	query = applyVideoSubdirectoryFilter(query, filters)
	query = applyVideoTagIDs(query, filters)
	if useExpr {
		query = query.Order(clause.OrderBy{Expression: orderExpr})
	} else {
		query = query.Order(orderClause)
	}

	cleanedSearch := strings.TrimSpace(search)
	if cleanedSearch != "" {
		like := fmt.Sprintf("%%%s%%", cleanedSearch)
		query = query.Where("video_location.filename LIKE ? COLLATE NOCASE", like)
	}

	cleanedTags := normalizeTagNames(tagNames)
	if len(cleanedTags) > 0 {
		query = query.
			Joins("JOIN video_tag ON video_tag.video_id = video_location.video_id").
			Joins("JOIN tag ON tag.id = video_tag.tag_id").
			Where("tag.name IN ?", cleanedTags).
			Group("video_location.id").
			Having("COUNT(DISTINCT tag.name) = ?", len(cleanedTags))
	}

	var locations []models.VideoLocation
	if err := query.Find(&locations).Error; err != nil {
		return nil, fmt.Errorf("list videos: %w", err)
	}
	if err := store.hydrateLocationJavs(ctx, locations); err != nil {
		return nil, err
	}
	videos := make([]models.Video, 0, len(locations))
	for _, loc := range locations {
		if loc.Video.ID == 0 {
			continue
		}
		videos = append(videos, videoFromLocation(loc))
	}
	return videos, nil
}

// CountVideos returns the total number of active locations that match optional filters.
// By default it includes locations already associated with JAV metadata.
func (store *Store) CountVideos(ctx context.Context, tagNames []string, search string, directoryIDs []int64, filters ...VideoFilter) (int64, error) {
	cleanedTags := normalizeTagNames(tagNames)
	cleanedSearch := strings.TrimSpace(search)
	hideRecognizedJav := false
	if len(filters) > 0 {
		hideRecognizedJav = filters[0].HideJav
	}
	like := ""
	if cleanedSearch != "" {
		like = fmt.Sprintf("%%%s%%", cleanedSearch)
	}

	// Base query counts locations; when filtering by tags, group by location id and
	// ensure all requested video tags are matched (intersection semantics).
	if len(cleanedTags) == 0 {
		base := store.conn.WithContext(ctx).
			Model(&models.VideoLocation{}).
			Joins("JOIN directory ON directory.id = video_location.directory_id").
			Where(activeDirectoryWhereSQL("directory"))
		if hideRecognizedJav {
			base = base.Where("video_location.jav_id IS NULL")
		}
		base = applyDirectoryFilter(base, "video_location", directoryIDs)
		base = applyVideoSubdirectoryFilter(base, filters)
		base = applyVideoTagIDs(base, filters)
		if like != "" {
			base = base.Where("video_location.filename LIKE ? COLLATE NOCASE", like)
		}
		var count int64
		if err := base.Count(&count).Error; err != nil {
			return 0, fmt.Errorf("count videos: %w", err)
		}
		return count, nil
	}

	// Build subquery selecting matching location ids then count outer rows.
	sub := store.conn.WithContext(ctx).
		Model(&models.VideoLocation{}).
		Joins("JOIN directory ON directory.id = video_location.directory_id").
		Where(activeDirectoryWhereSQL("directory")).
		Select("video_location.id").
		Joins("JOIN video_tag ON video_tag.video_id = video_location.video_id").
		Joins("JOIN tag ON tag.id = video_tag.tag_id").
		Where("tag.name IN ?", cleanedTags)
	if hideRecognizedJav {
		sub = sub.Where("video_location.jav_id IS NULL")
	}
	sub = applyDirectoryFilter(sub, "video_location", directoryIDs)
	sub = applyVideoSubdirectoryFilter(sub, filters)
	sub = applyVideoTagIDs(sub, filters)

	if like != "" {
		sub = sub.Where("video_location.filename LIKE ? COLLATE NOCASE", like)
	}

	sub = sub.Group("video_location.id").
		Having("COUNT(DISTINCT tag.name) = ?", len(cleanedTags))

	var count int64
	if err := store.conn.Table("(?) as m", sub).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count videos (filtered): %w", err)
	}
	return count, nil
}

func videoFromLocation(loc models.VideoLocation) models.Video {
	video := loc.Video
	applyLocationFields(&video, loc)
	video.Jav = loc.Jav
	video.Locations = []models.VideoLocation{{
		ID:           loc.ID,
		VideoID:      loc.VideoID,
		DirectoryID:  loc.DirectoryID,
		RelativePath: loc.RelativePath,
		Filename:     loc.Filename,
		ModifiedAt:   loc.ModifiedAt,
		JavID:        loc.JavID,
		CreatedAt:    loc.CreatedAt,
		UpdatedAt:    loc.UpdatedAt,
		DirectoryRef: loc.DirectoryRef,
		Jav:          loc.Jav,
	}}
	return video
}

// UpdateVideoJavScrapeOverride stores the user's per-video JAV scrape override.
// Non-empty overrides intentionally clear existing location links so the next scan
// honors the new skip or forced-code decision.
func (store *Store) UpdateVideoJavScrapeOverride(ctx context.Context, videoID int64, override string) (*models.Video, error) {
	if videoID <= 0 {
		return nil, errors.New("video id cannot be zero")
	}
	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return updateVideoJavScrapeOverrideTx(tx, videoID, override, 0)
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return store.GetVideo(ctx, videoID)
}

// UpdateVideoJavScrapeSettingsBatch changes the policy on each video, including all copies.
func (store *Store) UpdateVideoJavScrapeSettingsBatch(ctx context.Context, ids []int64, skip bool) (int, error) {
	if len(ids) == 0 || slices.ContainsFunc(ids, func(id int64) bool { return id <= 0 }) {
		return 0, errors.New("invalid video ids")
	}
	ids = uniqueInt64s(ids)
	override := ""
	if skip {
		override = models.JavScrapeOverrideSkip
	}
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for chunk := range slices.Chunk(ids, 500) {
			if err := updateVideoJavScrapeOverridesTx(tx, chunk, override, 0); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

func updateVideoJavScrapeOverrideTx(tx *gorm.DB, videoID int64, override string, manualScrapedAt int64) error {
	if tx == nil {
		return errors.New("tx is nil")
	}
	if videoID <= 0 {
		return errors.New("video id cannot be zero")
	}
	return updateVideoJavScrapeOverridesTx(tx, []int64{videoID}, override, manualScrapedAt)
}

func updateVideoJavScrapeOverridesTx(tx *gorm.DB, ids []int64, override string, manualScrapedAt int64) error {
	override = util.NormalizeJavScrapeOverride(override)

	updates := map[string]any{"jav_scrape_override": override}
	if manualScrapedAt > 0 {
		updates["manual_scraped_at"] = manualScrapedAt
	}
	res := tx.Model(&models.Video{}).Where("id IN ?", ids).Updates(updates)
	if res.Error != nil {
		return fmt.Errorf("update video jav scrape override: %w", res.Error)
	}
	if res.RowsAffected != int64(len(ids)) {
		return gorm.ErrRecordNotFound
	}
	if override == "" {
		return nil
	}
	clearLinks := tx.Model(&models.VideoLocation{}).
		Where("video_id IN ?", ids)
	if override != models.JavScrapeOverrideSkip {
		overrideCode := strings.TrimPrefix(override, models.JavScrapeOverrideManualPrefix)
		clearLinks = clearLinks.
			Where("jav_id IS NOT NULL").
			Where(`NOT EXISTS (
				SELECT 1 FROM jav
				WHERE jav.id = video_location.jav_id
					AND UPPER(jav.code) = ?
			)`, overrideCode)
	}
	if err := clearLinks.UpdateColumn("jav_id", nil).Error; err != nil {
		return fmt.Errorf("clear video location jav links: %w", err)
	}
	return nil
}

// UpdateVideoCoverScreenshotName stores the screenshot filename used as a video's custom cover.
// Empty names restore the default generated thumbnail.
func (store *Store) UpdateVideoCoverScreenshotName(ctx context.Context, videoID int64, name string) (*models.Video, error) {
	if videoID <= 0 {
		return nil, errors.New("video id cannot be zero")
	}
	name = strings.TrimSpace(name)

	res := store.conn.WithContext(ctx).
		Model(&models.Video{}).
		Where("id = ?", videoID).
		Where("EXISTS (?)", store.activeVideoLocationSubquery(ctx)).
		Updates(map[string]any{
			"cover_screenshot_name": name,
			"updated_at":            time.Now(),
		})
	if res.Error != nil {
		return nil, fmt.Errorf("update video cover screenshot: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return store.GetVideo(ctx, videoID)
}

// ClearVideoCoverScreenshotNameIfMatch restores the default thumbnail when a referenced screenshot is removed.
func (store *Store) ClearVideoCoverScreenshotNameIfMatch(ctx context.Context, videoID int64, name string) error {
	if videoID <= 0 {
		return errors.New("video id cannot be zero")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Video{}).
		Where("id = ?", videoID).
		Where("cover_screenshot_name = ?", name).
		Updates(map[string]any{
			"cover_screenshot_name": "",
			"updated_at":            time.Now(),
		}).Error; err != nil {
		return fmt.Errorf("clear video cover screenshot: %w", err)
	}
	return nil
}

// ClearVideoLocationJavIDForVideo clears one active scan target before a forced
// scrape relink, while guarding that the row still belongs to the scanned video.
func (store *Store) ClearVideoLocationJavIDForVideo(ctx context.Context, locationID, videoID int64, expectedUpdatedAt time.Time) error {
	if locationID <= 0 || videoID <= 0 {
		return errors.New("location id and video id are required")
	}
	q := store.conn.WithContext(ctx).
		Model(&models.VideoLocation{}).
		Where("id = ?", locationID).
		Where("video_id = ?", videoID)
	if !expectedUpdatedAt.IsZero() {
		q = q.Where("updated_at = ?", expectedUpdatedAt)
	}
	res := q.UpdateColumn("jav_id", nil)
	if res.Error != nil {
		return fmt.Errorf("clear video location jav id: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("video location %d stale or missing", locationID)
	}
	return nil
}

func (store *Store) hydrateLocationJavs(ctx context.Context, locations []models.VideoLocation) error {
	javIDs := make([]int64, 0)
	seen := make(map[int64]struct{})
	for _, loc := range locations {
		if loc.JavID == nil || *loc.JavID <= 0 {
			continue
		}
		if _, ok := seen[*loc.JavID]; ok {
			continue
		}
		seen[*loc.JavID] = struct{}{}
		javIDs = append(javIDs, *loc.JavID)
	}
	if len(javIDs) == 0 {
		return nil
	}

	var javs []models.Jav
	if err := store.conn.WithContext(ctx).Where("id IN ?", javIDs).Find(&javs).Error; err != nil {
		return fmt.Errorf("load location javs: %w", err)
	}
	byID := make(map[int64]*models.Jav, len(javs))
	for i := range javs {
		byID[javs[i].ID] = &javs[i]
	}
	for i := range locations {
		if locations[i].JavID == nil {
			continue
		}
		locations[i].Jav = byID[*locations[i].JavID]
	}
	return nil
}

func applyPrimaryLocationFields(video *models.Video) {
	if video == nil || len(video.Locations) == 0 {
		return
	}
	applyLocationFields(video, video.Locations[0])
}

func applyLocationFields(video *models.Video, loc models.VideoLocation) {
	if video == nil {
		return
	}
	video.LocationID = loc.ID
	video.DirectoryID = loc.DirectoryID
	video.Path = loc.RelativePath
	video.Filename = loc.Filename
	if video.Filename == "" {
		video.Filename = filepath.Base(filepath.FromSlash(loc.RelativePath))
	}
	video.ModifiedAt = loc.ModifiedAt
	video.JavID = loc.JavID
	video.Jav = loc.Jav
	video.DirectoryRef = loc.DirectoryRef
}

// GetVideo fetches a single video by identifier.
func (store *Store) GetVideo(ctx context.Context, id int64) (*models.Video, error) {
	var video models.Video
	if err := store.conn.WithContext(ctx).
		Model(&models.Video{}).
		Where("EXISTS (?)", store.activeVideoLocationSubquery(ctx)).
		Preload("Tags").
		Scopes(preloadActiveLocations).
		First(&video, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get video %d: %w", id, err)
	}
	applyPrimaryLocationFields(&video)
	return &video, nil
}

// ListVideoCoverScreenshotNames returns cover screenshot names for the requested video IDs.
func (store *Store) ListVideoCoverScreenshotNames(ctx context.Context, videoIDs []int64) (map[int64]string, error) {
	ids := uniqueInt64s(videoIDs)
	result := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	var rows []struct {
		ID                  int64  `gorm:"column:id"`
		CoverScreenshotName string `gorm:"column:cover_screenshot_name"`
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Video{}).
		Select("id, cover_screenshot_name").
		Where("id IN ?", ids).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list video cover screenshot names: %w", err)
	}
	for _, row := range rows {
		result[row.ID] = strings.TrimSpace(row.CoverScreenshotName)
	}
	return result, nil
}

// GetVideoForLocation returns a video-shaped row for a specific active location.
func (store *Store) GetVideoForLocation(ctx context.Context, videoID, locationID int64) (*models.Video, error) {
	loc, err := store.GetActiveVideoLocation(ctx, videoID, locationID)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return nil, nil
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.VideoLocation{}).
		Where("id = ?", loc.ID).
		Preload("DirectoryRef").
		Preload("Video").
		Preload("Video.Tags").
		First(loc).Error; err != nil {
		return nil, fmt.Errorf("get video for location: %w", err)
	}
	locs := []models.VideoLocation{*loc}
	if err := store.hydrateLocationJavs(ctx, locs); err != nil {
		return nil, err
	}
	video := videoFromLocation(locs[0])
	return &video, nil
}

// AllVideos returns every video row; used for sync bookkeeping.
func (store *Store) AllVideos(ctx context.Context) ([]models.Video, error) {
	var videos []models.Video
	if err := store.conn.WithContext(ctx).Find(&videos).Error; err != nil {
		return nil, fmt.Errorf("load videos: %w", err)
	}
	return videos, nil
}

// GetVideoByFingerprint returns a video by its globally unique content fingerprint.
func (store *Store) GetVideoByFingerprint(ctx context.Context, fingerprint string) (*models.Video, error) {
	fingerprint = strings.TrimSpace(fingerprint)
	if fingerprint == "" {
		return nil, nil
	}
	var video models.Video
	err := store.conn.WithContext(ctx).
		Where("fingerprint = ?", fingerprint).
		First(&video).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get video by fingerprint: %w", err)
	}
	return &video, nil
}

// SaveVideo inserts or updates a video based on its primary key.
func (store *Store) SaveVideo(ctx context.Context, video *models.Video) error {
	if video == nil {
		return errors.New("video is nil")
	}
	if err := store.conn.WithContext(ctx).Omit("watched_ms", "subtitle_settings", "media_info", "manual_scraped_at").Save(video).Error; err != nil {
		return fmt.Errorf("save video %d: %w", video.ID, err)
	}
	return nil
}

// CreateVideo inserts a new video record.
func (store *Store) CreateVideo(ctx context.Context, video *models.Video) error {
	if video == nil {
		return errors.New("video is nil")
	}
	if err := store.conn.WithContext(ctx).Create(video).Error; err != nil {
		return fmt.Errorf("create video %q: %w", video.Fingerprint, err)
	}
	return nil
}

// DeleteByIDs removes videos by their identifiers.
func (store *Store) DeleteByIDs(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := store.conn.WithContext(ctx).Where("id IN ?", ids).Delete(&models.Video{}).Error; err != nil {
		return fmt.Errorf("delete videos: %w", err)
	}
	return nil
}

// IncrementVideoPlayCount increments the play count for a video if it has an active location.
func (store *Store) IncrementVideoPlayCount(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("video id cannot be zero")
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Video{}).
		Where("id = ?", id).
		Where("EXISTS (?)", store.activeVideoLocationSubquery(ctx)).
		UpdateColumn("play_count", gorm.Expr("COALESCE(play_count, 0) + 1")).Error; err != nil {
		return fmt.Errorf("increment play count: %w", err)
	}
	return nil
}

// IncrementVideoPlayCountByPath increments the play count for a video located at a directory path + relative path.
func (store *Store) IncrementVideoPlayCountByPath(ctx context.Context, dirPath, relPath string) error {
	videoID, err := store.GetVideoIDByPath(ctx, dirPath, relPath)
	if err != nil {
		return err
	}
	if videoID == 0 {
		return nil
	}

	return store.IncrementVideoPlayCount(ctx, videoID)
}
