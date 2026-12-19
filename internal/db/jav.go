package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
	"javboss/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// JavTagCount represents a JAV tag with associated work count.
type JavTagCount struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	SimplifiedName string `json:"simplified_name,omitempty"`
	CategoryID     *int64 `json:"category_id,omitempty"`
	Category       string `json:"category,omitempty"`
	Provider       int    `json:"provider"`
	Count          int64  `json:"count"`
}

// JavTagOrganizeResult summarizes a JavBus category import.
type JavTagOrganizeResult struct {
	RemoteTagCount    int `json:"remote_tag_count"`
	MatchedTagCount   int `json:"matched_tag_count"`
	UpdatedTagCount   int `json:"updated_tag_count"`
	UnmatchedTagCount int `json:"unmatched_tag_count"`
}

// JavPrefixSummary represents an aggregated JAV code prefix.
type JavPrefixSummary struct {
	Prefix       string `json:"prefix"`
	StudioID     *int64 `json:"studio_id"`
	StudioName   string `json:"studio_name"`
	IsUncensored *bool  `json:"is_uncensored"`
	WorkCount    int64  `json:"work_count"`
	SampleCode   string `json:"sample_code"`
}

// JavStudioCodePrefixSummary represents a code prefix attached to a studio.
type JavStudioCodePrefixSummary struct {
	Prefix    string `json:"prefix"`
	WorkCount int64  `json:"work_count"`
}

// JavFilterOptionSearches contains independent searches for each filter facet.
type JavFilterOptionSearches struct {
	Prefix string
	Idol   string
	Tag    string
	Studio string
	Series string
}

// JavFilterOptions contains filter candidates whose counts are scoped to the
// currently matching JAV works. A candidate count is the result size after
// adding that candidate to the current filters.
type JavFilterOptions struct {
	Total              int64              `json:"total"`
	NoSeriesCount      int64              `json:"no_series_count"`
	UnknownSeriesCount int64              `json:"unknown_series_count"`
	SoloCount          int64              `json:"solo_count"`
	Prefixes           []JavPrefixSummary `json:"prefixes"`
	Idols              []JavIdolSummary   `json:"idols"`
	Tags               []JavTagCount      `json:"tags"`
	Studios            []JavStudioSummary `json:"studios"`
	Series             []JavSeriesSummary `json:"series"`
}

func javCodePrefixSQL(column string) string {
	return fmt.Sprintf("CASE WHEN INSTR(%[1]s, '-') > 1 AND (INSTR(%[1]s, '_') = 0 OR INSTR(%[1]s, '-') < INSTR(%[1]s, '_')) THEN UPPER(SUBSTR(%[1]s, 1, INSTR(%[1]s, '-') - 1)) WHEN INSTR(%[1]s, '_') > 1 THEN UPPER(SUBSTR(%[1]s, 1, INSTR(%[1]s, '_') - 1)) ELSE '' END", column)
}

// JavScanVideo contains the fields the scanner needs to resolve or refresh JAV metadata.
type JavScanVideo struct {
	Revision          string    `gorm:"column:revision"`
	LocationID        int64     `gorm:"column:location_id"`
	VideoID           int64     `gorm:"column:video_id"`
	Filename          string    `gorm:"column:filename"`
	JavID             *int64    `gorm:"column:jav_id"`
	JavCode           string    `gorm:"column:jav_code"`
	UpdatedAt         time.Time `gorm:"column:updated_at"`
	DurationSec       int64     `gorm:"column:duration_sec"`
	JavScrapeOverride string    `gorm:"column:jav_scrape_override"`
}

// JavUpdateInput contains user-editable JAV metadata fields.
type JavUpdateInput struct {
	StudioName        string
	SeriesName        string
	IdolNames         []string
	ScrapedTagNames   []string
	UserTagNames      []string
	IsUncensored      *bool
	ClearMovieType    bool
	Title             *string
	ZhTitle           *string
	StudioID          *int64
	SeriesID          *int64
	NoSeries          *bool
	IdolIDs           *[]int64
	UserTagIDs        *[]int64
	ScrapedTagIDs     *[]int64
	ReleaseUnix       *int64
	DurationMin       *int
	FavoriteRating    *float64
	CoverCropPosition *float64 // Horizontal position from 0 (left) to 1 (right).
}

// JavIdolUpdateInput contains user-editable JAV idol profile fields.
type JavIdolUpdateInput struct {
	Name        string
	RomanName   string
	ChineseName string
	HeightCM    *int
	BirthDate   *time.Time
	Bust        *int
	Waist       *int
	Hips        *int
	Cup         *int
	Aliases     []string
}

// JavStudioUpdateInput contains user-editable JAV studio fields.
type JavStudioUpdateInput struct {
	Name    string
	Aliases []string
}

// JavEnrichmentItem contains a JAV row that needs metadata backfill.
type JavEnrichmentItem struct {
	ID           int64  `gorm:"column:id"`
	Code         string `gorm:"column:code"`
	ReleaseUnix  int64  `gorm:"column:release_unix"`
	StudioID     *int64 `gorm:"column:studio_id"`
	SeriesID     *int64 `gorm:"column:series_id"`
	NoSeries     bool   `gorm:"column:no_series"`
	IsUncensored *bool  `gorm:"column:is_uncensored"`
}

// sameMovie guards against edits made while a provider request was in flight.
func (item JavEnrichmentItem) sameMovie(current *models.Jav) bool {
	return item.Code == current.Code && metadata.MatchesReleaseDate(current.ReleaseUnix, item.ReleaseUnix)
}

// GetJav returns one JAV record with visible files and tags.
func (store *Store) GetJav(ctx context.Context, javID int64, directoryIDs []int64) (*models.Jav, error) {
	if javID <= 0 {
		return nil, errors.New("jav id must be positive")
	}

	var item models.Jav
	query := store.conn.WithContext(ctx).
		Preload("Studio").
		Preload("Idols").
		Preload("Series").
		Where("id = ?", javID)
	if err := query.First(&item).Error; err != nil {
		return nil, fmt.Errorf("get jav: %w", err)
	}
	items := []models.Jav{item}
	if err := store.attachJavLocationVideos(ctx, items, directoryIDs); err != nil {
		return nil, err
	}
	if err := store.attachVisibleJavTags(ctx, items); err != nil {
		return nil, err
	}
	if err := store.attachJavFavoriteCounts(ctx, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// SearchJav lists Jav metadata filtered by idol IDs/tag IDs/search with pagination and sorting.
func (store *Store) SearchJav(ctx context.Context, idolIDs []int64, tagIDs []int64, search, sort string, limit, offset int, seed *int64, directoryIDs []int64, filterIDs ...int64) ([]models.Jav, int64, error) {
	return store.SearchJavWithPrefix(ctx, idolIDs, tagIDs, search, "", sort, limit, offset, seed, directoryIDs, filterIDs...)
}

// UnknownSeriesID is a filter value only. Stored series IDs are always positive or NULL.
const UnknownSeriesID int64 = -1

// JavSearchFilters contains optional filters for a JAV list query.
type JavSearchFilters struct {
	StudioID          int64
	SeriesID          int64
	NoSeries          bool
	SoloOnly          bool
	ActorCounts       []int64
	MovieType         string
	FavoriteGroupID   int64
	FavoriteRatingMin *float64
	FavoriteRatingMax *float64
}

// SearchJavWithPrefix lists Jav metadata filtered by an exact code prefix plus other filters.
func (store *Store) SearchJavWithPrefix(ctx context.Context, idolIDs []int64, tagIDs []int64, search, prefix, sort string, limit, offset int, seed *int64, directoryIDs []int64, filterIDs ...int64) ([]models.Jav, int64, error) {
	studioID, seriesID, soloOnly, favoriteGroupID := javFilterOptions(filterIDs)
	return store.SearchJavWithPrefixFilters(ctx, idolIDs, tagIDs, search, prefix, sort, limit, offset, seed, directoryIDs, JavSearchFilters{
		StudioID:        studioID,
		SeriesID:        seriesID,
		SoloOnly:        soloOnly,
		FavoriteGroupID: favoriteGroupID,
	})
}

// SearchJavWithPrefixFilters lists JAV metadata using the complete filter set.
func (store *Store) SearchJavWithPrefixFilters(ctx context.Context, idolIDs []int64, tagIDs []int64, search, prefix, sort string, limit, offset int, seed *int64, directoryIDs []int64, filters JavSearchFilters) ([]models.Jav, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	idolIDs = uniqueInt64s(idolIDs)
	tagIDs = uniqueInt64s(tagIDs)
	search = strings.TrimSpace(search)
	prefix = normalizeJavCodePrefix(prefix)
	sort = strings.ToLower(strings.TrimSpace(sort))

	filtered := store.buildJavFilter(ctx, idolIDs, tagIDs, search, prefix, directoryIDs, filters)

	// Count on a cloned query to avoid mutating the main one.
	countBase := store.buildJavFilter(ctx, idolIDs, tagIDs, search, prefix, directoryIDs, filters)
	countQuery := countBase.Select("DISTINCT jav.id")
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav: %w", err)
	}

	var items []models.Jav
	order := "jav.created_at DESC, jav.id DESC"
	var orderExpr clause.Expr
	useExpr := false
	switch sort {
	case "code", "code_asc":
		order = "jav.code ASC, jav.id ASC"
	case "code_desc":
		order = "jav.code DESC, jav.id DESC"
	case "duration", "duration_desc":
		order = "jav.duration_min DESC, jav.created_at DESC, jav.id DESC"
	case "duration_asc":
		order = "jav.duration_min ASC, jav.created_at ASC, jav.id ASC"
	case "watched", "watched_desc", "play_count", "play_count_desc":
		// Legacy play-count sort values now use the JAV's cumulative watch time.
		order = "jav.watched_ms DESC, jav.created_at DESC, jav.id DESC"
	case "watched_asc", "play_count_asc":
		order = "jav.watched_ms ASC, jav.created_at ASC, jav.id ASC"
	case "release", "release_desc":
		order = "jav.release_unix IS NULL, jav.release_unix DESC, jav.code ASC, jav.id ASC"
	case "release_asc":
		order = "jav.release_unix IS NULL, jav.release_unix ASC, jav.code ASC, jav.id ASC"
	case "favorite_rating", "favorite_rating_desc":
		order = "jav.favorite_rating DESC, jav.created_at DESC, jav.id DESC"
	case "favorite_rating_asc":
		order = "jav.favorite_rating = 0 ASC, jav.favorite_rating ASC, jav.created_at DESC, jav.id DESC"
	case "recent_asc":
		order = "jav.created_at ASC, jav.id ASC"
	case "random":
		if seed != nil && *seed > 0 {
			orderExpr = javRandomOrder(*seed)
			useExpr = true
		} else {
			order = "RANDOM()"
		}
	case "recent", "":
		// default order
	default:
		// ignore unknown values
	}
	query := filtered.
		Preload("Studio").
		Preload("Idols").
		Preload("Series").
		Limit(limit).
		Offset(offset)
	if useExpr {
		query = query.Order(clause.OrderBy{Expression: orderExpr})
	} else {
		query = query.Order(order)
	}
	if err := query.Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav: %w", err)
	}
	if err := store.attachJavLocationVideos(ctx, items, directoryIDs); err != nil {
		return nil, 0, err
	}
	if err := store.attachVisibleJavTags(ctx, items); err != nil {
		return nil, 0, err
	}
	if err := store.attachJavFavoriteCounts(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListJavPrefixes returns visible JAV code prefixes with studio, censor status, and work count.
func (store *Store) ListJavPrefixes(ctx context.Context, directoryIDs []int64) ([]JavPrefixSummary, error) {
	prefixExpr := javCodePrefixSQL("j.code")
	query := store.conn.WithContext(ctx).
		Table("jav j").
		Select(prefixExpr + " AS prefix, j.studio_id, COALESCE(js.name, '') AS studio_name, j.is_uncensored, COUNT(DISTINCT j.id) AS work_count, MIN(j.code) AS sample_code").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("LEFT JOIN jav_studio js ON js.id = j.studio_id").
		Where(prefixExpr + " <> ''").
		Where(activeDirectoryWhereSQL("d")).
		Group(prefixExpr + ", j.studio_id, js.name, j.is_uncensored").
		Order("work_count DESC, prefix ASC, studio_name ASC")
	query = applyDirectoryFilter(query, "vl", directoryIDs)

	var rows []JavPrefixSummary
	if err := query.Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list jav prefixes: %w", err)
	}
	return rows, nil
}

func (store *Store) attachVisibleJavTags(ctx context.Context, items []models.Jav) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	indexByID := make(map[int64]int, len(items))
	for i, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
			indexByID[item.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}

	type row struct {
		JavID    int64  `gorm:"column:jav_id"`
		ID       int64  `gorm:"column:id"`
		Name     string `gorm:"column:name"`
		Provider int    `gorm:"column:provider"`
	}
	var rows []row
	if err := store.conn.WithContext(ctx).
		Table("jav_tag_map jtm").
		Select("jtm.jav_id, jt.id, jt.name, jtm.provider").
		Joins("JOIN jav_tag jt ON jt.id = jtm.jav_tag_id").
		Where("jtm.jav_id IN ?", ids).
		Where("jtm.provider IN ?", visibleJavTagProviders()).
		Order("jtm.jav_id, jt.name, jtm.provider").
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("load jav tags: %w", err)
	}
	for _, r := range rows {
		i, ok := indexByID[r.JavID]
		if !ok {
			continue
		}
		items[i].Tags = append(items[i].Tags, models.JavTag{
			ID:             r.ID,
			Name:           r.Name,
			SimplifiedName: util.SimplifyChineseName(r.Name),
			Provider:       r.Provider,
		})
	}
	return nil
}

func (store *Store) attachJavLocationVideos(ctx context.Context, items []models.Jav, directoryIDs []int64) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	var locations []models.VideoLocation
	query := store.conn.WithContext(ctx).
		Model(&models.VideoLocation{}).
		Joins("JOIN directory ON directory.id = video_location.directory_id").
		Where("video_location.jav_id IN ?", ids).
		Where(activeDirectoryWhereSQL("directory")).
		Order("video_location.jav_id, video_location.id").
		Preload("DirectoryRef").
		Preload("Video").
		Preload("Video.Tags")
	query = applyDirectoryFilter(query, "video_location", directoryIDs)
	if err := query.
		Find(&locations).Error; err != nil {
		return fmt.Errorf("load jav video locations: %w", err)
	}

	byJavID := make(map[int64][]models.Video, len(ids))
	for _, loc := range locations {
		if loc.JavID == nil || *loc.JavID == 0 {
			continue
		}
		if loc.Video.ID == 0 {
			continue
		}
		video := videoFromLocation(loc)
		byJavID[*loc.JavID] = append(byJavID[*loc.JavID], video)
	}
	for i := range items {
		items[i].Videos = byJavID[items[i].ID]
	}
	return nil
}

// ListJavsForDirectoryProcessing returns every JAV with an active video location
// in directoryID, including the metadata and locations needed by filesystem jobs.
func (store *Store) ListJavsForDirectoryProcessing(ctx context.Context, directoryID int64) ([]models.Jav, error) {
	if directoryID <= 0 {
		return nil, errors.New("directory id must be positive")
	}

	var items []models.Jav
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Preload("Studio").
		Preload("Idols").
		Preload("Series").
		Where(`EXISTS (
			SELECT 1
			FROM video_location vl
			JOIN directory d ON d.id = vl.directory_id
			WHERE vl.jav_id = jav.id
				AND vl.directory_id = ?
				AND COALESCE(d.is_delete, 0) = 0
				AND COALESCE(d.missing, 0) = 0
		)`, directoryID).
		Order("jav.code, jav.id").
		Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list JAVs for directory processing: %w", err)
	}
	if err := store.attachJavLocationVideos(ctx, items, []int64{directoryID}); err != nil {
		return nil, err
	}
	if err := store.attachVisibleJavTags(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// UpdateJav applies user edits to one JAV record.
func (store *Store) UpdateJav(ctx context.Context, javID int64, input JavUpdateInput, directoryIDs []int64) (*models.Jav, error) {
	if javID <= 0 {
		return nil, errors.New("jav id must be positive")
	}
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var javRec models.Jav
		if err := tx.Select("id", "studio_id", "title").Where("id = ?", javID).First(&javRec).Error; err != nil {
			return fmt.Errorf("find jav: %w", err)
		}

		updates := map[string]any{}
		if input.Title != nil {
			updates["title"] = strings.TrimSpace(*input.Title)
			if updates["title"] != javRec.Title {
				updates["zh_title"] = ""
			}
		}
		if input.ZhTitle != nil {
			updates["zh_title"] = strings.TrimSpace(*input.ZhTitle)
		}
		if input.ReleaseUnix != nil {
			releaseUnix := *input.ReleaseUnix
			if releaseUnix < 0 {
				releaseUnix = 0
			}
			updates["release_unix"] = releaseUnix
		}
		if input.DurationMin != nil {
			durationMin := *input.DurationMin
			if durationMin < 0 {
				durationMin = 0
			}
			updates["duration_min"] = durationMin
		}
		if input.FavoriteRating != nil {
			favoriteRating := *input.FavoriteRating
			if math.IsNaN(favoriteRating) || math.IsInf(favoriteRating, 0) ||
				favoriteRating < 0 || favoriteRating > 5 || favoriteRating*2 != math.Trunc(favoriteRating*2) {
				return errors.New("favorite rating must be 0 or between 0.5 and 5 in 0.5 increments")
			}
			updates["favorite_rating"] = favoriteRating
		}
		if input.CoverCropPosition != nil {
			position := *input.CoverCropPosition
			if math.IsNaN(position) || math.IsInf(position, 0) || position < 0 || position > 1 {
				return errors.New("cover crop position must be between 0 and 1")
			}
			updates["cover_crop_position"] = position
		}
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
			javRec.StudioID = &studio.ID
		} else if input.StudioID != nil {
			studioID := *input.StudioID
			if studioID <= 0 {
				updates["studio_id"] = nil
				javRec.StudioID = nil
			} else {
				var studio models.JavStudio
				if err := tx.Select("id").Where("id = ?", studioID).First(&studio).Error; err != nil {
					return fmt.Errorf("find jav studio: %w", err)
				}
				updates["studio_id"] = studio.ID
				javRec.StudioID = &studio.ID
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
			series, err := ensureSeriesWithStudioTx(tx, input.SeriesName, javRec.StudioID)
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
		if len(updates) > 0 {
			if err := tx.Model(&models.Jav{}).Where("id = ?", javID).Updates(updates).Error; err != nil {
				return fmt.Errorf("update jav metadata: %w", err)
			}
		}
		if input.IdolIDs != nil || len(input.IdolNames) > 0 {
			var ids []int64
			if input.IdolIDs != nil {
				ids = append(ids, (*input.IdolIDs)...)
			}
			created, err := ensureJavIdolsTx(tx, input.IdolNames)
			if err != nil {
				return err
			}
			for _, item := range created {
				ids = append(ids, item.ID)
			}
			if err := replaceJavIdolsTx(tx, javID, ids); err != nil {
				return err
			}
		}
		if input.UserTagIDs != nil || len(input.UserTagNames) > 0 {
			ids, err := resolveJavEditTagIDsTx(tx, input.UserTagIDs, input.UserTagNames, metadata.ProviderUser)
			if err != nil {
				return err
			}
			if err := replaceJavUserTagsTx(tx, []int64{javID}, ids); err != nil {
				return err
			}
		}
		if input.ScrapedTagIDs != nil || len(input.ScrapedTagNames) > 0 {
			ids, err := resolveJavEditTagIDsTx(tx, input.ScrapedTagIDs, input.ScrapedTagNames, metadata.ProviderManualScrape)
			if err != nil {
				return err
			}
			if err := replaceJavScrapedTagsTx(tx, javID, ids); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return store.GetJav(ctx, javID, directoryIDs)
}

// ListJavTags returns JAV tags with the number of works for each tag.
func (store *Store) ListJavTags(ctx context.Context, directoryIDs []int64) ([]JavTagCount, error) {
	return store.listJavTags(ctx, directoryIDs, nil)
}

func javRandomOrder(seed int64) clause.Expr {
	return clause.Expr{SQL: "stable_random_rank(jav.id, ?), jav.id", Vars: []any{seed}}
}

// ListJavTagFilterOptions returns all visible tags, including zero-count tags,
// with distinct work counts scoped to the current JAV query. A seed restricts
// counts to the same bounded random sample as the list.
func (store *Store) ListJavTagFilterOptions(ctx context.Context, idolIDs, tagIDs []int64, search, prefix string, filters JavSearchFilters, seed *int64, limit int) ([]JavTagCount, error) {
	matched := store.buildJavFilter(ctx, uniqueInt64s(idolIDs), uniqueInt64s(tagIDs), strings.TrimSpace(search), normalizeJavCodePrefix(prefix), nil, filters).Select("jav.id")
	if seed != nil && *seed > 0 {
		if limit <= 0 {
			limit = 100
		}
		matched = matched.Order(clause.OrderBy{Expression: javRandomOrder(*seed)}).Limit(limit)
	}
	return store.listJavTags(ctx, nil, matched)
}

func (store *Store) listJavTags(ctx context.Context, directoryIDs []int64, matched *gorm.DB) ([]JavTagCount, error) {
	scrapedTags, err := store.listJavTagsForProviders(ctx, directoryIDs, visibleScrapedJavTagProviders(), int(metadata.ProviderJavBus), matched)
	if err != nil {
		return nil, err
	}
	userTags, err := store.listJavTagsForProviders(ctx, directoryIDs, []int{int(metadata.ProviderUser)}, int(metadata.ProviderUser), matched)
	if err != nil {
		return nil, err
	}
	tags := append(scrapedTags, userTags...)
	for i := range tags {
		tags[i].SimplifiedName = util.SimplifyChineseName(tags[i].Name)
	}
	return tags, nil
}

func (store *Store) listJavTagsForProviders(ctx context.Context, directoryIDs []int64, providers []int, outputProvider int, matched *gorm.DB) ([]JavTagCount, error) {
	if len(providers) == 0 {
		return nil, nil
	}
	var tags []JavTagCount
	activeLocationSQL := activeDirectoryWhereSQL("d") + directoryFilterSQL("vl", directoryIDs)
	isUser := outputProvider == int(metadata.ProviderUser)
	tagMapJoin := "LEFT JOIN jav_tag_map jtm ON jtm.jav_tag_id = jt.id AND jtm.provider IN ?"
	query := store.conn.WithContext(ctx).
		Table("jav_tag jt").
		Joins(tagMapJoin, providers).
		Joins("LEFT JOIN jav_tag_category jtc ON jtc.id = jt.category_id").
		Where("COALESCE(jt.is_user, 0) = ?", isUser)
	countSQL := "COUNT(DISTINCT CASE WHEN " + activeLocationSQL + " THEN jtm.jav_id END)"
	if matched != nil {
		query = query.Joins("LEFT JOIN (?) matched ON matched.id = jtm.jav_id", matched)
		countSQL = "COUNT(DISTINCT matched.id)"
	} else {
		query = query.Joins("LEFT JOIN video_location vl ON vl.jav_id = jtm.jav_id").
			Joins("LEFT JOIN directory d ON d.id = vl.directory_id")
	}
	query = query.Select("jt.id, jt.name, jt.category_id, jtc.name AS category, ? AS provider, "+countSQL+" AS count", outputProvider)
	if !isUser {
		query = query.Where("jtm.jav_tag_id IS NOT NULL OR NOT EXISTS (SELECT 1 FROM jav_tag_map jtm_any WHERE jtm_any.jav_tag_id = jt.id)")
	}
	if err := query.
		Group("jt.id, jt.name, jt.category_id, jtc.name").
		Order("jt.name").
		Scan(&tags).Error; err != nil {
		return nil, fmt.Errorf("list jav tags: %w", err)
	}
	return tags, nil
}

// ListJavTagCategories returns every manually or automatically created category.
func (store *Store) ListJavTagCategories(ctx context.Context) ([]models.JavTagCategory, error) {
	var categories []models.JavTagCategory
	if err := store.conn.WithContext(ctx).Order("sort_order, id").Find(&categories).Error; err != nil {
		return nil, fmt.Errorf("list jav tag categories: %w", err)
	}
	return categories, nil
}

// CreateJavTagCategory creates an empty category that tags can be moved into.
func (store *Store) CreateJavTagCategory(ctx context.Context, name string) (*models.JavTagCategory, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("category name cannot be empty")
	}
	category := models.JavTagCategory{Name: name}
	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var maxSortOrder int
		if err := tx.Model(&models.JavTagCategory{}).
			Select("COALESCE(MAX(sort_order), -1)").
			Scan(&maxSortOrder).Error; err != nil {
			return fmt.Errorf("find last jav tag category position: %w", err)
		}
		category.SortOrder = maxSortOrder + 1
		return tx.Create(&category).Error
	}); err != nil {
		return nil, fmt.Errorf("create jav tag category %q: %w", name, err)
	}
	return &category, nil
}

// ReorderJavTagCategories saves the complete category order. ID 0 reserves a
// sortable position for the virtual default category without storing a row.
func (store *Store) ReorderJavTagCategories(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errors.New("category ids are required")
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 0 {
			return errors.New("category ids cannot be negative")
		}
		if _, exists := seen[id]; exists {
			return errors.New("category ids must be unique")
		}
		seen[id] = struct{}{}
	}
	if _, hasDefaultCategory := seen[0]; !hasDefaultCategory {
		return errors.New("category order must include the default category")
	}
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var storedIDs []int64
		if err := tx.Model(&models.JavTagCategory{}).Pluck("id", &storedIDs).Error; err != nil {
			return fmt.Errorf("list jav tag categories for reorder: %w", err)
		}
		if len(storedIDs)+1 != len(ids) {
			return errors.New("category order must include every category")
		}
		stored := make(map[int64]struct{}, len(storedIDs))
		for _, id := range storedIDs {
			stored[id] = struct{}{}
		}
		for sortOrder, id := range ids {
			if id == 0 {
				continue
			}
			if _, exists := stored[id]; !exists {
				return fmt.Errorf("jav tag category %d not found", id)
			}
			if err := tx.Model(&models.JavTagCategory{}).
				Where("id = ?", id).
				Update("sort_order", sortOrder).Error; err != nil {
				return fmt.Errorf("update jav tag category %d position: %w", id, err)
			}
		}
		return nil
	})
}

// RenameJavTagCategory changes a category name without changing tag membership.
func (store *Store) RenameJavTagCategory(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if id <= 0 {
		return errors.New("category id must be positive")
	}
	if name == "" {
		return errors.New("category name cannot be empty")
	}
	result := store.conn.WithContext(ctx).
		Model(&models.JavTagCategory{}).
		Where("id = ?", id).
		Update("name", name)
	if result.Error != nil {
		return fmt.Errorf("rename jav tag category: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteJavTagCategory removes a category and leaves its tags uncategorized.
func (store *Store) DeleteJavTagCategory(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("category id must be positive")
	}
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var categories []models.JavTagCategory
		if err := tx.Order("sort_order, id").Find(&categories).Error; err != nil {
			return fmt.Errorf("list jav tag categories for delete: %w", err)
		}
		categoryOrder := javTagCategoryOrderWithDefault(categories)
		found := false
		nextOrder := make([]int64, 0, len(categoryOrder)-1)
		for _, categoryID := range categoryOrder {
			if categoryID == id {
				found = true
				continue
			}
			nextOrder = append(nextOrder, categoryID)
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Model(&models.JavTag{}).Where("category_id = ?", id).Update("category_id", nil).Error; err != nil {
			return fmt.Errorf("clear jav tag category: %w", err)
		}
		result := tx.Delete(&models.JavTagCategory{}, id)
		if result.Error != nil {
			return fmt.Errorf("delete jav tag category: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		for sortOrder, categoryID := range nextOrder {
			if categoryID == 0 {
				continue
			}
			if err := tx.Model(&models.JavTagCategory{}).
				Where("id = ?", categoryID).
				Update("sort_order", sortOrder).Error; err != nil {
				return fmt.Errorf("normalize jav tag category %d position after delete: %w", categoryID, err)
			}
		}
		return nil
	})
}

func javTagCategoryOrderWithDefault(categories []models.JavTagCategory) []int64 {
	occupiedSortOrders := make(map[int]struct{}, len(categories))
	for _, category := range categories {
		if category.SortOrder >= 0 {
			occupiedSortOrders[category.SortOrder] = struct{}{}
		}
	}
	defaultSortOrder := 0
	for {
		if _, occupied := occupiedSortOrders[defaultSortOrder]; !occupied {
			break
		}
		defaultSortOrder++
	}

	type orderedCategory struct {
		id        int64
		sortOrder int
	}
	ordered := make([]orderedCategory, 0, len(categories)+1)
	for _, category := range categories {
		ordered = append(ordered, orderedCategory{id: category.ID, sortOrder: category.SortOrder})
	}
	ordered = append(ordered, orderedCategory{id: 0, sortOrder: defaultSortOrder})
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].sortOrder != ordered[j].sortOrder {
			return ordered[i].sortOrder < ordered[j].sortOrder
		}
		return ordered[i].id < ordered[j].id
	})

	ids := make([]int64, 0, len(ordered))
	for _, category := range ordered {
		ids = append(ids, category.id)
	}
	return ids
}

// AssignJavTagsCategory moves multiple tags into one category. A nil category
// leaves the selected tags uncategorized.
func (store *Store) AssignJavTagsCategory(ctx context.Context, tagIDs []int64, categoryID *int64) error {
	cleanTagIDs := uniqueInt64s(tagIDs)
	if len(cleanTagIDs) == 0 {
		return errors.New("tag ids are required")
	}
	if categoryID != nil {
		if *categoryID <= 0 {
			return errors.New("category id must be positive")
		}
		var count int64
		if err := store.conn.WithContext(ctx).Model(&models.JavTagCategory{}).Where("id = ?", *categoryID).Count(&count).Error; err != nil {
			return fmt.Errorf("find jav tag category: %w", err)
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.JavTag{}).
		Where("id IN ?", cleanTagIDs).
		Update("category_id", categoryID).Error; err != nil {
		return fmt.Errorf("assign jav tag category: %w", err)
	}
	return nil
}

// OrganizeJavTagCategories applies the category map fetched from JavBus to
// matching JAV tags while preserving manual categories on unmatched tags.
func (store *Store) OrganizeJavTagCategories(ctx context.Context, genres []metadata.GenreCategory) (*JavTagOrganizeResult, error) {
	exactCategoryNames := make(map[string]string, len(genres))
	normalizedCategoryNames := make(map[string]string, len(genres))
	remoteNames := make(map[string]struct{}, len(genres))
	categoryNames := make(map[string]struct{})
	categoryNameOrder := make([]string, 0)
	for _, genre := range genres {
		name := strings.TrimSpace(genre.Name)
		category := util.SimplifyChineseName(genre.Category)
		if name == "" || category == "" {
			continue
		}
		if _, exists := exactCategoryNames[name]; !exists {
			exactCategoryNames[name] = category
		}
		normalizedName := normalizeJavTagCategoryName(name)
		if _, exists := normalizedCategoryNames[normalizedName]; normalizedName != "" && !exists {
			normalizedCategoryNames[normalizedName] = category
		}
		remoteNames[name] = struct{}{}
		if _, exists := categoryNames[category]; !exists {
			categoryNames[category] = struct{}{}
			categoryNameOrder = append(categoryNameOrder, category)
		}
	}
	if len(exactCategoryNames) == 0 {
		return nil, errors.New("javbus category map is empty")
	}

	result := &JavTagOrganizeResult{RemoteTagCount: len(remoteNames)}
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var storedCategories []models.JavTagCategory
		if err := tx.Where("name IN ?", categoryNameOrder).Find(&storedCategories).Error; err != nil {
			return fmt.Errorf("load jav tag categories: %w", err)
		}
		categoryIDs := make(map[string]int64, len(storedCategories))
		for _, category := range storedCategories {
			categoryIDs[category.Name] = category.ID
		}
		var maxSortOrder int
		if err := tx.Model(&models.JavTagCategory{}).
			Select("COALESCE(MAX(sort_order), -1)").
			Scan(&maxSortOrder).Error; err != nil {
			return fmt.Errorf("find last jav tag category position: %w", err)
		}
		for _, name := range categoryNameOrder {
			if _, exists := categoryIDs[name]; exists {
				continue
			}
			maxSortOrder++
			category := models.JavTagCategory{Name: name, SortOrder: maxSortOrder}
			if err := tx.Create(&category).Error; err != nil {
				return fmt.Errorf("create jav tag category %q: %w", name, err)
			}
			categoryIDs[name] = category.ID
		}

		var tags []models.JavTag
		if err := tx.Order("id").Find(&tags).Error; err != nil {
			return fmt.Errorf("list jav tags for category organization: %w", err)
		}
		for _, tag := range tags {
			categoryName, matched := exactCategoryNames[strings.TrimSpace(tag.Name)]
			if !matched {
				categoryName, matched = normalizedCategoryNames[normalizeJavTagCategoryName(tag.Name)]
			}
			if !matched {
				result.UnmatchedTagCount++
				continue
			}
			result.MatchedTagCount++
			id := categoryIDs[categoryName]
			categoryID := &id
			if equalOptionalInt64(tag.CategoryID, categoryID) {
				continue
			}
			if err := tx.Model(&models.JavTag{}).Where("id = ?", tag.ID).Update("category_id", categoryID).Error; err != nil {
				return fmt.Errorf("update jav tag %d category: %w", tag.ID, err)
			}
			result.UpdatedTagCount++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func equalOptionalInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func normalizeJavTagCategoryName(name string) string {
	return strings.ToLower(util.SimplifyChineseName(strings.TrimSpace(name)))
}

func visibleScrapedJavTagProviders() []int {
	return []int{
		int(metadata.ProviderJavBus),
		int(metadata.ProviderJavDB),
		int(metadata.ProviderJavDBAPI),
		int(metadata.ProviderAvmoo),
		int(metadata.ProviderAvsox),
		int(metadata.ProviderJavMenu),
		int(metadata.ProviderJPHoo),
		int(metadata.ProviderAirAV),
		int(metadata.ProviderFreeJavBT),
		int(metadata.ProviderManualScrape),
	}
}

func visibleJavTagProviders() []int {
	providers := visibleScrapedJavTagProviders()
	providers = append(providers, int(metadata.ProviderUser))
	return providers
}

// CreateJavTag creates a user-defined JAV tag.
func (store *Store) CreateJavTag(ctx context.Context, name string) (*models.JavTag, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("tag name cannot be empty")
	}

	var tag models.JavTag
	err := store.conn.WithContext(ctx).Where("name = ? AND is_user = ?", name, true).First(&tag).Error
	if err == nil {
		tag.Provider = int(metadata.ProviderUser)
		return &tag, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("find jav tag %q: %w", name, err)
	}
	tag = models.JavTag{Name: name, IsUser: true}
	if err := store.conn.WithContext(ctx).Create(&tag).Error; err != nil {
		return nil, fmt.Errorf("create jav tag %q: %w", name, err)
	}
	tag.Provider = int(metadata.ProviderUser)
	return &tag, nil
}

// CreateJavScrapedTag creates or returns a manually entered scraped JAV tag.
func (store *Store) CreateJavScrapedTag(ctx context.Context, name string) (*models.JavTag, error) {
	names, err := normalizeScrapedJavTagNames([]string{name})
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("tag name cannot be empty")
	}

	tag := models.JavTag{Name: names[0], IsUser: false}
	if err := store.conn.WithContext(ctx).
		Where("name = ? AND is_user = ?", tag.Name, false).
		FirstOrCreate(&tag).Error; err != nil {
		return nil, fmt.Errorf("create scraped jav tag %q: %w", tag.Name, err)
	}
	tag.Provider = int(metadata.ProviderManualScrape)
	return &tag, nil
}

// CreateJavIdol creates an idol or returns the existing idol matching the name or an alias.
func (store *Store) CreateJavIdol(ctx context.Context, name string) (*models.JavIdol, error) {
	var idol models.JavIdol
	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		resolved, err := findOrCreateJavIdolByNameOrAliasTx(tx, name)
		if err != nil {
			return err
		}
		idol = resolved
		return nil
	}); err != nil {
		return nil, fmt.Errorf("create jav idol %q: %w", strings.TrimSpace(name), err)
	}
	return &idol, nil
}

// RenameJavTag renames a JAV tag.
func (store *Store) RenameJavTag(ctx context.Context, id int64, newName string) error {
	newName = strings.TrimSpace(newName)
	if id == 0 {
		return errors.New("tag id cannot be zero")
	}
	if newName == "" {
		return errors.New("tag name cannot be empty")
	}

	var tag models.JavTag
	if err := store.conn.WithContext(ctx).First(&tag, id).Error; err != nil {
		return fmt.Errorf("find jav tag: %w", err)
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.JavTag{}).
		Where("id = ?", id).
		Updates(map[string]any{"name": newName, "category_id": nil}).Error; err != nil {
		return fmt.Errorf("rename jav tag: %w", err)
	}
	return nil
}

// DeleteJavTag removes a JAV tag and detaches it from all providers and associated entries.
func (store *Store) DeleteJavTag(ctx context.Context, id int64) error {
	if id == 0 {
		return errors.New("tag id cannot be zero")
	}

	var tag models.JavTag
	if err := store.conn.WithContext(ctx).First(&tag, id).Error; err != nil {
		return fmt.Errorf("find jav tag: %w", err)
	}
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("jav_tag_id = ?", id).Delete(&models.JavTagMap{}).Error; err != nil {
			return fmt.Errorf("delete jav tag relations: %w", err)
		}
		if err := deleteJavTagIfUnusedTx(tx, id); err != nil {
			return err
		}
		return nil
	})
}

// DeleteJavTags removes multiple user-created JAV tags and detaches them.
func (store *Store) DeleteJavTags(ctx context.Context, ids []int64) error {
	cleanIDs := uniqueInt64s(ids)
	if len(cleanIDs) == 0 {
		return nil
	}

	var count int64
	if err := store.conn.WithContext(ctx).
		Table("jav_tag jt").
		Where("jt.id IN ?", cleanIDs).
		Where("COALESCE(jt.is_user, 0) = ?", true).
		Count(&count).Error; err != nil {
		return fmt.Errorf("find jav tags: %w", err)
	}
	if count != int64(len(cleanIDs)) {
		return errors.New("tag is not user-defined")
	}

	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("jav_tag_id IN ? AND provider = ?", cleanIDs, int(metadata.ProviderUser)).Delete(&models.JavTagMap{}).Error; err != nil {
			return fmt.Errorf("delete jav tag relations: %w", err)
		}
		for _, id := range cleanIDs {
			if err := deleteJavTagIfUnusedTx(tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// AddJavTagToJavs associates a user-created tag with JAV entries.
func (store *Store) AddJavTagToJavs(ctx context.Context, tagID int64, javIDs []int64) error {
	if tagID == 0 || len(javIDs) == 0 {
		return nil
	}
	cleanIDs := uniqueInt64s(javIDs)
	if len(cleanIDs) == 0 {
		return nil
	}

	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tag models.JavTag
		if err := tx.First(&tag, tagID).Error; err != nil {
			return fmt.Errorf("find jav tag: %w", err)
		}
		if !tag.IsUser {
			return errors.New("tag is not user-defined")
		}

		now := time.Now()
		rows := make([]models.JavTagMap, 0, len(cleanIDs))
		for _, javID := range cleanIDs {
			rows = append(rows, models.JavTagMap{JavID: javID, JavTagID: tagID, Provider: int(metadata.ProviderUser), CreatedAt: now})
		}
		if len(rows) == 0 {
			return nil
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
			return fmt.Errorf("insert jav tag map: %w", err)
		}
		return nil
	})
}

// RemoveJavTagFromJavs detaches a user-created tag from JAV entries.
func (store *Store) RemoveJavTagFromJavs(ctx context.Context, tagID int64, javIDs []int64) error {
	if tagID == 0 || len(javIDs) == 0 {
		return nil
	}
	cleanIDs := uniqueInt64s(javIDs)
	if len(cleanIDs) == 0 {
		return nil
	}

	var tag models.JavTag
	if err := store.conn.WithContext(ctx).First(&tag, tagID).Error; err != nil {
		return fmt.Errorf("find jav tag: %w", err)
	}
	if !tag.IsUser {
		return errors.New("tag is not user-defined")
	}

	if err := store.conn.WithContext(ctx).
		Where("jav_id IN ? AND jav_tag_id = ? AND provider = ?", cleanIDs, tagID, int(metadata.ProviderUser)).
		Delete(&models.JavTagMap{}).Error; err != nil {
		return fmt.Errorf("delete jav tag map: %w", err)
	}
	return nil
}

// ReplaceJavUserTags replaces user-defined tags for the given JAV entries.
func (store *Store) ReplaceJavUserTags(ctx context.Context, javIDs, tagIDs []int64) error {
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return replaceJavUserTagsTx(tx, javIDs, tagIDs)
	})
}

func replaceJavUserTagsTx(tx *gorm.DB, javIDs, tagIDs []int64) error {
	cleanJavIDs := uniqueInt64s(javIDs)
	if len(cleanJavIDs) == 0 {
		return nil
	}
	cleanTagIDs := uniqueInt64s(tagIDs)

	if len(cleanTagIDs) > 0 {
		var count int64
		if err := tx.
			Model(&models.JavTag{}).
			Where("id IN ?", cleanTagIDs).
			Where("is_user = ?", true).
			Count(&count).Error; err != nil {
			return fmt.Errorf("find jav tags: %w", err)
		}
		if count != int64(len(cleanTagIDs)) {
			return errors.New("invalid tag_id")
		}
	}

	if err := tx.
		Where("jav_id IN ? AND provider = ?", cleanJavIDs, int(metadata.ProviderUser)).
		Delete(&models.JavTagMap{}).Error; err != nil {
		return fmt.Errorf("delete jav tag map: %w", err)
	}
	if len(cleanTagIDs) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]models.JavTagMap, 0, len(cleanJavIDs)*len(cleanTagIDs))
	for _, javID := range cleanJavIDs {
		for _, tagID := range cleanTagIDs {
			rows = append(rows, models.JavTagMap{JavID: javID, JavTagID: tagID, Provider: int(metadata.ProviderUser), CreatedAt: now})
		}
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return fmt.Errorf("insert jav tag map: %w", err)
	}
	return nil
}

// JavMatchesFilter checks one edited record against the list's visibility and filters.
func (store *Store) JavMatchesFilter(ctx context.Context, id int64, idolIDs, tagIDs []int64, search, prefix string, filters JavSearchFilters) (bool, error) {
	query := store.buildJavFilter(ctx, uniqueInt64s(idolIDs), uniqueInt64s(tagIDs), strings.TrimSpace(search), normalizeJavCodePrefix(prefix), nil, filters)
	var ids []int64
	if err := query.Where("jav.id = ?", id).Pluck("jav.id", &ids).Error; err != nil {
		return false, fmt.Errorf("check jav filter: %w", err)
	}
	return len(ids) > 0, nil
}

func (store *Store) buildJavFilter(ctx context.Context, idolIDs []int64, tagIDs []int64, search, prefix string, directoryIDs []int64, filters JavSearchFilters) *gorm.DB {
	q := store.conn.WithContext(ctx).Model(&models.Jav{})
	visibleTagProviders := visibleJavTagProviders()
	// Only include JAV entries that have at least one active file location.
	validLocation := store.conn.WithContext(ctx).
		Table("video_location vl").
		Select("1").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("vl.jav_id = jav.id").
		Where(activeDirectoryWhereSQL("d"))
	validLocation = applyDirectoryFilter(validLocation, "vl", directoryIDs)
	q = q.Where("EXISTS (?)", validLocation)
	if search != "" {
		like := fmt.Sprintf("%%%s%%", search)
		q = q.Where("code LIKE ? OR title LIKE ? OR zh_title LIKE ?", like, like, like)
	}
	if filters.StudioID == 0 {
		q = q.Where("studio_id IS NULL")
	} else if filters.StudioID > 0 {
		q = q.Where("studio_id = ?", filters.StudioID)
	}
	if prefix != "" {
		q = q.Where(javCodePrefixSQL("code")+" = ?", prefix)
	}
	if filters.NoSeries {
		q = q.Where("jav.no_series = ?", true)
	} else if filters.SeriesID == UnknownSeriesID {
		q = q.Where("jav.series_id IS NULL AND jav.no_series = ?", false)
	} else if filters.SeriesID > 0 {
		q = q.Where("series_id = ?", filters.SeriesID)
	}
	if filters.FavoriteGroupID > 0 {
		q = q.Joins("JOIN jav_favorite_map jfm_filter ON jfm_filter.entity_id = jav.id AND jfm_filter.entity_type = ? AND jfm_filter.jav_favorite_group_id = ?", JavFavoriteEntityJav, filters.FavoriteGroupID)
	}
	if filters.FavoriteRatingMin != nil {
		q = q.Where("jav.favorite_rating >= ?", *filters.FavoriteRatingMin)
	}
	if filters.FavoriteRatingMax != nil {
		q = q.Where("jav.favorite_rating <= ?", *filters.FavoriteRatingMax)
	}
	switch filters.MovieType {
	case "censored":
		q = q.Where("jav.is_uncensored = ?", false)
	case "uncensored":
		q = q.Where("jav.is_uncensored = ?", true)
	case "unknown":
		q = q.Where("jav.is_uncensored IS NULL")
	}
	actorCounts := filters.ActorCounts
	if len(actorCounts) == 0 && filters.SoloOnly {
		actorCounts = []int64{1}
	}
	if len(actorCounts) > 0 {
		soloJavs := store.conn.WithContext(ctx).
			Table("jav_idol_map jim_solo_count").
			Select("jim_solo_count.jav_id").
			Group("jim_solo_count.jav_id").
			Having("COUNT(DISTINCT jim_solo_count.jav_idol_id) IN ?", actorCounts)
		includeNone := false
		for _, count := range actorCounts {
			if count == 0 {
				includeNone = true
				break
			}
		}
		if includeNone {
			q = q.Where("(jav.id IN (?) OR NOT EXISTS (SELECT 1 FROM jav_idol_map jim_none WHERE jim_none.jav_id = jav.id))", soloJavs)
		} else {
			q = q.Where("jav.id IN (?)", soloJavs)
		}
	}
	if len(tagIDs) > 0 {
		q = q.
			Joins("JOIN jav_tag_map jtm ON jtm.jav_id = jav.id").
			Where("jtm.provider IN ?", visibleTagProviders).
			Where("jtm.jav_tag_id IN ?", tagIDs).
			Group("jav.id").
			Having("COUNT(DISTINCT jtm.jav_tag_id) = ?", len(tagIDs))
	}
	if len(idolIDs) > 0 {
		q = q.
			Joins("JOIN jav_idol_map jim ON jim.jav_id = jav.id").
			Where("jim.jav_idol_id IN ?", idolIDs).
			Group("jav.id").
			Having("COUNT(DISTINCT jim.jav_idol_id) = ?", len(idolIDs))
	}
	return q
}

// ListJavFilterOptions returns faceted filter candidates for the current JAV
// result set. All counts use the same AND semantics as SearchJav.
func (store *Store) ListJavFilterOptions(ctx context.Context, idolIDs []int64, tagIDs []int64, search, prefix string, directoryIDs []int64, filters JavSearchFilters, optionSearches JavFilterOptionSearches, limit int) (JavFilterOptions, error) {
	if limit <= 0 {
		limit = 120
	}
	if limit > 500 {
		limit = 500
	}
	idolIDs = uniqueInt64s(idolIDs)
	tagIDs = uniqueInt64s(tagIDs)
	search = strings.TrimSpace(search)
	prefix = normalizeJavCodePrefix(prefix)
	matched := func() *gorm.DB {
		return store.buildJavFilter(ctx, idolIDs, tagIDs, search, prefix, directoryIDs, filters).
			Select("jav.id")
	}

	result := JavFilterOptions{
		Prefixes: []JavPrefixSummary{},
		Idols:    []JavIdolSummary{},
		Tags:     []JavTagCount{},
		Studios:  []JavStudioSummary{},
		Series:   []JavSeriesSummary{},
	}
	var counts struct{ Total, NoSeriesCount, UnknownSeriesCount int64 }
	if err := store.conn.WithContext(ctx).
		Table("(?) matched", matched().Select("jav.id, jav.series_id, jav.no_series")).
		Select(`COUNT(*) AS total,
            COUNT(CASE WHEN matched.no_series THEN 1 END) AS no_series_count,
            COUNT(CASE WHEN matched.series_id IS NULL AND NOT matched.no_series THEN 1 END) AS unknown_series_count`).
		Scan(&counts).Error; err != nil {
		return result, fmt.Errorf("count JAV filter matches: %w", err)
	}
	result.Total, result.NoSeriesCount = counts.Total, counts.NoSeriesCount
	result.UnknownSeriesCount = counts.UnknownSeriesCount

	soloJavs := store.conn.WithContext(ctx).
		Table("jav_idol_map jim_solo_option").
		Select("jim_solo_option.jav_id").
		Group("jim_solo_option.jav_id").
		Having("COUNT(DISTINCT jim_solo_option.jav_idol_id) = 1")
	if !filters.SoloOnly {
		if err := store.conn.WithContext(ctx).
			Table("(?) matched", matched()).
			Joins("JOIN (?) solo_jav ON solo_jav.jav_id = matched.id", soloJavs).
			Count(&result.SoloCount).Error; err != nil {
			return result, fmt.Errorf("count solo JAV filter option: %w", err)
		}
	}

	idolQuery := store.conn.WithContext(ctx).
		Table("(?) matched", matched()).
		Joins("JOIN jav_idol_map jim_option ON jim_option.jav_id = matched.id").
		Joins("JOIN jav_idol ji ON ji.id = jim_option.jav_idol_id")
	idolQuery = applyJavIdolSearch(idolQuery, optionSearches.Idol)
	if err := idolQuery.
		Select("ji.id, ji.name, ji.roman_name, ji.chinese_name, COUNT(DISTINCT matched.id) AS work_count").
		Group("ji.id, ji.name, ji.roman_name, ji.chinese_name").
		Order("work_count DESC, ji.name ASC, ji.id ASC").
		Limit(limit).
		Scan(&result.Idols).Error; err != nil {
		return result, fmt.Errorf("list JAV idol filter options: %w", err)
	}
	if err := store.attachJavIdolAliases(ctx, result.Idols); err != nil {
		return result, err
	}

	visibleProviders := visibleJavTagProviders()
	tagQuery := store.conn.WithContext(ctx).
		Table("(?) matched", matched()).
		Joins("JOIN jav_tag_map jtm_option ON jtm_option.jav_id = matched.id AND jtm_option.provider IN ?", visibleProviders).
		Joins("JOIN jav_tag jt ON jt.id = jtm_option.jav_tag_id")
	if tagSearch := strings.TrimSpace(optionSearches.Tag); tagSearch != "" {
		tagQuery = tagQuery.Where("jt.name LIKE ?", fmt.Sprintf("%%%s%%", tagSearch))
	}
	if err := tagQuery.
		Select("jt.id, jt.name, CASE WHEN COALESCE(jt.is_user, 0) = 1 THEN ? ELSE ? END AS provider, COUNT(DISTINCT matched.id) AS count", int(metadata.ProviderUser), int(metadata.ProviderJavBus)).
		Group("jt.id, jt.name, jt.is_user").
		Order("count DESC, jt.name ASC, jt.id ASC").
		Limit(limit).
		Scan(&result.Tags).Error; err != nil {
		return result, fmt.Errorf("list JAV tag filter options: %w", err)
	}
	for i := range result.Tags {
		result.Tags[i].SimplifiedName = util.SimplifyChineseName(result.Tags[i].Name)
	}

	studioQuery := store.conn.WithContext(ctx).
		Table("(?) matched", matched()).
		Joins("JOIN jav j_option_studio ON j_option_studio.id = matched.id").
		Joins("LEFT JOIN jav_studio js ON js.id = j_option_studio.studio_id")
	if studioSearch := strings.TrimSpace(optionSearches.Studio); studioSearch != "" {
		studioQuery = applyJavStudioSearch(studioQuery, studioSearch)
	}
	if err := studioQuery.
		Select("COALESCE(js.id, 0) AS id, COALESCE(js.name, '') AS name, COUNT(DISTINCT matched.id) AS work_count").
		Group("js.id, js.name").
		Order("work_count DESC, name ASC, id ASC").
		Limit(limit).
		Scan(&result.Studios).Error; err != nil {
		return result, fmt.Errorf("list JAV studio filter options: %w", err)
	}
	if err := store.attachJavStudioAliases(ctx, result.Studios); err != nil {
		return result, err
	}

	seriesQuery := store.conn.WithContext(ctx).
		Table("(?) matched", matched()).
		Joins("JOIN jav j_option_series ON j_option_series.id = matched.id").
		Joins("JOIN jav_series js ON js.id = j_option_series.series_id")
	seriesQuery = applyJavSeriesSearch(seriesQuery, optionSearches.Series)
	if err := seriesQuery.
		Select("js.id, js.name, js.zh_name, js.studio_id, COUNT(DISTINCT matched.id) AS work_count").
		Group("js.id, js.name, js.zh_name, js.studio_id").
		Order("work_count DESC, js.name ASC, js.id ASC").
		Limit(limit).
		Scan(&result.Series).Error; err != nil {
		return result, fmt.Errorf("list JAV series filter options: %w", err)
	}

	prefixExpr := javCodePrefixSQL("j_option_prefix.code")
	prefixQuery := store.conn.WithContext(ctx).
		Table("(?) matched", matched()).
		Joins("JOIN jav j_option_prefix ON j_option_prefix.id = matched.id").
		Joins("LEFT JOIN jav_studio js ON js.id = j_option_prefix.studio_id").
		Where(prefixExpr + " <> ''")
	if prefixSearch := strings.TrimSpace(optionSearches.Prefix); prefixSearch != "" {
		like := fmt.Sprintf("%%%s%%", strings.ToUpper(prefixSearch))
		prefixQuery = prefixQuery.Where(prefixExpr+" LIKE ? OR js.name LIKE ?", like, fmt.Sprintf("%%%s%%", prefixSearch))
	}
	if err := prefixQuery.
		Select(prefixExpr + " AS prefix, GROUP_CONCAT(DISTINCT js.name) AS studio_name, COUNT(DISTINCT matched.id) AS work_count, MIN(j_option_prefix.code) AS sample_code").
		Group(prefixExpr).
		Order("work_count DESC, prefix ASC").
		Limit(limit).
		Scan(&result.Prefixes).Error; err != nil {
		return result, fmt.Errorf("list JAV prefix filter options: %w", err)
	}

	return result, nil
}

func normalizeJavCodePrefix(prefix string) string {
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if prefix == "" {
		return ""
	}
	for _, r := range prefix {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		return ""
	}
	return prefix
}

func javFilterOptions(values []int64) (int64, int64, bool, int64) {
	studioID := int64(-1)
	seriesID := int64(0)
	soloOnly := false
	favoriteGroupID := int64(0)
	if len(values) > 0 && values[0] >= 0 {
		studioID = values[0]
	}
	if len(values) > 1 && values[1] > 0 {
		seriesID = values[1]
	}
	if len(values) > 2 && values[2] > 0 {
		soloOnly = true
	}
	if len(values) > 3 && values[3] > 0 {
		favoriteGroupID = values[3]
	}
	return studioID, seriesID, soloOnly, favoriteGroupID
}

// JavStudioSummary represents studio info with aggregated work count and a sample code for cover lookup.
type JavStudioSummary struct {
	ID              int64                        `json:"id"`
	Name            string                       `json:"name"`
	Aliases         []string                     `json:"aliases,omitempty" gorm:"-"`
	WorkCount       int64                        `json:"work_count"`
	CensoredCount   int64                        `json:"censored_count"`
	UncensoredCount int64                        `json:"uncensored_count"`
	SampleCode      string                       `json:"sample_code"`
	FavoriteCount   int64                        `json:"favorite_count"`
	CodePrefixes    []JavStudioCodePrefixSummary `json:"code_prefixes" gorm:"-"`
	Series          []JavSeriesSummary           `json:"series" gorm:"-"`
}

// JavSeriesSummary represents series info with aggregated work count and a sample code for cover lookup.
type JavSeriesSummary struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	ZhName        string `json:"zh_name"`
	StudioID      *int64 `json:"studio_id"`
	StudioName    string `json:"studio_name"`
	WorkCount     int64  `json:"work_count"`
	SampleCode    string `json:"sample_code"`
	FavoriteCount int64  `json:"favorite_count"`
}

func applyJavStudioSearch(q *gorm.DB, search string) *gorm.DB {
	search = strings.TrimSpace(search)
	if search == "" {
		return q
	}
	like := fmt.Sprintf("%%%s%%", search)
	return q.Where(
		"js.name LIKE ? OR EXISTS (SELECT 1 FROM jav_studio_alias jsa WHERE jsa.jav_studio_id = js.id AND jsa.alias LIKE ?)",
		like,
		like,
	)
}

func applyJavSeriesSearch(q *gorm.DB, search string) *gorm.DB {
	search = strings.TrimSpace(search)
	if search == "" {
		return q
	}
	like := fmt.Sprintf("%%%s%%", search)
	return q.Where("js.name LIKE ? OR js.zh_name LIKE ?", like, like)
}

const studioSummaryColumns = `js.id, js.name, COUNT(DISTINCT j.id) AS work_count,
 COUNT(DISTINCT CASE WHEN j.is_uncensored = 0 THEN j.id END) AS censored_count,
 COUNT(DISTINCT CASE WHEN j.is_uncensored = 1 THEN j.id END) AS uncensored_count,
 MIN(j.code) AS sample_code, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count`

// ListJavStudios returns studios ordered by visible work count descending.
func (store *Store) ListJavStudios(ctx context.Context, search, movieType string, limit, offset int, directoryIDs []int64, favoriteGroupIDs ...int64) ([]JavStudioSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	favoriteGroupID := int64(0)
	if len(favoriteGroupIDs) > 0 && favoriteGroupIDs[0] > 0 {
		favoriteGroupID = favoriteGroupIDs[0]
	}

	var items []JavStudioSummary
	base := store.conn.WithContext(ctx).
		Table("jav_studio js").
		Joins("JOIN jav j ON j.studio_id = js.id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where(activeDirectoryWhereSQL("d"))
	base = applyDirectoryFilter(base, "vl", directoryIDs)
	base = applyJavStudioSearch(base, search)
	if favoriteGroupID > 0 {
		base = base.Joins("JOIN jav_favorite_map jfm_filter ON jfm_filter.entity_id = js.id AND jfm_filter.entity_type = ? AND jfm_filter.jav_favorite_group_id = ?", JavFavoriteEntityStudio, favoriteGroupID)
	}
	// Filter studios by membership while keeping the full visible work counts.
	base = base.Group("js.id")
	if movieType != "" {
		base = base.Having("MAX(CASE WHEN j.is_uncensored = ? THEN 1 ELSE 0 END) = 1", movieType == "uncensored")
	}
	var total int64
	ids := base.Session(&gorm.Session{}).Select("js.id")
	if err := store.conn.WithContext(ctx).Table("(?) AS matching_studios", ids).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav studios: %w", err)
	}
	order := "work_count DESC, js.name ASC"
	if favoriteGroupID > 0 {
		order = "jfm_filter.sort_order ASC, js.name ASC, js.id ASC"
	}
	if err := base.
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.entity_id = js.id", store.buildFavoriteCountQuery(ctx, JavFavoriteEntityStudio)).
		Select(studioSummaryColumns).
		Order(order).
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav studios: %w", err)
	}
	if err := store.attachJavStudioCodePrefixes(ctx, items, directoryIDs); err != nil {
		return nil, 0, err
	}
	if err := store.attachJavStudioSeries(ctx, items, directoryIDs); err != nil {
		return nil, 0, err
	}
	if err := store.attachJavStudioAliases(ctx, items); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// GetJavStudioSummary returns one studio summary for hover preview usage.
func (store *Store) GetJavStudioSummary(ctx context.Context, studioID int64, directoryIDs []int64) (*JavStudioSummary, error) {
	if studioID <= 0 {
		return nil, errors.New("studio id must be positive")
	}

	var item JavStudioSummary
	query := store.conn.WithContext(ctx).
		Table("jav_studio js").
		Joins("JOIN jav j ON j.studio_id = js.id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("js.id = ?", studioID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	tx := query.
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.entity_id = js.id", store.buildFavoriteCountQuery(ctx, JavFavoriteEntityStudio)).
		Select(studioSummaryColumns).
		Group("js.id, js.name, favorite_counts.favorite_count").
		Limit(1).
		Scan(&item)
	if tx.Error != nil {
		return nil, fmt.Errorf("get jav studio summary: %w", tx.Error)
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	items := []JavStudioSummary{item}
	if err := store.attachJavStudioCodePrefixes(ctx, items, directoryIDs); err != nil {
		return nil, err
	}
	if err := store.attachJavStudioSeries(ctx, items, directoryIDs); err != nil {
		return nil, err
	}
	if err := store.attachJavStudioAliases(ctx, items); err != nil {
		return nil, err
	}
	item = items[0]
	return &item, nil
}

// ListJavStudioOptions returns all studios for edit and merge selectors.
func (store *Store) ListJavStudioOptions(ctx context.Context, search string, limit, offset int) ([]JavStudioSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	base := store.conn.WithContext(ctx).Table("jav_studio js")
	base = applyJavStudioSearch(base, search)

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav studio options: %w", err)
	}

	var items []JavStudioSummary
	if err := base.
		Select("js.id, js.name").
		Order("js.name ASC, js.id ASC").
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav studio options: %w", err)
	}
	if err := store.attachJavStudioAliases(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (store *Store) attachJavStudioAliases(ctx context.Context, items []JavStudioSummary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	indexByID := make(map[int64]int, len(items))
	for i, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
			indexByID[item.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		JavStudioID int64  `gorm:"column:jav_studio_id"`
		Alias       string `gorm:"column:alias"`
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.JavStudioAlias{}).
		Select("jav_studio_id, alias").
		Where("jav_studio_id IN ?", ids).
		Order("alias ASC").
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("load jav studio aliases: %w", err)
	}
	for _, row := range rows {
		index, ok := indexByID[row.JavStudioID]
		if !ok {
			continue
		}
		alias := strings.TrimSpace(row.Alias)
		if alias != "" {
			items[index].Aliases = append(items[index].Aliases, alias)
		}
	}
	return nil
}

// UpdateJavStudioProfile updates a studio name and replaces its aliases.
func (store *Store) UpdateJavStudioProfile(ctx context.Context, studioID int64, input JavStudioUpdateInput, directoryIDs []int64) (*JavStudioSummary, error) {
	if studioID <= 0 {
		return nil, errors.New("studio id must be positive")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return nil, errors.New("studio name cannot be empty")
	}

	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.JavStudio
		if err := tx.Where("id = ?", studioID).First(&existing).Error; err != nil {
			return fmt.Errorf("find jav studio: %w", err)
		}

		var duplicateNameCount int64
		if err := tx.Model(&models.JavStudio{}).
			Where("id <> ? AND name = ?", studioID, input.Name).
			Count(&duplicateNameCount).Error; err != nil {
			return fmt.Errorf("check jav studio name: %w", err)
		}
		if duplicateNameCount > 0 {
			return errors.New("studio name already exists")
		}
		var nameAliasConflict int64
		if err := tx.Model(&models.JavStudioAlias{}).
			Where("jav_studio_id <> ? AND alias = ?", studioID, input.Name).
			Count(&nameAliasConflict).Error; err != nil {
			return fmt.Errorf("check jav studio name aliases: %w", err)
		}
		if nameAliasConflict > 0 {
			return errors.New("studio name conflicts with another studio alias")
		}

		aliases := normalizeJavStudioAliases(input.Aliases, input.Name)
		if err := validateJavStudioAliasesTx(tx, studioID, aliases); err != nil {
			return err
		}
		if err := tx.Model(&models.JavStudio{}).
			Where("id = ?", studioID).
			Update("name", input.Name).Error; err != nil {
			return fmt.Errorf("update jav studio: %w", err)
		}
		return replaceJavStudioAliasesTx(tx, studioID, aliases)
	}); err != nil {
		return nil, err
	}

	return store.GetJavStudioSummary(ctx, studioID, directoryIDs)
}

func normalizeJavStudioAliases(values []string, ownName string) []string {
	ownName = strings.TrimSpace(ownName)
	seen := map[string]bool{}
	aliases := make([]string, 0, len(values))
	for _, value := range values {
		alias := strings.TrimSpace(value)
		if alias == "" || alias == ownName || seen[alias] {
			continue
		}
		seen[alias] = true
		aliases = append(aliases, alias)
	}
	return aliases
}

func validateJavStudioAliasesTx(tx *gorm.DB, studioID int64, aliases []string) error {
	if len(aliases) == 0 {
		return nil
	}
	var nameConflict int64
	if err := tx.Model(&models.JavStudio{}).
		Where("id <> ? AND name IN ?", studioID, aliases).
		Count(&nameConflict).Error; err != nil {
		return fmt.Errorf("check jav studio alias names: %w", err)
	}
	if nameConflict > 0 {
		return errors.New("studio alias conflicts with another studio name")
	}
	var aliasConflict int64
	if err := tx.Model(&models.JavStudioAlias{}).
		Where("jav_studio_id <> ? AND alias IN ?", studioID, aliases).
		Count(&aliasConflict).Error; err != nil {
		return fmt.Errorf("check jav studio aliases: %w", err)
	}
	if aliasConflict > 0 {
		return errors.New("studio alias already exists")
	}
	return nil
}

func replaceJavStudioAliasesTx(tx *gorm.DB, studioID int64, aliases []string) error {
	if err := tx.Where("jav_studio_id = ?", studioID).Delete(&models.JavStudioAlias{}).Error; err != nil {
		return fmt.Errorf("delete jav studio aliases: %w", err)
	}
	if len(aliases) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]models.JavStudioAlias, 0, len(aliases))
	for _, alias := range aliases {
		rows = append(rows, models.JavStudioAlias{
			JavStudioID: studioID,
			Alias:       alias,
			CreatedAt:   now,
		})
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("create jav studio aliases: %w", err)
	}
	return nil
}

func (store *Store) attachJavStudioCodePrefixes(ctx context.Context, items []JavStudioSummary, directoryIDs []int64) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	indexByID := make(map[int64]int, len(items))
	for i, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
			indexByID[item.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}

	prefixExpr := javCodePrefixSQL("j.code")
	type row struct {
		StudioID  int64  `gorm:"column:studio_id"`
		Prefix    string `gorm:"column:prefix"`
		WorkCount int64  `gorm:"column:work_count"`
	}
	var rows []row
	query := store.conn.WithContext(ctx).
		Table("jav j").
		Select("j.studio_id, "+prefixExpr+" AS prefix, COUNT(DISTINCT j.id) AS work_count").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("j.studio_id IN ?", ids).
		Where(prefixExpr + " <> ''").
		Where(activeDirectoryWhereSQL("d")).
		Group("j.studio_id, " + prefixExpr).
		Order("j.studio_id, prefix")
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	if err := query.Scan(&rows).Error; err != nil {
		return fmt.Errorf("load jav studio code prefixes: %w", err)
	}
	for _, r := range rows {
		i, ok := indexByID[r.StudioID]
		if !ok {
			continue
		}
		prefix := strings.TrimSpace(r.Prefix)
		if prefix != "" {
			items[i].CodePrefixes = append(items[i].CodePrefixes, JavStudioCodePrefixSummary{
				Prefix:    prefix,
				WorkCount: r.WorkCount,
			})
		}
	}
	return nil
}

func (store *Store) attachJavStudioSeries(ctx context.Context, items []JavStudioSummary, directoryIDs []int64) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	indexByID := make(map[int64]int, len(items))
	for i, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
			indexByID[item.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}

	type row struct {
		ParentStudioID int64  `gorm:"column:parent_studio_id"`
		ZhName         string `gorm:"column:zh_name"`
		ID             int64  `gorm:"column:id"`
		Name           string `gorm:"column:name"`
		StudioID       *int64 `gorm:"column:studio_id"`
		StudioName     string `gorm:"column:studio_name"`
		WorkCount      int64  `gorm:"column:work_count"`
		SampleCode     string `gorm:"column:sample_code"`
		FavoriteCount  int64  `gorm:"column:favorite_count"`
	}
	var rows []row
	query := store.conn.WithContext(ctx).
		Table("jav j").
		Select("j.studio_id AS parent_studio_id, js.id, js.name, js.zh_name, js.studio_id, COALESCE(jst.name, '') AS studio_name, COUNT(DISTINCT j.id) AS work_count, MIN(j.code) AS sample_code, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count").
		Joins("JOIN jav_series js ON j.series_id = js.id").
		Joins("LEFT JOIN jav_studio jst ON jst.id = js.studio_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.entity_id = js.id", store.buildFavoriteCountQuery(ctx, JavFavoriteEntitySeries)).
		Where("j.studio_id IN ?", ids).
		Where(activeDirectoryWhereSQL("d")).
		Group("j.studio_id, js.id, js.name, js.zh_name, js.studio_id, jst.name, favorite_counts.favorite_count").
		Order("j.studio_id, work_count DESC, js.name ASC")
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	if err := query.Scan(&rows).Error; err != nil {
		return fmt.Errorf("load jav studio series: %w", err)
	}
	for _, r := range rows {
		i, ok := indexByID[r.ParentStudioID]
		if !ok {
			continue
		}
		items[i].Series = append(items[i].Series, JavSeriesSummary{
			ZhName:        r.ZhName,
			ID:            r.ID,
			Name:          strings.TrimSpace(r.Name),
			StudioID:      r.StudioID,
			StudioName:    strings.TrimSpace(r.StudioName),
			WorkCount:     r.WorkCount,
			SampleCode:    strings.TrimSpace(r.SampleCode),
			FavoriteCount: r.FavoriteCount,
		})
	}
	return nil
}

// ListStudioCoverCodes returns a prioritized list of codes for a studio.
func (store *Store) ListStudioCoverCodes(ctx context.Context, studioID int64, directoryIDs []int64) ([]string, error) {
	if studioID <= 0 {
		return nil, errors.New("studio id must be positive")
	}
	var codes []string
	query := store.conn.WithContext(ctx).
		Table("jav j").
		Select("j.code").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("j.studio_id = ?", studioID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	if err := query.
		Group("j.code").
		Order("j.code").
		Pluck("j.code", &codes).Error; err != nil {
		return nil, fmt.Errorf("list studio cover codes: %w", err)
	}
	return codes, nil
}

// ListJavSeries returns series ordered by visible work count descending.
func (store *Store) ListJavSeries(ctx context.Context, search string, limit, offset int, directoryIDs []int64, favoriteGroupIDs ...int64) ([]JavSeriesSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	favoriteGroupID := int64(0)
	if len(favoriteGroupIDs) > 0 && favoriteGroupIDs[0] > 0 {
		favoriteGroupID = favoriteGroupIDs[0]
	}
	countBase := store.conn.WithContext(ctx).
		Table("jav_series js").
		Joins("JOIN jav j ON j.series_id = js.id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where(activeDirectoryWhereSQL("d"))
	countBase = applyDirectoryFilter(countBase, "vl", directoryIDs)
	countBase = applyJavSeriesSearch(countBase, search)
	if favoriteGroupID > 0 {
		countBase = countBase.Joins("JOIN jav_favorite_map jfm_filter ON jfm_filter.entity_id = js.id AND jfm_filter.entity_type = ? AND jfm_filter.jav_favorite_group_id = ?", JavFavoriteEntitySeries, favoriteGroupID)
	}

	var total int64
	if err := countBase.Distinct("js.id").Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav series: %w", err)
	}

	var items []JavSeriesSummary
	base := store.conn.WithContext(ctx).
		Table("jav_series js").
		Joins("JOIN jav j ON j.series_id = js.id").
		Joins("LEFT JOIN jav_studio jst ON jst.id = js.studio_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where(activeDirectoryWhereSQL("d"))
	base = applyDirectoryFilter(base, "vl", directoryIDs)
	base = applyJavSeriesSearch(base, search)
	if favoriteGroupID > 0 {
		base = base.Joins("JOIN jav_favorite_map jfm_filter ON jfm_filter.entity_id = js.id AND jfm_filter.entity_type = ? AND jfm_filter.jav_favorite_group_id = ?", JavFavoriteEntitySeries, favoriteGroupID)
	}
	order := "work_count DESC, js.name ASC"
	if favoriteGroupID > 0 {
		order = "jfm_filter.sort_order ASC, js.name ASC, js.id ASC"
	}
	if err := base.
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.entity_id = js.id", store.buildFavoriteCountQuery(ctx, JavFavoriteEntitySeries)).
		Select("js.id, js.name, js.zh_name, js.studio_id, jst.name AS studio_name, COUNT(DISTINCT j.id) AS work_count, MIN(j.code) AS sample_code, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count").
		Group("js.id, js.name, js.zh_name, js.studio_id, jst.name, favorite_counts.favorite_count").
		Order(order).
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav series: %w", err)
	}

	return items, total, nil
}

// ListJavSeriesOptions includes editable series even when they have no visible works.
func (store *Store) ListJavSeriesOptions(ctx context.Context, search string, limit, offset int) ([]JavSeriesSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	base := store.conn.WithContext(ctx).Table("jav_series js")
	base = applyJavSeriesSearch(base, search)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav series options: %w", err)
	}
	var items []JavSeriesSummary
	if err := base.Select("js.id, js.name, js.zh_name").
		Order("js.name ASC, js.id ASC").Limit(limit).Offset(max(0, offset)).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav series options: %w", err)
	}
	return items, total, nil
}

// GetJavSeriesSummary returns one series summary for hover preview usage.
func (store *Store) GetJavSeriesSummary(ctx context.Context, seriesID int64, directoryIDs []int64) (*JavSeriesSummary, error) {
	if seriesID <= 0 {
		return nil, errors.New("series id must be positive")
	}

	var item JavSeriesSummary
	query := store.conn.WithContext(ctx).
		Table("jav_series js").
		Joins("JOIN jav j ON j.series_id = js.id").
		Joins("LEFT JOIN jav_studio jst ON jst.id = js.studio_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("js.id = ?", seriesID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	tx := query.
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.entity_id = js.id", store.buildFavoriteCountQuery(ctx, JavFavoriteEntitySeries)).
		Select("js.id, js.name, js.zh_name, js.studio_id, jst.name AS studio_name, COUNT(DISTINCT j.id) AS work_count, MIN(j.code) AS sample_code, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count").
		Group("js.id, js.name, js.zh_name, js.studio_id, jst.name, favorite_counts.favorite_count").
		Limit(1).
		Scan(&item)
	if tx.Error != nil {
		return nil, fmt.Errorf("get jav series summary: %w", tx.Error)
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &item, nil
}

// ListSeriesCoverCodes returns a prioritized list of codes for a series.
func (store *Store) ListSeriesCoverCodes(ctx context.Context, seriesID int64, directoryIDs []int64) ([]string, error) {
	if seriesID <= 0 {
		return nil, errors.New("series id must be positive")
	}
	var codes []string
	query := store.conn.WithContext(ctx).
		Table("jav j").
		Select("j.code").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("j.series_id = ?", seriesID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	if err := query.
		Group("j.code").
		Order("j.code").
		Pluck("j.code", &codes).Error; err != nil {
		return nil, fmt.Errorf("list series cover codes: %w", err)
	}
	return codes, nil
}

// JavIdolSummary represents idol info with aggregated work count and cover selection.
type JavIdolSummary struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Aliases       []string   `json:"aliases,omitempty" gorm:"-"`
	RomanName     string     `json:"roman_name"`
	ChineseName   string     `json:"chinese_name"`
	HeightCM      *int       `json:"height_cm"`
	BirthDate     *time.Time `json:"birth_date"`
	Bust          *int       `json:"bust"`
	Waist         *int       `json:"waist"`
	Hips          *int       `json:"hips"`
	Cup           *int       `json:"cup"`
	WorkCount     int64      `json:"work_count"`
	CoverJavID    *int64     `json:"cover_jav_id"`
	CoverCode     string     `json:"cover_code"`
	CoverCropLeft float64    `json:"cover_crop_left"`
	FavoriteCount int64      `json:"favorite_count"`
}

// JavIdolIntRange is an inclusive numeric range used by idol profile filters.
type JavIdolIntRange struct {
	Min *int
	Max *int
}

// JavIdolFilters contains optional profile ranges for the idol list.
type JavIdolFilters struct {
	Height JavIdolIntRange
	Age    JavIdolIntRange
	Cup    JavIdolIntRange
	Bust   JavIdolIntRange
	Waist  JavIdolIntRange
	Hips   JavIdolIntRange
}

// JavIdolCoverOption represents one visible JAV work that can be used as an idol card cover.
type JavIdolCoverOption struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Title   string `json:"title"`
	ZhTitle string `json:"zh_title"`
	Solo    bool   `json:"solo"`
}

func applyJavIdolFavoriteGroup(q *gorm.DB, favoriteGroupID int64) *gorm.DB {
	if favoriteGroupID <= 0 {
		return q
	}
	return q.Joins("JOIN jav_favorite_map jifm_filter ON jifm_filter.entity_id = ji.id AND jifm_filter.entity_type = ? AND jifm_filter.jav_favorite_group_id = ?", JavFavoriteEntityIdol, favoriteGroupID)
}

func applyJavIdolSearch(q *gorm.DB, search string) *gorm.DB {
	search = strings.TrimSpace(search)
	if search == "" {
		return q
	}
	like := fmt.Sprintf("%%%s%%", search)
	return q.Where(
		"ji.name LIKE ? OR ji.roman_name LIKE ? OR ji.chinese_name LIKE ? OR EXISTS (SELECT 1 FROM jav_idol_alias jia WHERE jia.jav_idol_id = ji.id AND jia.alias LIKE ?)",
		like,
		like,
		like,
		like,
	)
}

func (store *Store) buildVisibleSoloIdolCoverQuery(ctx context.Context, directoryIDs []int64) *gorm.DB {
	soloJavs := store.conn.WithContext(ctx).
		Table("jav_idol_map jim_count").
		Select("jim_count.jav_id").
		Group("jim_count.jav_id").
		Having("COUNT(*) = 1")

	query := store.conn.WithContext(ctx).
		Table("jav_idol_map jim_solo").
		Select("jim_solo.jav_idol_id, MIN(j_solo.code) AS cover_code").
		Joins("JOIN (?) solo_jav ON solo_jav.jav_id = jim_solo.jav_id", soloJavs).
		Joins("JOIN jav j_solo ON j_solo.id = jim_solo.jav_id").
		Joins("JOIN video_location vl_solo ON vl_solo.jav_id = jim_solo.jav_id").
		Joins("JOIN directory d_solo ON d_solo.id = vl_solo.directory_id").
		Where(activeDirectoryWhereSQL("d_solo"))
	query = applyDirectoryFilter(query, "vl_solo", directoryIDs)
	return query.
		Group("jim_solo.jav_idol_id")
}

func (store *Store) buildVisibleIdolWorkCountQuery(ctx context.Context, directoryIDs []int64) *gorm.DB {
	query := store.conn.WithContext(ctx).
		Table("jav_idol_map jim").
		Select("jim.jav_idol_id, COUNT(DISTINCT jim.jav_id) AS work_count").
		Joins("JOIN video_location vl ON vl.jav_id = jim.jav_id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	return query.
		Group("jim.jav_idol_id")
}

// GetJavIdolSummary returns an existing idol for previews and edit responses,
// regardless of whether the idol has visible solo works.
func (store *Store) GetJavIdolSummary(ctx context.Context, idolID int64, directoryIDs []int64) (*JavIdolSummary, error) {
	if idolID <= 0 {
		return nil, errors.New("idol id must be positive")
	}

	var item JavIdolSummary
	tx := store.conn.WithContext(ctx).
		Table("jav_idol ji").
		Select("ji.id, ji.name, ji.roman_name, ji.chinese_name, ji.height_cm, ji.birth_date, ji.bust, ji.waist, ji.hips, ji.cup, COALESCE(idol_work_counts.work_count, 0) AS work_count, ji.cover_jav_id, COALESCE(NULLIF(cover_jav.code, ''), solo_idols.cover_code) AS cover_code, COALESCE(ji.cover_crop_left, 0.53) AS cover_crop_left, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count").
		Joins("LEFT JOIN (?) idol_work_counts ON idol_work_counts.jav_idol_id = ji.id", store.buildVisibleIdolWorkCountQuery(ctx, directoryIDs)).
		Joins("LEFT JOIN (?) solo_idols ON solo_idols.jav_idol_id = ji.id", store.buildVisibleSoloIdolCoverQuery(ctx, directoryIDs)).
		Joins("LEFT JOIN jav cover_jav ON cover_jav.id = ji.cover_jav_id").
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.jav_idol_id = ji.id", store.buildIdolFavoriteCountQuery(ctx)).
		Where("ji.id = ?", idolID).
		Limit(1).
		Scan(&item)
	if tx.Error != nil {
		return nil, fmt.Errorf("get jav idol summary: %w", tx.Error)
	}
	if tx.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	items := []JavIdolSummary{item}
	if err := store.attachJavIdolAliases(ctx, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// ResolveJavIdols returns lightweight idol labels for URL/filter display.
func (store *Store) ResolveJavIdols(ctx context.Context, ids []int64) ([]JavIdolSummary, error) {
	cleanIDs := uniqueInt64s(ids)
	if len(cleanIDs) == 0 {
		return []JavIdolSummary{}, nil
	}

	var items []JavIdolSummary
	if err := store.conn.WithContext(ctx).
		Table("jav_idol ji").
		Select("ji.id, ji.name").
		Where("ji.id IN ?", cleanIDs).
		Order("ji.name").
		Scan(&items).Error; err != nil {
		return nil, fmt.Errorf("resolve jav idols: %w", err)
	}
	if err := store.attachJavIdolAliases(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListJavIdolOptions returns all idols for edit selectors.
func (store *Store) ListJavIdolOptions(ctx context.Context, search string, limit, offset int, directoryIDs []int64) ([]JavIdolSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	base := store.conn.WithContext(ctx).Table("jav_idol ji")
	base = applyJavIdolSearch(base, search)

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav idol options: %w", err)
	}

	var items []JavIdolSummary
	if err := base.
		Select("ji.id, ji.name, ji.roman_name, ji.chinese_name, ji.height_cm, ji.birth_date, ji.bust, ji.waist, ji.hips, ji.cup, COALESCE(idol_work_counts.work_count, 0) AS work_count, COALESCE(ji.cover_crop_left, 0.53) AS cover_crop_left").
		Joins("LEFT JOIN (?) idol_work_counts ON idol_work_counts.jav_idol_id = ji.id", store.buildVisibleIdolWorkCountQuery(ctx, directoryIDs)).
		Order("ji.name ASC, ji.id ASC").
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav idol options: %w", err)
	}
	if err := store.attachJavIdolAliases(ctx, items); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// ListJavIdols returns idols ordered by selected sort with pagination.
func (store *Store) ListJavIdols(ctx context.Context, search, sort string, limit, offset int, directoryIDs []int64, favoriteGroupID int64, filterOptions ...JavIdolFilters) ([]JavIdolSummary, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	sort = strings.ToLower(strings.TrimSpace(sort))
	filters := JavIdolFilters{}
	if len(filterOptions) > 0 {
		filters = filterOptions[0]
	}
	filterDate := time.Now().UTC()
	soloIdols := store.buildVisibleSoloIdolCoverQuery(ctx, directoryIDs)

	countBase := store.conn.WithContext(ctx).
		Table("jav_idol ji").
		Joins("JOIN (?) solo_idols ON solo_idols.jav_idol_id = ji.id", soloIdols)
	countBase = applyJavIdolFavoriteGroup(countBase, favoriteGroupID)
	countBase = applyJavIdolSearch(countBase, search)
	countBase = applyJavIdolFilters(countBase, filters, filterDate)

	var total int64
	if err := countBase.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count jav idols: %w", err)
	}

	var items []JavIdolSummary
	order := "work_count DESC, ji.name ASC"
	switch sort {
	case "recent", "recent_desc", "added", "created", "created_at":
		order = "ji.created_at DESC, ji.id DESC"
	case "recent_asc", "added_asc", "created_asc", "created_at_asc":
		order = "ji.created_at ASC, ji.id ASC"
	case "birth", "birth_date", "age", "birth_desc", "birth_date_desc", "age_asc":
		order = "ji.birth_date IS NULL, ji.birth_date DESC, ji.name ASC"
	case "birth_asc", "birth_date_asc", "age_desc":
		order = "ji.birth_date IS NULL, ji.birth_date ASC, ji.name ASC"
	case "height", "height_asc":
		order = "ji.height_cm IS NULL, ji.height_cm ASC, ji.name ASC"
	case "height_desc":
		order = "ji.height_cm IS NULL, ji.height_cm DESC, ji.name ASC"
	case "bust", "bust_desc":
		order = "ji.bust IS NULL, ji.bust DESC, ji.name ASC"
	case "bust_asc":
		order = "ji.bust IS NULL, ji.bust ASC, ji.name ASC"
	case "hips", "hip", "hips_desc", "hip_desc":
		order = "ji.hips IS NULL, ji.hips DESC, ji.name ASC"
	case "hips_asc", "hip_asc":
		order = "ji.hips IS NULL, ji.hips ASC, ji.name ASC"
	case "waist", "waist_asc":
		order = "ji.waist IS NULL, ji.waist ASC, ji.name ASC"
	case "waist_desc":
		order = "ji.waist IS NULL, ji.waist DESC, ji.name ASC"
	case "measurements", "measure", "bwh":
		order = "ji.bust IS NULL, ji.bust DESC, ji.hips IS NULL, ji.hips DESC, ji.waist IS NULL, ji.waist ASC, ji.name ASC"
	case "cup", "cup_desc":
		order = "ji.cup IS NULL, ji.cup DESC, ji.name ASC"
	case "cup_asc":
		order = "ji.cup IS NULL, ji.cup ASC, ji.name ASC"
	case "work_asc", "work_count_asc", "count_asc":
		order = "work_count ASC, ji.name ASC"
	case "work", "work_desc", "work_count", "work_count_desc", "count", "count_desc", "":
		// default order
	default:
		// ignore unknown values
	}
	useFavoriteOrder := favoriteGroupID > 0 && (sort == "" || sort == "favorite_order" || sort == "favorite" || sort == "manual_order")
	if useFavoriteOrder {
		order = "jifm_filter.sort_order ASC, ji.name ASC, ji.id ASC"
	}
	base := store.conn.WithContext(ctx).
		Table("jav_idol ji").
		Joins("JOIN (?) solo_idols ON solo_idols.jav_idol_id = ji.id", soloIdols).
		Joins("LEFT JOIN (?) favorite_counts ON favorite_counts.jav_idol_id = ji.id", store.buildIdolFavoriteCountQuery(ctx)).
		Joins("JOIN jav_idol_map jim ON jim.jav_idol_id = ji.id").
		Joins("JOIN jav j ON j.id = jim.jav_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where(activeDirectoryWhereSQL("d"))
	base = applyJavIdolFavoriteGroup(base, favoriteGroupID)
	base = applyDirectoryFilter(base, "vl", directoryIDs)
	base = applyJavIdolSearch(base, search)
	base = applyJavIdolFilters(base, filters, filterDate)
	if err := base.
		Joins("LEFT JOIN jav cover_jav ON cover_jav.id = ji.cover_jav_id").
		Select("ji.id, ji.name, ji.roman_name, ji.chinese_name, ji.height_cm, ji.birth_date, ji.bust, ji.waist, ji.hips, ji.cup, COUNT(DISTINCT j.id) AS work_count, ji.cover_jav_id, COALESCE(NULLIF(cover_jav.code, ''), solo_idols.cover_code) AS cover_code, COALESCE(ji.cover_crop_left, 0.53) AS cover_crop_left, COALESCE(favorite_counts.favorite_count, 0) AS favorite_count").
		Group("ji.id, ji.name, ji.roman_name, ji.chinese_name, ji.height_cm, ji.birth_date, ji.bust, ji.waist, ji.hips, ji.cup, ji.cover_jav_id, cover_jav.code, ji.cover_crop_left, solo_idols.cover_code, favorite_counts.favorite_count").
		Order(order).
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list jav idols: %w", err)
	}
	if err := store.attachJavIdolAliases(ctx, items); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func applyJavIdolFilters(q *gorm.DB, filters JavIdolFilters, now time.Time) *gorm.DB {
	q = applyJavIdolIntRange(q, "ji.height_cm", filters.Height)
	q = applyJavIdolIntRange(q, "ji.cup", filters.Cup)
	q = applyJavIdolIntRange(q, "ji.bust", filters.Bust)
	q = applyJavIdolIntRange(q, "ji.waist", filters.Waist)
	q = applyJavIdolIntRange(q, "ji.hips", filters.Hips)
	if filters.Age.Min != nil {
		latestBirthDate := now.AddDate(-*filters.Age.Min, 0, 0).Format("2006-01-02")
		q = q.Where("date(ji.birth_date) <= ?", latestBirthDate)
	}
	if filters.Age.Max != nil {
		earliestBirthDate := now.AddDate(-(*filters.Age.Max + 1), 0, 0).Format("2006-01-02")
		q = q.Where("date(ji.birth_date) > ?", earliestBirthDate)
	}
	return q
}

func applyJavIdolIntRange(q *gorm.DB, column string, value JavIdolIntRange) *gorm.DB {
	if value.Min != nil {
		q = q.Where(column+" >= ?", *value.Min)
	}
	if value.Max != nil {
		q = q.Where(column+" <= ?", *value.Max)
	}
	return q
}

func (store *Store) attachJavIdolAliases(ctx context.Context, items []JavIdolSummary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	indexByID := make(map[int64]int, len(items))
	for i, item := range items {
		if item.ID > 0 {
			ids = append(ids, item.ID)
			indexByID[item.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		JavIdolID int64  `gorm:"column:jav_idol_id"`
		Alias     string `gorm:"column:alias"`
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.JavIdolAlias{}).
		Select("jav_idol_id, alias").
		Where("jav_idol_id IN ?", ids).
		Order("alias ASC").
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("load jav idol aliases: %w", err)
	}
	for _, row := range rows {
		index, ok := indexByID[row.JavIdolID]
		if !ok {
			continue
		}
		alias := strings.TrimSpace(row.Alias)
		if alias != "" {
			items[index].Aliases = append(items[index].Aliases, alias)
		}
	}
	return nil
}

// UpdateJavIdol updates editable idol profile fields and replaces aliases.
func (store *Store) UpdateJavIdol(ctx context.Context, idolID int64, input JavIdolUpdateInput, directoryIDs []int64) (*JavIdolSummary, error) {
	if idolID <= 0 {
		return nil, errors.New("idol id must be positive")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return nil, errors.New("idol name cannot be empty")
	}

	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.JavIdol
		if err := tx.Where("id = ?", idolID).First(&existing).Error; err != nil {
			return fmt.Errorf("find jav idol: %w", err)
		}

		aliases := normalizeJavIdolAliases(input.Aliases, input.Name)
		if err := validateJavIdolAliasesTx(tx, idolID, append(aliases, input.Name)); err != nil {
			return err
		}

		updates := map[string]any{
			"name":         input.Name,
			"roman_name":   strings.TrimSpace(input.RomanName),
			"chinese_name": strings.TrimSpace(input.ChineseName),
			"height_cm":    input.HeightCM,
			"birth_date":   input.BirthDate,
			"bust":         input.Bust,
			"waist":        input.Waist,
			"hips":         input.Hips,
			"cup":          input.Cup,
		}
		if err := tx.Model(&models.JavIdol{}).Where("id = ?", idolID).Updates(updates).Error; err != nil {
			return fmt.Errorf("update jav idol: %w", err)
		}
		if err := replaceJavIdolAliasesTx(tx, idolID, aliases); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return store.GetJavIdolSummary(ctx, idolID, directoryIDs)
}

// Only the primary name and aliases participate in matching imported works.
func normalizeJavIdolAliases(values []string, name string) []string {
	seen := map[string]bool{name: true}
	aliases := make([]string, 0, len(values))
	for _, value := range values {
		alias := strings.TrimSpace(value)
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		aliases = append(aliases, alias)
	}
	return aliases
}

func validateJavIdolAliasesTx(tx *gorm.DB, idolID int64, aliases []string) error {
	if len(aliases) == 0 {
		return nil
	}
	var nameConflict int64
	if err := tx.Model(&models.JavIdol{}).
		Where("id <> ? AND name IN ?", idolID, aliases).
		Count(&nameConflict).Error; err != nil {
		return fmt.Errorf("check jav idol alias names: %w", err)
	}
	if nameConflict > 0 {
		return errors.New("idol alias conflicts with another idol name")
	}

	var aliasConflict int64
	if err := tx.Model(&models.JavIdolAlias{}).
		Where("jav_idol_id <> ? AND alias IN ?", idolID, aliases).
		Count(&aliasConflict).Error; err != nil {
		return fmt.Errorf("check jav idol aliases: %w", err)
	}
	if aliasConflict > 0 {
		return errors.New("idol alias already exists")
	}
	return nil
}

func replaceJavIdolAliasesTx(tx *gorm.DB, idolID int64, aliases []string) error {
	if err := tx.Where("jav_idol_id = ?", idolID).Delete(&models.JavIdolAlias{}).Error; err != nil {
		return fmt.Errorf("delete jav idol aliases: %w", err)
	}
	if len(aliases) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]models.JavIdolAlias, 0, len(aliases))
	for _, alias := range aliases {
		rows = append(rows, models.JavIdolAlias{
			JavIdolID: idolID,
			Alias:     alias,
			CreatedAt: now,
		})
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("create jav idol aliases: %w", err)
	}
	return nil
}

// ListIdolCoverCodes returns a prioritized list of codes for an idol, preferring solo works first.
func (store *Store) ListIdolCoverCodes(ctx context.Context, idolID int64, directoryIDs []int64) ([]string, error) {
	var codes []string
	sub := store.conn.WithContext(ctx).
		Table("jav_idol_map").
		Select("jav_id, COUNT(*) as c").
		Group("jav_id")

	query := store.conn.WithContext(ctx).
		Table("jav_idol_map jim").
		Select("j.code, CASE WHEN s.c = 1 THEN 1 ELSE 0 END as solo").
		Joins("JOIN jav j ON j.id = jim.jav_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("LEFT JOIN (?) s ON s.jav_id = jim.jav_id", sub).
		Where("jim.jav_idol_id = ?", idolID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	rows, err := query.
		Group("j.code, solo").
		Order("solo DESC, j.code").
		Rows()
	if err != nil {
		return nil, fmt.Errorf("list idol codes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var code string
		var solo int
		if err := rows.Scan(&code, &solo); err != nil {
			return nil, fmt.Errorf("scan idol codes: %w", err)
		}
		code = strings.TrimSpace(code)
		if code != "" {
			codes = append(codes, code)
		}
	}
	return codes, nil
}

// ListIdolCoverOptions returns visible works that can be selected as an idol cover.
func (store *Store) ListIdolCoverOptions(ctx context.Context, idolID int64, directoryIDs []int64) ([]JavIdolCoverOption, error) {
	if idolID <= 0 {
		return nil, errors.New("idol id must be positive")
	}

	sub := store.conn.WithContext(ctx).
		Table("jav_idol_map jim_count").
		Select("jim_count.jav_id, COUNT(*) as c").
		Group("jim_count.jav_id")

	var rows []struct {
		ID      int64
		Code    string
		Title   string
		ZhTitle string
		Solo    int
	}
	query := store.conn.WithContext(ctx).
		Table("jav_idol_map jim").
		Select("j.id, j.code, j.title, j.zh_title, CASE WHEN s.c = 1 THEN 1 ELSE 0 END AS solo").
		Joins("JOIN jav j ON j.id = jim.jav_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("LEFT JOIN (?) s ON s.jav_id = jim.jav_id", sub).
		Where("jim.jav_idol_id = ?", idolID).
		Where(activeDirectoryWhereSQL("d"))
	query = applyDirectoryFilter(query, "vl", directoryIDs)
	if err := query.
		Group("j.id, j.code, j.title, j.zh_title, solo").
		Order("solo DESC, j.code ASC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list idol cover options: %w", err)
	}

	options := make([]JavIdolCoverOption, 0, len(rows))
	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		if row.ID <= 0 || code == "" {
			continue
		}
		options = append(options, JavIdolCoverOption{
			ID:      row.ID,
			Code:    code,
			Title:   strings.TrimSpace(row.Title),
			ZhTitle: strings.TrimSpace(row.ZhTitle),
			Solo:    row.Solo == 1,
		})
	}
	return options, nil
}

// UpdateJavIdolCoverSelection persists a custom idol card cover. javID <= 0 resets to automatic selection.
func (store *Store) UpdateJavIdolCoverSelection(ctx context.Context, idolID, javID int64, cropLeft float64, directoryIDs []int64) (*JavIdolSummary, error) {
	if idolID <= 0 {
		return nil, errors.New("idol id must be positive")
	}
	cropLeft = normalizeCoverCropLeft(cropLeft)

	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.JavIdol{}).Where("id = ?", idolID).Count(&count).Error; err != nil {
			return fmt.Errorf("find jav idol: %w", err)
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}

		updates := map[string]any{
			"cover_crop_left": cropLeft,
		}
		if javID <= 0 {
			updates["cover_jav_id"] = nil
			updates["cover_crop_left"] = normalizeCoverCropLeft(0.53)
			if err := tx.Model(&models.JavIdol{}).Where("id = ?", idolID).Updates(updates).Error; err != nil {
				return fmt.Errorf("reset jav idol cover selection: %w", err)
			}
			return nil
		}

		visible := tx.Table("jav_idol_map jim").
			Joins("JOIN jav j ON j.id = jim.jav_id").
			Joins("JOIN video_location vl ON vl.jav_id = j.id").
			Joins("JOIN directory d ON d.id = vl.directory_id").
			Where("jim.jav_idol_id = ? AND jim.jav_id = ?", idolID, javID).
			Where(activeDirectoryWhereSQL("d"))
		visible = applyDirectoryFilter(visible, "vl", directoryIDs)
		if err := visible.Count(&count).Error; err != nil {
			return fmt.Errorf("validate idol cover jav: %w", err)
		}
		if count == 0 {
			return errors.New("cover jav is not available for idol")
		}

		updates["cover_jav_id"] = javID
		if err := tx.Model(&models.JavIdol{}).Where("id = ?", idolID).Updates(updates).Error; err != nil {
			return fmt.Errorf("update jav idol cover selection: %w", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return store.GetJavIdolSummary(ctx, idolID, directoryIDs)
}

func normalizeCoverCropLeft(value float64) float64 {
	if value < 0 || !isFiniteFloat(value) {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func isFiniteFloat(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// FindIdolSoloCode returns one solo work code for the idol, when available.
func (store *Store) FindIdolSoloCode(ctx context.Context, idolID int64) (string, error) {
	if idolID == 0 {
		return "", errors.New("idol id cannot be zero")
	}
	sub := store.conn.WithContext(ctx).
		Table("jav_idol_map jim_count").
		Select("jim_count.jav_id, COUNT(*) as c").
		Group("jav_id")

	var codes []string
	if err := store.conn.WithContext(ctx).
		Table("jav_idol_map jim").
		Select("j.code").
		Joins("JOIN jav j ON j.id = jim.jav_id").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("LEFT JOIN (?) s ON s.jav_id = jim.jav_id", sub).
		Where("jim.jav_idol_id = ?", idolID).
		Where("s.c = 1").
		Where(activeDirectoryWhereSQL("d")).
		Group("j.code").
		Order("RANDOM()").
		Limit(1).
		Pluck("j.code", &codes).Error; err != nil {
		return "", fmt.Errorf("find idol solo code: %w", err)
	}
	if len(codes) == 0 {
		return "", nil
	}
	return strings.TrimSpace(codes[0]), nil
}

// ListIdolsMissingProfile returns idols with incomplete profiles and their lookup aliases.
func (store *Store) ListIdolsMissingProfile(ctx context.Context) ([]JavIdolSummary, error) {
	var idols []JavIdolSummary
	soloIdols := store.buildVisibleSoloIdolCoverQuery(ctx, nil)
	if err := store.conn.WithContext(ctx).
		Model(&models.JavIdol{}).Select("jav_idol.id, jav_idol.name").
		Joins("JOIN (?) solo_idols ON solo_idols.jav_idol_id = jav_idol.id", soloIdols).
		Where(`
(
  roman_name IS NULL OR roman_name = '' OR
  chinese_name IS NULL OR chinese_name = '' OR
  height_cm IS NULL OR
  birth_date IS NULL OR
  bust IS NULL OR
  waist IS NULL OR
  hips IS NULL OR
  cup IS NULL
)`).
		Order("id").
		Find(&idols).Error; err != nil {
		return nil, fmt.Errorf("list idols missing profile: %w", err)
	}
	return idols, store.attachJavIdolAliases(ctx, idols)
}

// UpdateIdolProfile updates missing idol profile fields with fetched info.
func (store *Store) UpdateIdolProfile(ctx context.Context, idolID int64, info *metadata.ActressInfo) (bool, error) {
	if idolID == 0 {
		return false, errors.New("idol id cannot be zero")
	}
	if info == nil {
		return false, errors.New("actress info is nil")
	}
	var idol models.JavIdol
	if err := store.conn.WithContext(ctx).Where("id = ?", idolID).First(&idol).Error; err != nil {
		return false, fmt.Errorf("get idol profile: %w", err)
	}

	updates := make(map[string]any)
	addTextUpdate := func(column, current, value string) {
		value = strings.TrimSpace(value)
		if value == "" || strings.TrimSpace(current) != "" {
			return
		}
		updates[column] = value
	}
	addIntUpdate := func(column string, current *int, value int) {
		if value <= 0 || current != nil {
			return
		}
		updates[column] = value
	}

	addTextUpdate("roman_name", idol.RomanName, info.RomanName)
	addTextUpdate("chinese_name", idol.ChineseName, info.ChineseName)
	addIntUpdate("height_cm", idol.HeightCM, info.HeightCM)
	if info.BirthDate > 0 && idol.BirthDate == nil {
		updates["birth_date"] = time.Unix(int64(info.BirthDate), 0).UTC()
	}
	addIntUpdate("bust", idol.Bust, info.Bust)
	addIntUpdate("waist", idol.Waist, info.Waist)
	addIntUpdate("hips", idol.Hips, info.Hips)
	addIntUpdate("cup", idol.Cup, info.Cup)

	updated := false
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(updates) > 0 {
			if err := tx.Model(&models.JavIdol{}).Where("id = ?", idolID).Updates(updates).Error; err != nil {
				return fmt.Errorf("update idol profile: %w", err)
			}
			updated = true
		}
		// Keep provider spellings searchable without taking another idol's name.
		alias := strings.TrimSpace(info.JapaneseName)
		if alias == "" {
			return nil
		}
		res := tx.Exec(`INSERT INTO jav_idol_alias (jav_idol_id, alias, created_at)
            SELECT id, ?, CURRENT_TIMESTAMP FROM jav_idol
            WHERE id = ? AND ? NOT IN (coalesce(roman_name,''), coalesce(chinese_name,''))
            AND NOT EXISTS (SELECT 1 FROM jav_idol WHERE name = ?)
            ON CONFLICT(alias) DO NOTHING`, alias, idolID, alias, alias)
		if res.Error != nil {
			return fmt.Errorf("add idol profile alias: %w", res.Error)
		}
		updated = updated || res.RowsAffected > 0
		return nil
	})
	return updated && err == nil, err
}

// ListVideosForJavScan loads fields used by the jav scanner.
func (store *Store) ListVideosForJavScan(ctx context.Context) ([]JavScanVideo, error) {
	var videos []JavScanVideo
	if err := store.videosForJavScanQuery(ctx).
		Order("vl.updated_at DESC, vl.id DESC").
		Find(&videos).Error; err != nil {
		return nil, fmt.Errorf("list videos for jav scan: %w", err)
	}
	return videos, nil
}

// GetVideoForJavScan loads one active video location snapshot for a jav link task.
func (store *Store) GetVideoForJavScan(ctx context.Context, locationID int64) (*JavScanVideo, error) {
	if locationID <= 0 {
		return nil, errors.New("location id cannot be zero")
	}
	var video JavScanVideo
	err := store.videosForJavScanQuery(ctx).
		Where("vl.id = ?", locationID).
		Take(&video).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get video for jav scan: %w", err)
	}
	return &video, nil
}

func (store *Store) videosForJavScanQuery(ctx context.Context) *gorm.DB {
	return store.conn.WithContext(ctx).
		Table("video_location vl").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Joins("JOIN video v ON v.id = vl.video_id").
		Joins("LEFT JOIN jav j ON j.id = vl.jav_id").
		Where("COALESCE(d.is_delete, 0) = 0").
		Where("COALESCE(d.missing, 0) = 0").
		Select("vl.id AS location_id, vl.video_id, COALESCE(NULLIF(vl.filename, ''), vl.relative_path) AS filename, vl.jav_id, j.code AS jav_code, vl.updated_at, coalesce(CAST(vl.updated_at AS TEXT),'') AS revision, v.duration_sec, v.jav_scrape_override")
}

// GetJavByCode fetches a jav record by code.
func (store *Store) GetJavByCode(ctx context.Context, code string) (*models.Jav, error) {
	var javRec models.Jav
	err := store.conn.WithContext(ctx).Where("code = ?", util.NormalizeJavCode(code)).First(&javRec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get jav by code: %w", err)
	}
	return &javRec, nil
}

// GetJavCoverMetadata accepts lowercased cover keys. Missing records return
// an unknown classification and no release date.
func (store *Store) GetJavCoverMetadata(ctx context.Context, code string) (isUncensored *bool, releaseUnix int64, err error) {
	var item models.Jav
	err = store.conn.WithContext(ctx).Select("is_uncensored", "release_unix").
		Where("code = ?", util.NormalizeJavCode(code)).Limit(1).Find(&item).Error
	if err != nil {
		return nil, 0, fmt.Errorf("get jav cover metadata: %w", err)
	}
	return item.IsUncensored, item.ReleaseUnix, nil
}

// SetVideoLocationJavID links a file location to a jav record, guarding against stale updates when expectedUpdatedAt is provided.
func (store *Store) SetVideoLocationJavID(ctx context.Context, locationID, javID int64, expectedUpdatedAt time.Time) error {
	return setVideoLocationJavIDTx(store.conn.WithContext(ctx), locationID, 0, javID, expectedUpdatedAt)
}

// SetVideoLocationJavIDForVideo links a file location to a jav record while ensuring the location still points at the scanned video.
func (store *Store) SetVideoLocationJavIDForVideo(ctx context.Context, locationID, videoID, javID int64, expectedUpdatedAt time.Time) error {
	return setVideoLocationJavIDTx(store.conn.WithContext(ctx), locationID, videoID, javID, expectedUpdatedAt)
}

// SaveJavInfoAndLinkLocation upserts jav metadata and associates the video location in one transaction.
func (store *Store) SaveJavInfoAndLinkLocation(ctx context.Context, info *metadata.JavInfo, locationID int64, expectedUpdatedAt time.Time) (*models.Jav, error) {
	return store.SaveJavInfoAndLinkLocationForVideo(ctx, info, locationID, 0, expectedUpdatedAt)
}

// SaveJavInfoAndLinkLocationForVideo upserts jav metadata and associates the video location when it still belongs to the scanned video.
func (store *Store) SaveJavInfoAndLinkLocationForVideo(ctx context.Context, info *metadata.JavInfo, locationID, videoID int64, expectedUpdatedAt time.Time) (*models.Jav, error) {
	if info == nil {
		return nil, errors.New("jav info is nil")
	}
	var javRec *models.Jav
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := saveJavInfoTx(tx, info)
		if err != nil {
			return err
		}
		if err := setVideoLocationJavIDTx(tx, locationID, videoID, rec.ID, expectedUpdatedAt); err != nil {
			return err
		}
		javRec = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	return javRec, nil
}

// SaveJavInfoAndLinkVideoLocations upserts jav metadata and associates every location for a video.
func (store *Store) SaveJavInfoAndLinkVideoLocations(ctx context.Context, info *metadata.JavInfo, videoID int64) (*models.Jav, error) {
	if info == nil {
		return nil, errors.New("jav info is nil")
	}
	if videoID <= 0 {
		return nil, errors.New("video id cannot be zero")
	}
	var javRec *models.Jav
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := saveJavInfoTx(tx, info)
		if err != nil {
			return err
		}
		res := tx.Model(&models.VideoLocation{}).
			Where("video_id = ?", videoID).
			UpdateColumn("jav_id", rec.ID)
		if res.Error != nil {
			return fmt.Errorf("link video locations to jav: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		javRec = rec
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return javRec, nil
}

// SaveManualJavInfoAndLinkVideoLocations atomically upserts manually entered JAV
// metadata, records the manual scrape override, and associates every location
// for the video with the resulting JAV record.
func (store *Store) SaveManualJavInfoAndLinkVideoLocations(ctx context.Context, info *metadata.JavInfo, videoID int64) (*models.Jav, error) {
	if info == nil {
		return nil, errors.New("jav info is nil")
	}
	if videoID <= 0 {
		return nil, errors.New("video id cannot be zero")
	}

	var javRec *models.Jav
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := saveJavInfoTx(tx, info)
		if err != nil {
			return err
		}
		res := tx.Model(&models.VideoLocation{}).
			Where("video_id = ?", videoID).
			UpdateColumn("jav_id", rec.ID)
		if res.Error != nil {
			return fmt.Errorf("link video locations to jav: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		override := models.JavScrapeOverrideManualPrefix + rec.Code
		if err := updateVideoJavScrapeOverrideTx(tx, videoID, override, time.Now().UnixMilli()); err != nil {
			return err
		}
		javRec = rec
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return javRec, nil
}

// LinkVideoLocationsToExistingJav atomically records a manual scrape override
// and associates every location for a video with an existing JAV record without
// changing that record's metadata.
func (store *Store) LinkVideoLocationsToExistingJav(ctx context.Context, code string, videoID int64) (*models.Jav, error) {
	code = util.NormalizeJavCode(code)
	if code == "" {
		return nil, errors.New("jav code is required")
	}
	if videoID <= 0 {
		return nil, errors.New("video id cannot be zero")
	}

	var javRec *models.Jav
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := lockJavByCodeTx(tx, code)
		if err != nil {
			return err
		}
		if rec == nil {
			return nil
		}
		if err := tx.Model(&models.VideoLocation{}).
			Where("video_id = ?", videoID).
			UpdateColumn("jav_id", rec.ID).Error; err != nil {
			return fmt.Errorf("link video locations to existing jav: %w", err)
		}
		override := models.JavScrapeOverrideManualPrefix + code
		if err := updateVideoJavScrapeOverrideTx(tx, videoID, override, time.Now().UnixMilli()); err != nil {
			return err
		}
		javRec = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	return javRec, nil
}

// SaveJavInfo upserts jav metadata without linking it to a video location.
func (store *Store) SaveJavInfo(ctx context.Context, info *metadata.JavInfo) (*models.Jav, error) {
	if info == nil {
		return nil, errors.New("jav info is nil")
	}
	var javRec *models.Jav
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := saveJavInfoTx(tx, info)
		if err != nil {
			return err
		}
		javRec = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	return javRec, nil
}

// DeleteOrphanJavs removes unreferenced metadata only when it has no watch history.
func (store *Store) DeleteOrphanJavs(ctx context.Context) error {
	var orphanIDs []int64
	sub := store.conn.WithContext(ctx).Model(&models.VideoLocation{}).Select("DISTINCT jav_id").Where("jav_id IS NOT NULL")
	if err := store.conn.WithContext(ctx).Model(&models.Jav{}).
		Where("id NOT IN (?) AND watched_ms = 0", sub).
		Pluck("id", &orphanIDs).Error; err != nil {
		return fmt.Errorf("find orphan javs: %w", err)
	}
	if len(orphanIDs) == 0 {
		return nil
	}

	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Recheck under the transaction's write lock in case a checkpoint arrived.
		eligible := tx.Model(&models.Jav{}).Select("id").Where("id IN ? AND watched_ms = 0", orphanIDs)
		if err := tx.Where("jav_id IN (?)", eligible).Delete(&models.JavTagMap{}).Error; err != nil {
			return fmt.Errorf("delete orphan jav tag maps: %w", err)
		}
		if err := tx.Where("jav_id IN (?)", eligible).Delete(&models.JavIdolMap{}).Error; err != nil {
			return fmt.Errorf("delete orphan jav idol maps: %w", err)
		}
		if err := tx.Where("id IN ? AND watched_ms = 0", orphanIDs).Delete(&models.Jav{}).Error; err != nil {
			return fmt.Errorf("delete orphan javs: %w", err)
		}
		return nil
	})
}

// ListJavCodesForDirectory 返回指定目录中可见视频关联的去重 JAV 番号。
func (store *Store) ListJavCodesForDirectory(ctx context.Context, directoryID int64) ([]string, error) {
	if directoryID <= 0 {
		return nil, errors.New("directory id must be positive")
	}
	var codes []string
	if err := store.conn.WithContext(ctx).
		Table("jav j").
		Joins("JOIN video_location vl ON vl.jav_id = j.id").
		Joins("JOIN directory d ON d.id = vl.directory_id").
		Where("vl.directory_id = ?", directoryID).
		Where(activeDirectoryWhereSQL("d")).
		Where("COALESCE(j.code, '') <> ''").
		Distinct("j.code").
		Order("j.code").
		Pluck("j.code", &codes).Error; err != nil {
		return nil, fmt.Errorf("list jav codes for directory: %w", err)
	}
	return codes, nil
}

// ListJavsNeedingStudioNames returns dated, coded JAVs with no linked studio.
func (store *Store) ListJavsNeedingStudioNames(ctx context.Context) ([]JavEnrichmentItem, error) {
	var items []JavEnrichmentItem
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Select("id, code, release_unix, studio_id, is_uncensored").
		Where("release_unix > 0").
		Where("TRIM(COALESCE(code, '')) <> ''").
		Where("studio_id IS NULL").
		Order("created_at ASC, id ASC").
		Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list javs needing studio names: %w", err)
	}
	return items, nil
}

// ListJavsMissingSeries returns dated, coded works whose series is still unknown.
func (store *Store) ListJavsMissingSeries(ctx context.Context) ([]JavEnrichmentItem, error) {
	var items []JavEnrichmentItem
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Select("id, code, release_unix, studio_id, series_id, is_uncensored").
		Where("release_unix > 0").
		Where("TRIM(COALESCE(code, '')) <> ''").
		Where("series_id IS NULL AND no_series = ?", false).
		Order("created_at ASC, id ASC").
		Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list javs missing series: %w", err)
	}
	return items, nil
}

// ListJavsMissingIdols returns dated, coded JAVs with no idol mappings, regardless of censor state.
func (store *Store) ListJavsMissingIdols(ctx context.Context) ([]JavEnrichmentItem, error) {
	var items []JavEnrichmentItem
	idols := store.conn.WithContext(ctx).
		Table("jav_idol_map jim").Select("1").Where("jim.jav_id = jav.id")
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Select("id, code, release_unix, studio_id, series_id, is_uncensored").
		Where("release_unix > 0").
		Where("TRIM(COALESCE(code, '')) <> ''").
		Where("NOT EXISTS (?)", idols).
		Order("created_at ASC, id ASC").
		Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list javs missing idols: %w", err)
	}
	return items, nil
}

// UpdateMissingJavSeriesStudios assigns a studio to series that can be inferred from a linked JAV row.
func (store *Store) UpdateMissingJavSeriesStudios(ctx context.Context) (int64, error) {
	type candidate struct {
		SeriesID int64 `gorm:"column:series_id"`
		StudioID int64 `gorm:"column:studio_id"`
	}

	var candidates []candidate
	if err := store.conn.WithContext(ctx).
		Table("jav_series js").
		Select("js.id AS series_id, MIN(j.studio_id) AS studio_id").
		Joins("JOIN jav j ON j.series_id = js.id").
		Where("js.studio_id IS NULL").
		Where("j.studio_id IS NOT NULL").
		Group("js.id").
		Scan(&candidates).Error; err != nil {
		return 0, fmt.Errorf("list jav series studio candidates: %w", err)
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	var updated int64
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range candidates {
			if item.SeriesID <= 0 || item.StudioID <= 0 {
				continue
			}
			res := tx.Model(&models.JavSeries{}).
				Where("id = ? AND studio_id IS NULL", item.SeriesID).
				Update("studio_id", item.StudioID)
			if res.Error != nil {
				return fmt.Errorf("update jav series studio id=%d: %w", item.SeriesID, res.Error)
			}
			updated += res.RowsAffected
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return updated, nil
}

// UpdateJavStudio records the studio lookup result for a JAV row.
func (store *Store) UpdateJavStudio(ctx context.Context, javID int64, studio string) error {
	if javID == 0 {
		return errors.New("jav id cannot be zero")
	}
	studio = strings.TrimSpace(studio)
	if studio == "" {
		return nil
	}
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rec, err := ensureStudioTx(tx, studio)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.Jav{}).
			Where("id = ?", javID).
			Updates(map[string]any{
				"studio_id": rec.ID,
			}).Error; err != nil {
			return fmt.Errorf("update jav studio: %w", err)
		}
		return nil
	})
}

// UpdateJavStudioIfMissing records the studio lookup result without overwriting an existing studio.
func (store *Store) UpdateJavStudioIfMissing(ctx context.Context, javID int64, studio string) (bool, error) {
	if javID == 0 {
		return false, errors.New("jav id cannot be zero")
	}
	studio = strings.TrimSpace(studio)
	if studio == "" {
		return false, nil
	}
	var updated bool
	err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var javRec models.Jav
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "studio_id").
			Where("id = ?", javID).
			First(&javRec).Error; err != nil {
			return fmt.Errorf("get jav studio: %w", err)
		}
		if javRec.StudioID != nil {
			return nil
		}
		rec, err := ensureStudioTx(tx, studio)
		if err != nil {
			return err
		}
		res := tx.Model(&models.Jav{}).
			Where("id = ? AND studio_id IS NULL", javID).
			Update("studio_id", rec.ID)
		if res.Error != nil {
			return fmt.Errorf("update missing jav studio: %w", res.Error)
		}
		updated = res.RowsAffected > 0
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

// UpdateJavSeries records the series lookup result for a JAV row.
func (store *Store) UpdateJavSeries(ctx context.Context, javID int64, series string) error {
	if javID == 0 {
		return errors.New("jav id cannot be zero")
	}
	series = strings.TrimSpace(series)
	if series == "" {
		return nil
	}
	return store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var javRec models.Jav
		if err := tx.Select("id", "studio_id", "no_series").Where("id = ?", javID).First(&javRec).Error; err != nil {
			return fmt.Errorf("get jav for series: %w", err)
		}
		if javRec.NoSeries {
			return nil
		}
		rec, err := ensureSeriesWithStudioTx(tx, series, javRec.StudioID)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.Jav{}).
			Where("id = ?", javID).
			Update("series_id", rec.ID).Error; err != nil {
			return fmt.Errorf("update jav series: %w", err)
		}
		return nil
	})
}

// ConfirmJavNoSeriesIfMissing only applies to the still-unassigned movie that
// started the lookup. Never clear a series chosen while the request was in flight.
func (store *Store) ConfirmJavNoSeriesIfMissing(ctx context.Context, item JavEnrichmentItem) (bool, error) {
	result := store.conn.WithContext(ctx).Model(&models.Jav{}).
		Where("id = ? AND code = ? AND release_unix = ?", item.ID, item.Code, item.ReleaseUnix).
		Where("series_id IS NULL AND no_series = ?", false).
		Where("is_uncensored IS NULL OR is_uncensored = ?", false).
		Update("no_series", true)
	if result.Error != nil {
		return false, fmt.Errorf("confirm jav has no series: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

// UpdateJavSeriesIfMissing records the series lookup result without overwriting an existing series.
func (store *Store) UpdateJavSeriesIfMissing(ctx context.Context, item JavEnrichmentItem, series string) (bool, error) {
	javID := item.ID
	if javID == 0 {
		return false, errors.New("jav id cannot be zero")
	}
	series = strings.TrimSpace(series)
	if series == "" {
		return false, nil
	}
	var updated bool
	err := store.movieWrite(ctx, func(tx *gorm.DB) error {
		var javRec models.Jav
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "code", "release_unix", "series_id", "no_series").
			Where("id = ?", javID).
			First(&javRec).Error; err != nil {
			return fmt.Errorf("get jav for series: %w", err)
		}
		if javRec.NoSeries || javRec.SeriesID != nil || !item.sameMovie(&javRec) {
			return nil
		}
		// Scans assign the studio in the separate series_studio step.
		rec, err := ensureSeriesTx(tx, series)
		if err != nil {
			return err
		}
		res := tx.Model(&models.Jav{}).
			Where("id = ? AND series_id IS NULL AND no_series = ?", javID, false).
			Update("series_id", rec.ID)
		if res.Error != nil {
			return fmt.Errorf("update missing jav series: %w", res.Error)
		}
		updated = res.RowsAffected > 0
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

// AppendJavIdolsIfMissingForProvider appends idol mappings when none exist yet.
func (store *Store) AppendJavIdolsIfMissingForProvider(ctx context.Context, item JavEnrichmentItem, names []string, provider metadata.Provider) (bool, error) {
	if item.ID == 0 {
		return false, errors.New("jav id cannot be zero")
	}
	return store.appendJavIdolsIfMissingForProvider(ctx, item, names, provider)
}

func saveJavInfoTx(tx *gorm.DB, info *metadata.JavInfo, now ...time.Time) (*models.Jav, error) {
	if tx == nil {
		return nil, errors.New("tx is nil")
	}
	ts := time.Now()
	if len(now) > 0 {
		ts = now[0]
	}

	code := util.NormalizeJavCode(info.Code)
	javRec, err := lockJavByCodeTx(tx, code)
	if err != nil {
		return nil, err
	}
	if javRec == nil {
		javRec = &models.Jav{Code: code, CoverCropPosition: 1}
	}
	provider := metadata.ParseProvider(int(info.Provider))
	if provider == metadata.ProviderJavDatabase || provider == metadata.ProviderThePornDB {
		return nil, errors.New("english JAV metadata cannot be persisted")
	}
	if title := strings.TrimSpace(info.Title); title != "" && title != javRec.Title {
		javRec.Title = title
		javRec.ZhTitle = ""
	}
	if zhTitle := strings.TrimSpace(info.ZhTitle); zhTitle != "" && strings.TrimSpace(javRec.ZhTitle) == "" {
		javRec.ZhTitle = zhTitle
	}
	javRec.ReleaseUnix = info.ReleaseUnix
	javRec.DurationMin = info.DurationMin
	javRec.FetchedAt = ts
	if info.IsUncensored != nil {
		isUncensored := *info.IsUncensored
		javRec.IsUncensored = &isUncensored
	} else if provider == metadata.ProviderManualScrape {
		// Manual submissions explicitly select unknown. Automatic lookups may lack this field.
		javRec.IsUncensored = nil
	}
	manualMetadata := provider == metadata.ProviderManualScrape || provider == metadata.ProviderUser
	if studio := strings.TrimSpace(info.Studio); manualMetadata && studio != "" {
		studioRec, err := ensureStudioTx(tx, studio)
		if err != nil {
			return nil, err
		}
		javRec.StudioID = &studioRec.ID
	}
	if series := strings.TrimSpace(info.Series); manualMetadata && !javRec.NoSeries && series != "" {
		seriesRec, err := ensureSeriesTx(tx, series)
		if err != nil {
			return nil, err
		}
		javRec.SeriesID = &seriesRec.ID
	}
	// Sample images are resolved lazily by the detail API. Metadata scans must
	// neither import provider sample images nor overwrite a previously resolved
	// list. Studio and series are enriched in the background; only explicit
	// manual input may write them during a scrape. Preserve the user-selected
	// portrait crop position as well.
	omit := []string{"sample_images", "watched_ms", "cover_crop_position", "no_series"}
	if !manualMetadata {
		omit = append(omit, "studio_id", "series_id")
	}
	if err := tx.Omit(omit...).Save(javRec).Error; err != nil {
		return nil, fmt.Errorf("save jav: %w", err)
	}

	tags, err := ensureJavTagsTx(tx, info.Tags, info.Provider)
	if err != nil {
		return nil, err
	}
	// Manual metadata replaces the submitted collections, including empty lists.
	// Automatic providers retain their per-provider tags and fill missing idols.
	if provider == metadata.ProviderManualScrape {
		tagIDs := make([]int64, 0, len(tags))
		for _, tag := range tags {
			tagIDs = append(tagIDs, tag.ID)
		}
		if err := replaceJavScrapedTagsTx(tx, javRec.ID, tagIDs); err != nil {
			return nil, err
		}
		idols, err := ensureJavIdolsTx(tx, info.Actors)
		if err != nil {
			return nil, err
		}
		idolIDs := make([]int64, 0, len(idols))
		for _, idol := range idols {
			idolIDs = append(idolIDs, idol.ID)
		}
		if err := replaceJavIdolsTx(tx, javRec.ID, idolIDs); err != nil {
			return nil, err
		}
		return javRec, nil
	}
	if err := replaceJavTagsForProviderTx(tx, javRec.ID, tags, info.Provider); err != nil {
		return nil, err
	}
	if err := appendJavIdolsTx(tx, javRec, info.Actors); err != nil {
		return nil, err
	}
	return javRec, nil
}

// SetJavSampleImagesIfEmpty replaces empty results or a not-found sentinel with
// sample images, preserving any existing image list.
func (store *Store) SetJavSampleImagesIfEmpty(ctx context.Context, javID int64, images models.JavSampleImages) (models.JavSampleImages, error) {
	return store.SaveJavSampleImages(ctx, javID, images, false)
}

// SaveJavSampleImages allows a manual refresh to replace an existing list.
func (store *Store) SaveJavSampleImages(ctx context.Context, javID int64, images models.JavSampleImages, replace bool) (models.JavSampleImages, error) {
	if javID <= 0 {
		return nil, errors.New("jav id must be positive")
	}
	images = normalizeJavSampleImages(images)
	if len(images) == 0 {
		return models.JavSampleImages{}, nil
	}

	query := store.conn.WithContext(ctx).Model(&models.Jav{}).Where("id = ?", javID)
	if !replace {
		query = query.Where(`TRIM(COALESCE(sample_images, '')) IN ('', '[]', 'null') OR sample_images = ?`, models.NewJavSampleImagesNotFound())
	}
	result := query.UpdateColumn("sample_images", images)
	if result.Error != nil {
		return nil, fmt.Errorf("update JAV sample images: %w", result.Error)
	}

	var stored models.Jav
	if err := store.conn.WithContext(ctx).
		Select("id", "sample_images").
		Where("id = ?", javID).
		First(&stored).Error; err != nil {
		return nil, fmt.Errorf("load JAV sample images: %w", err)
	}
	if stored.SampleImages == nil {
		stored.SampleImages = models.JavSampleImages{}
	}
	return stored.SampleImages, nil
}

// MarkJavSampleImagesNotFound stores a sentinel without replacing an existing result.
func (store *Store) MarkJavSampleImagesNotFound(ctx context.Context, javID int64) error {
	if javID <= 0 {
		return errors.New("jav id must be positive")
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Where("id = ?", javID).
		Where(`TRIM(COALESCE(sample_images, '')) IN ('', '[]', 'null')`).
		UpdateColumn("sample_images", models.NewJavSampleImagesNotFound()).Error; err != nil {
		return fmt.Errorf("mark JAV sample images not found: %w", err)
	}
	return nil
}

func normalizeJavSampleImages(images models.JavSampleImages) models.JavSampleImages {
	normalized := make(models.JavSampleImages, 0, len(images))
	seen := make(map[string]struct{}, len(images))
	for _, image := range images {
		thumbnailURL := strings.TrimSpace(image.ThumbnailURL)
		detailURL := strings.TrimSpace(image.DetailURL)
		if thumbnailURL == "" {
			thumbnailURL = detailURL
		}
		if detailURL == "" {
			detailURL = thumbnailURL
		}
		if thumbnailURL == "" {
			continue
		}
		key := thumbnailURL + "\x00" + detailURL
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, models.JavSampleImage{
			ThumbnailURL: thumbnailURL,
			DetailURL:    detailURL,
		})
	}
	return normalized
}

// UpdateJavIsUncensoredIfUnknown records an uncensored/censored classification
// without overwriting an existing explicit value.
func (store *Store) UpdateJavIsUncensoredIfUnknown(ctx context.Context, javID int64, isUncensored bool) error {
	if javID == 0 {
		return errors.New("jav id cannot be zero")
	}
	if err := store.conn.WithContext(ctx).
		Model(&models.Jav{}).
		Where("id = ? AND is_uncensored IS NULL", javID).
		Update("is_uncensored", isUncensored).Error; err != nil {
		return fmt.Errorf("update jav is_uncensored: %w", err)
	}
	return nil
}

func normalizeJavTagProvider(provider metadata.Provider) metadata.Provider {
	provider = metadata.ParseProvider(int(provider))
	if provider == metadata.ProviderUnknown {
		return metadata.ProviderJavBus
	}
	return provider
}

func lockJavByCodeTx(tx *gorm.DB, code string) (*models.Jav, error) {
	var javRec models.Jav
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", code).First(&javRec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get jav by code: %w", err)
	}
	return &javRec, nil
}

func ensureStudioTx(tx *gorm.DB, name string) (*models.JavStudio, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("studio name cannot be empty")
	}
	studio, err := findJavStudioByNameOrAliasTx(tx, name)
	if err != nil {
		return nil, err
	}
	if studio != nil {
		return studio, nil
	}
	studio = &models.JavStudio{Name: name}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(studio).Error; err != nil {
		return nil, fmt.Errorf("ensure studio %q: %w", name, err)
	}
	if studio.ID == 0 {
		if err := tx.Where("name = ?", name).First(studio).Error; err != nil {
			return nil, fmt.Errorf("load studio %q: %w", name, err)
		}
	}
	return studio, nil
}

func findJavStudioByNameOrAliasTx(tx *gorm.DB, name string) (*models.JavStudio, error) {
	var studio models.JavStudio
	err := tx.Where("name = ?", name).First(&studio).Error
	if err == nil {
		return &studio, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("load studio %q: %w", name, err)
	}
	err = tx.
		Table("jav_studio_alias jsa").
		Select("js.*").
		Joins("JOIN jav_studio js ON js.id = jsa.jav_studio_id").
		Where("jsa.alias = ?", name).
		Limit(1).
		Scan(&studio).Error
	if err != nil {
		return nil, fmt.Errorf("load studio alias %q: %w", name, err)
	}
	if studio.ID > 0 {
		return &studio, nil
	}
	return nil, nil
}

func ensureSeriesTx(tx *gorm.DB, name string) (*models.JavSeries, error) {
	return ensureSeriesWithStudioTx(tx, name, nil)
}

func ensureSeriesWithStudioTx(tx *gorm.DB, name string, studioID *int64) (*models.JavSeries, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("series name cannot be empty")
	}
	series := models.JavSeries{Name: name}
	if studioID != nil && *studioID > 0 {
		series.StudioID = studioID
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&series).Error; err != nil {
		return nil, fmt.Errorf("ensure series %q: %w", name, err)
	}
	if series.ID != 0 {
		return &series, nil
	}
	if err := tx.Where("name = ?", name).First(&series).Error; err != nil {
		return nil, fmt.Errorf("load series %q: %w", name, err)
	}
	return &series, nil
}

func resolveJavEditTagIDsTx(tx *gorm.DB, selected *[]int64, names []string, provider metadata.Provider) ([]int64, error) {
	var ids []int64
	if selected != nil {
		ids = append(ids, (*selected)...)
	}
	tags, err := ensureJavTagsTx(tx, names, provider)
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		ids = append(ids, tag.ID)
	}
	return ids, nil
}

func ensureJavTagsTx(tx *gorm.DB, names []string, provider metadata.Provider) ([]models.JavTag, error) {
	isUser := provider == metadata.ProviderUser
	var unique []string
	if isUser {
		unique = normalizeNames(names)
	} else {
		var err error
		unique, err = normalizeScrapedJavTagNames(names)
		if err != nil {
			return nil, err
		}
	}
	if len(unique) == 0 {
		return nil, nil
	}
	var tags []models.JavTag
	for _, name := range unique {
		tag := models.JavTag{Name: name, IsUser: isUser}
		if err := tx.Where("name = ? AND is_user = ?", name, isUser).FirstOrCreate(&tag).Error; err != nil {
			return nil, fmt.Errorf("ensure jav tag %q: %w", name, err)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

func normalizeScrapedJavTagNames(names []string) ([]string, error) {
	unique := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		traditional, err := util.TraditionalizeChineseName(name)
		if err != nil {
			return nil, fmt.Errorf("normalize scraped JAV tag %q: %w", name, err)
		}
		if _, ok := seen[traditional]; ok {
			continue
		}
		seen[traditional] = struct{}{}
		unique = append(unique, traditional)
	}
	return unique, nil
}

func replaceJavTagsForProviderTx(tx *gorm.DB, javID int64, tags []models.JavTag, provider metadata.Provider) error {
	if javID == 0 {
		return errors.New("jav id cannot be zero")
	}
	provider = normalizeJavTagProvider(provider)
	if err := tx.
		Where("jav_id = ? AND provider = ?", javID, int(provider)).
		Delete(&models.JavTagMap{}).Error; err != nil {
		return fmt.Errorf("delete jav tag maps for provider: %w", err)
	}
	if len(tags) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]models.JavTagMap, 0, len(tags))
	for _, tag := range tags {
		if tag.ID == 0 {
			continue
		}
		rows = append(rows, models.JavTagMap{JavID: javID, JavTagID: tag.ID, Provider: int(provider), CreatedAt: now})
	}
	if len(rows) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return fmt.Errorf("insert jav tag maps for provider: %w", err)
	}
	return nil
}

func deleteJavTagIfUnusedTx(tx *gorm.DB, tagID int64) error {
	if tagID <= 0 {
		return nil
	}
	var count int64
	if err := tx.Model(&models.JavTagMap{}).Where("jav_tag_id = ?", tagID).Count(&count).Error; err != nil {
		return fmt.Errorf("count jav tag maps: %w", err)
	}
	if count > 0 {
		return nil
	}
	if err := tx.Delete(&models.JavTag{}, tagID).Error; err != nil {
		return fmt.Errorf("delete jav tag: %w", err)
	}
	return nil
}

func appendJavIdolsTx(tx *gorm.DB, javRec *models.Jav, names []string) error {
	if javRec == nil || javRec.ID == 0 {
		return errors.New("jav record is missing")
	}

	var existingCount int64
	if err := tx.Model(&models.JavIdolMap{}).
		Where("jav_idol_map.jav_id = ?", javRec.ID).
		Count(&existingCount).Error; err != nil {
		return fmt.Errorf("count jav idol maps: %w", err)
	}
	if existingCount > 0 {
		return nil
	}

	idols, err := ensureJavIdolsTx(tx, names)
	if err != nil {
		return err
	}
	if len(idols) == 0 {
		return nil
	}
	if err := tx.Model(javRec).Association("Idols").Append(idols); err != nil {
		return fmt.Errorf("append jav idols: %w", err)
	}
	return nil
}

func (store *Store) appendJavIdolsIfMissingForProvider(ctx context.Context, item JavEnrichmentItem, names []string, provider metadata.Provider) (bool, error) {
	provider = metadata.ParseProvider(int(provider))
	if provider == metadata.ProviderJavDatabase || provider == metadata.ProviderThePornDB {
		return false, errors.New("english JAV idols cannot be persisted")
	}
	unique := normalizeNames(names)
	if len(unique) == 0 {
		return false, nil
	}

	var updated bool
	err := store.movieWrite(ctx, func(tx *gorm.DB) error {
		var javRec models.Jav
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "code", "release_unix").First(&javRec, item.ID).Error; err != nil {
			return fmt.Errorf("get jav for idol append: %w", err)
		}
		if !item.sameMovie(&javRec) {
			return nil
		}
		var existingCount int64
		if err := tx.Model(&models.JavIdolMap{}).
			Where("jav_idol_map.jav_id = ?", item.ID).
			Count(&existingCount).Error; err != nil {
			return fmt.Errorf("count jav idol maps: %w", err)
		}
		if existingCount > 0 {
			return nil
		}

		idols, err := ensureJavIdolsTx(tx, unique)
		if err != nil {
			return err
		}
		if len(idols) == 0 {
			return nil
		}
		if err := tx.Model(&javRec).Association("Idols").Append(idols); err != nil {
			return fmt.Errorf("append jav idols: %w", err)
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

func ensureJavIdolsTx(tx *gorm.DB, names []string) ([]models.JavIdol, error) {
	unique := normalizeNames(names)
	if len(unique) == 0 {
		return nil, nil
	}
	var idols []models.JavIdol
	for _, name := range unique {
		idol, err := findOrCreateJavIdolByNameOrAliasTx(tx, name)
		if err != nil {
			return nil, fmt.Errorf("ensure jav idol %q: %w", name, err)
		}
		idols = append(idols, idol)
	}
	return idols, nil
}

func findOrCreateJavIdolByNameOrAliasTx(tx *gorm.DB, name string) (models.JavIdol, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.JavIdol{}, errors.New("jav idol name cannot be empty")
	}
	var idol models.JavIdol
	err := tx.Where("name = ?", name).First(&idol).Error
	if err == nil {
		return idol, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.JavIdol{}, err
	}
	err = tx.
		Table("jav_idol_alias jia").
		Select("ji.*").
		Joins("JOIN jav_idol ji ON ji.id = jia.jav_idol_id").
		Where("jia.alias = ?", name).
		Limit(1).
		Scan(&idol).Error
	if err != nil {
		return models.JavIdol{}, err
	}
	if idol.ID > 0 {
		return idol, nil
	}
	idol = models.JavIdol{Name: name}
	if err := tx.Create(&idol).Error; err != nil {
		return models.JavIdol{}, err
	}
	return idol, nil
}

// MergeJavIdols physically moves source idol relationships onto canonicalID and records source names as aliases.
func (store *Store) MergeJavIdols(ctx context.Context, canonicalID int64, sourceIDs []int64, directoryIDs []int64) (*JavIdolSummary, error) {
	if canonicalID <= 0 {
		return nil, errors.New("canonical_id must be positive")
	}
	cleanSourceIDs := make([]int64, 0, len(sourceIDs))
	seen := map[int64]bool{}
	for _, id := range uniqueInt64s(sourceIDs) {
		if id <= 0 || id == canonicalID || seen[id] {
			continue
		}
		seen[id] = true
		cleanSourceIDs = append(cleanSourceIDs, id)
	}
	if len(cleanSourceIDs) == 0 {
		return nil, errors.New("merge_ids required")
	}

	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var canonical models.JavIdol
		if err := tx.Where("id = ?", canonicalID).First(&canonical).Error; err != nil {
			return fmt.Errorf("find canonical jav idol: %w", err)
		}

		var sources []models.JavIdol
		if err := tx.Where("id IN ?", cleanSourceIDs).Find(&sources).Error; err != nil {
			return fmt.Errorf("find source jav idols: %w", err)
		}
		if len(sources) != len(cleanSourceIDs) {
			return gorm.ErrRecordNotFound
		}
		if err := moveJavIdolAliasesTx(tx, canonical, sources); err != nil {
			return err
		}
		if err := moveJavIdolMapsTx(tx, canonicalID, cleanSourceIDs); err != nil {
			return err
		}
		if err := moveJavIdolFavoriteMapsTx(tx, canonicalID, cleanSourceIDs); err != nil {
			return err
		}
		if err := inheritJavIdolCoverTx(tx, canonical, sources); err != nil {
			return err
		}
		if err := tx.Where("id IN ?", cleanSourceIDs).Delete(&models.JavIdol{}).Error; err != nil {
			return fmt.Errorf("delete merged jav idols: %w", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return store.GetJavIdolSummary(ctx, canonicalID, directoryIDs)
}

// MergeJavStudios moves source studio relationships onto canonicalID and records source names as aliases.
func (store *Store) MergeJavStudios(ctx context.Context, canonicalID int64, sourceIDs []int64, directoryIDs []int64) (*JavStudioSummary, error) {
	if canonicalID <= 0 {
		return nil, errors.New("canonical_id must be positive")
	}
	cleanSourceIDs := make([]int64, 0, len(sourceIDs))
	seen := map[int64]bool{}
	for _, id := range uniqueInt64s(sourceIDs) {
		if id <= 0 || id == canonicalID || seen[id] {
			continue
		}
		seen[id] = true
		cleanSourceIDs = append(cleanSourceIDs, id)
	}
	if len(cleanSourceIDs) == 0 {
		return nil, errors.New("merge_ids required")
	}

	if err := store.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var canonical models.JavStudio
		if err := tx.Where("id = ?", canonicalID).First(&canonical).Error; err != nil {
			return fmt.Errorf("find canonical jav studio: %w", err)
		}
		var sources []models.JavStudio
		if err := tx.Where("id IN ?", cleanSourceIDs).Find(&sources).Error; err != nil {
			return fmt.Errorf("find source jav studios: %w", err)
		}
		if len(sources) != len(cleanSourceIDs) {
			return gorm.ErrRecordNotFound
		}
		return mergeJavStudiosTx(tx, canonical, sources)
	}); err != nil {
		return nil, err
	}
	return store.GetJavStudioSummary(ctx, canonicalID, directoryIDs)
}

func mergeJavStudiosTx(tx *gorm.DB, canonical models.JavStudio, sources []models.JavStudio) error {
	canonicalID := canonical.ID
	cleanSourceIDs := make([]int64, 0, len(sources))
	for _, source := range sources {
		cleanSourceIDs = append(cleanSourceIDs, source.ID)
	}
	if err := moveJavStudioAliasesTx(tx, canonical, sources); err != nil {
		return err
	}
	if err := tx.Model(&models.Jav{}).
		Where("studio_id IN ?", cleanSourceIDs).
		Update("studio_id", canonicalID).Error; err != nil {
		return fmt.Errorf("move jav studio works: %w", err)
	}
	if err := tx.Model(&models.JavSeries{}).
		Where("studio_id IN ?", cleanSourceIDs).
		Update("studio_id", canonicalID).Error; err != nil {
		return fmt.Errorf("move jav studio series: %w", err)
	}
	if err := moveJavStudioFavoriteMapsTx(tx, canonicalID, cleanSourceIDs); err != nil {
		return err
	}
	if err := tx.Where("id IN ?", cleanSourceIDs).Delete(&models.JavStudio{}).Error; err != nil {
		return fmt.Errorf("delete merged jav studios: %w", err)
	}
	return nil
}

func moveJavStudioAliasesTx(tx *gorm.DB, canonical models.JavStudio, sources []models.JavStudio) error {
	sourceIDs := make([]int64, 0, len(sources))
	for _, source := range sources {
		sourceIDs = append(sourceIDs, source.ID)
	}
	if len(sourceIDs) > 0 {
		if err := tx.Exec(
			`DELETE FROM jav_studio_alias
			WHERE jav_studio_id IN ?
			AND EXISTS (
				SELECT 1
				FROM jav_studio_alias canonical_alias
				WHERE canonical_alias.jav_studio_id = ?
				AND canonical_alias.alias = jav_studio_alias.alias
			)`,
			sourceIDs,
			canonical.ID,
		).Error; err != nil {
			return fmt.Errorf("delete duplicate jav studio aliases: %w", err)
		}
		if err := tx.Model(&models.JavStudioAlias{}).
			Where("jav_studio_id IN ?", sourceIDs).
			Update("jav_studio_id", canonical.ID).Error; err != nil {
			return fmt.Errorf("move jav studio aliases: %w", err)
		}
	}

	aliases := make([]models.JavStudioAlias, 0, len(sources))
	seen := map[string]bool{}
	for _, source := range sources {
		alias := strings.TrimSpace(source.Name)
		if alias == "" || alias == canonical.Name || seen[alias] {
			continue
		}
		seen[alias] = true
		aliases = append(aliases, models.JavStudioAlias{
			JavStudioID: canonical.ID,
			Alias:       alias,
			CreatedAt:   time.Now(),
		})
	}
	if len(aliases) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "alias"}},
		DoNothing: true,
	}).Create(&aliases).Error; err != nil {
		return fmt.Errorf("create jav studio aliases: %w", err)
	}
	return nil
}

func moveJavStudioFavoriteMapsTx(tx *gorm.DB, canonicalID int64, sourceIDs []int64) error {
	if err := tx.Exec(
		`INSERT OR IGNORE INTO jav_favorite_map (jav_favorite_group_id, entity_type, entity_id, created_at, sort_order)
		SELECT jav_favorite_group_id, entity_type, ?, MIN(created_at), MIN(sort_order)
		FROM jav_favorite_map
		WHERE entity_type = ? AND entity_id IN ?
		GROUP BY jav_favorite_group_id, entity_type`,
		canonicalID,
		JavFavoriteEntityStudio,
		sourceIDs,
	).Error; err != nil {
		return fmt.Errorf("move jav studio favorite maps: %w", err)
	}
	if err := tx.Where("entity_type = ? AND entity_id IN ?", JavFavoriteEntityStudio, sourceIDs).
		Delete(&models.JavFavoriteMap{}).Error; err != nil {
		return fmt.Errorf("delete source jav studio favorite maps: %w", err)
	}
	return nil
}

func moveJavIdolAliasesTx(tx *gorm.DB, canonical models.JavIdol, sources []models.JavIdol) error {
	sourceIDs := make([]int64, 0, len(sources))
	for _, source := range sources {
		sourceIDs = append(sourceIDs, source.ID)
	}
	if len(sourceIDs) > 0 {
		if err := tx.Exec(
			`DELETE FROM jav_idol_alias
			WHERE jav_idol_id IN ?
			AND EXISTS (
				SELECT 1
				FROM jav_idol_alias canonical_alias
				WHERE canonical_alias.jav_idol_id = ?
				AND canonical_alias.alias = jav_idol_alias.alias
			)`,
			sourceIDs,
			canonical.ID,
		).Error; err != nil {
			return fmt.Errorf("delete duplicate jav idol aliases: %w", err)
		}
		if err := tx.Model(&models.JavIdolAlias{}).
			Where("jav_idol_id IN ?", sourceIDs).
			Update("jav_idol_id", canonical.ID).Error; err != nil {
			return fmt.Errorf("move jav idol aliases: %w", err)
		}
	}

	aliases := make([]models.JavIdolAlias, 0, len(sources)*4)
	seen := map[string]bool{}
	addAlias := func(value string) {
		alias := strings.TrimSpace(value)
		if alias == "" || alias == canonical.Name || alias == canonical.RomanName || alias == canonical.ChineseName {
			return
		}
		key := strings.ToLower(alias)
		if seen[key] {
			return
		}
		seen[key] = true
		aliases = append(aliases, models.JavIdolAlias{
			JavIdolID: canonical.ID,
			Alias:     alias,
			CreatedAt: time.Now(),
		})
	}
	for _, source := range sources {
		addAlias(source.Name)
	}
	if len(aliases) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "alias"}},
		DoNothing: true,
	}).Create(&aliases).Error; err != nil {
		return fmt.Errorf("create jav idol aliases: %w", err)
	}
	return nil
}

func moveJavIdolMapsTx(tx *gorm.DB, canonicalID int64, sourceIDs []int64) error {
	if err := tx.Exec(
		`INSERT OR IGNORE INTO jav_idol_map (jav_id, jav_idol_id, created_at)
		SELECT jav_id, ?, MIN(created_at)
		FROM jav_idol_map
		WHERE jav_idol_id IN ?
		GROUP BY jav_id`,
		canonicalID,
		sourceIDs,
	).Error; err != nil {
		return fmt.Errorf("move jav idol maps: %w", err)
	}
	if err := tx.Where("jav_idol_id IN ?", sourceIDs).Delete(&models.JavIdolMap{}).Error; err != nil {
		return fmt.Errorf("delete source jav idol maps: %w", err)
	}
	return nil
}

func moveJavIdolFavoriteMapsTx(tx *gorm.DB, canonicalID int64, sourceIDs []int64) error {
	if err := tx.Exec(
		`INSERT OR IGNORE INTO jav_favorite_map (jav_favorite_group_id, entity_type, entity_id, created_at, sort_order)
		SELECT jav_favorite_group_id, entity_type, ?, MIN(created_at), MIN(sort_order)
		FROM jav_favorite_map
		WHERE entity_type = ? AND entity_id IN ?
		GROUP BY jav_favorite_group_id, entity_type`,
		canonicalID,
		JavFavoriteEntityIdol,
		sourceIDs,
	).Error; err != nil {
		return fmt.Errorf("move jav idol favorite maps: %w", err)
	}
	if err := tx.Where("entity_type = ? AND entity_id IN ?", JavFavoriteEntityIdol, sourceIDs).Delete(&models.JavFavoriteMap{}).Error; err != nil {
		return fmt.Errorf("delete source jav idol favorite maps: %w", err)
	}
	return nil
}

func inheritJavIdolCoverTx(tx *gorm.DB, canonical models.JavIdol, sources []models.JavIdol) error {
	if canonical.CoverJavID != nil {
		return nil
	}
	for _, source := range sources {
		if source.CoverJavID == nil {
			continue
		}
		if err := tx.Model(&models.JavIdol{}).
			Where("id = ?", canonical.ID).
			Updates(map[string]any{
				"cover_jav_id":    source.CoverJavID,
				"cover_crop_left": source.CoverCropLeft,
			}).Error; err != nil {
			return fmt.Errorf("inherit jav idol cover: %w", err)
		}
		return nil
	}
	return nil
}

func replaceJavIdolsTx(tx *gorm.DB, javID int64, idolIDs []int64) error {
	if javID <= 0 {
		return errors.New("jav id cannot be zero")
	}
	cleanIDs := uniqueInt64s(idolIDs)
	if err := tx.
		Where("jav_id = ?", javID).
		Delete(&models.JavIdolMap{}).Error; err != nil {
		return fmt.Errorf("delete jav idol maps: %w", err)
	}

	if len(cleanIDs) == 0 {
		return nil
	}
	var count int64
	if err := tx.Model(&models.JavIdol{}).
		Where("id IN ?", cleanIDs).
		Count(&count).Error; err != nil {
		return fmt.Errorf("find jav idols: %w", err)
	}
	if count != int64(len(cleanIDs)) {
		return errors.New("invalid idol_id")
	}

	now := time.Now()
	rows := make([]models.JavIdolMap, 0, len(cleanIDs))
	for _, idolID := range cleanIDs {
		rows = append(rows, models.JavIdolMap{
			JavID:     javID,
			JavIdolID: idolID,
			CreatedAt: now,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return fmt.Errorf("insert jav idol maps: %w", err)
	}
	return nil
}

func replaceJavScrapedTagsTx(tx *gorm.DB, javID int64, tagIDs []int64) error {
	if javID <= 0 {
		return errors.New("jav id cannot be zero")
	}
	cleanTagIDs := uniqueInt64s(tagIDs)
	if len(cleanTagIDs) > 0 {
		var count int64
		if err := tx.Model(&models.JavTag{}).
			Where("id IN ? AND is_user = ?", cleanTagIDs, false).
			Count(&count).Error; err != nil {
			return fmt.Errorf("find scraped jav tags: %w", err)
		}
		if count != int64(len(cleanTagIDs)) {
			return errors.New("invalid scraped_tag_id")
		}
	}
	providers := visibleScrapedJavTagProviders()
	var oldTagIDs []int64
	if err := tx.Model(&models.JavTagMap{}).
		Where("jav_id = ? AND provider IN ?", javID, providers).
		Distinct().
		Pluck("jav_tag_id", &oldTagIDs).Error; err != nil {
		return fmt.Errorf("find scraped jav tag maps: %w", err)
	}
	if err := tx.
		Where("jav_id = ? AND provider IN ?", javID, providers).
		Delete(&models.JavTagMap{}).Error; err != nil {
		return fmt.Errorf("delete scraped jav tag maps: %w", err)
	}

	tags := make([]models.JavTag, 0, len(cleanTagIDs))
	for _, tagID := range cleanTagIDs {
		tags = append(tags, models.JavTag{ID: tagID})
	}
	if err := replaceJavTagsForProviderTx(tx, javID, tags, metadata.ProviderManualScrape); err != nil {
		return err
	}
	for _, tagID := range uniqueInt64s(oldTagIDs) {
		if err := deleteJavTagIfUnusedTx(tx, tagID); err != nil {
			return err
		}
	}
	return nil
}

func setVideoLocationJavIDTx(tx *gorm.DB, locationID, expectedVideoID, javID int64, expectedUpdatedAt time.Time) error {
	if tx == nil {
		return errors.New("tx is nil")
	}
	q := tx.Model(&models.VideoLocation{}).Where("id = ?", locationID)
	if expectedVideoID > 0 {
		q = q.Where("video_id = ?", expectedVideoID).
			Where("jav_id IS NULL OR jav_id = ?", javID)
	} else if !expectedUpdatedAt.IsZero() {
		q = q.Where("updated_at = ?", expectedUpdatedAt)
	}
	res := q.Update("jav_id", javID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 && (expectedVideoID > 0 || !expectedUpdatedAt.IsZero()) {
		ok, err := videoLocationHasJavIDTx(tx, locationID, expectedVideoID, javID)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		return fmt.Errorf("video location %d stale or missing", locationID)
	}
	return nil
}

func videoLocationHasJavIDTx(tx *gorm.DB, locationID, expectedVideoID, javID int64) (bool, error) {
	if tx == nil {
		return false, errors.New("tx is nil")
	}
	var loc models.VideoLocation
	err := tx.Select("id", "video_id", "jav_id").Where("id = ?", locationID).First(&loc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("get video location jav id: %w", err)
	}
	if expectedVideoID > 0 && loc.VideoID != expectedVideoID {
		return false, nil
	}
	return loc.JavID != nil && *loc.JavID == javID, nil
}
