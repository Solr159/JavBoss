package db

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"javboss/internal/jav/scrape/metadata"
	"javboss/internal/models"
	"javboss/internal/util"
)

// SQLite cannot upgrade a deferred WAL read snapshot after a concurrent
// progress write. A zero-row UPDATE reserves the writer before the first
// read, so busy_timeout applies without holding a lock over network I/O.
func (s *Store) movieWrite(ctx context.Context, fn func(*gorm.DB) error) error {
	return s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE jav SET code=code WHERE 0").Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

// A scan may race another spelling of the same code or a manual edit.
// Acquire SQLite's write lock before reading, and never refresh an existing row.
func (s *Store) CreateScanJav(ctx context.Context, info *metadata.JavInfo) (*models.Jav, error) {
	var j *models.Jav
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		var err error
		j, err = lockJavByCodeTx(tx, util.NormalizeJavCode(info.Code))
		if err == nil && j == nil {
			j, err = saveJavInfoTx(tx, info)
		}
		return err
	})
	return j, err
}

// Both linking and clearing must respect manual edits made during a lookup.
func (s *Store) scanLocationQuery(ctx context.Context, v *JavScanVideo) *gorm.DB {
	return s.conn.WithContext(ctx).Model(&models.VideoLocation{}).
		Where("id=? AND video_id=? AND coalesce(CAST(updated_at AS TEXT),'')=?", v.LocationID, v.VideoID, v.Revision).
		Where("EXISTS (SELECT 1 FROM video WHERE id=? AND coalesce(jav_scrape_override,'')=?)", v.VideoID, v.JavScrapeOverride).
		Where("jav_id IS ?", v.JavID)
}

func (s *Store) ClearScanLocationLink(ctx context.Context, v *JavScanVideo) error {
	result := s.scanLocationQuery(ctx, v).Update("jav_id", nil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("video location changed during scrape")
	}
	return nil
}

func (s *Store) LinkScanLocation(ctx context.Context, v *JavScanVideo, id int64) error {
	q := s.scanLocationQuery(ctx, v)
	if v.JavID != nil && *v.JavID == id {
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return errors.New("video location changed during scrape")
		}
		return nil
	}
	result := q.Update("jav_id", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		cur, err := s.GetVideoForJavScan(ctx, v.LocationID)
		if err != nil {
			return err
		}
		if cur == nil || cur.VideoID != v.VideoID || cur.JavScrapeOverride != v.JavScrapeOverride || cur.JavID == nil || *cur.JavID != id {
			return errors.New("video location changed during scrape")
		}
	}
	return nil
}

type ScrapeMovie struct {
	JavEnrichmentItem
	HasIdols bool
}

func (s *Store) ScrapeMovie(ctx context.Context, id int64) (ScrapeMovie, error) {
	var m ScrapeMovie
	err := s.conn.WithContext(ctx).Table("jav").Select("id,code,release_unix,studio_id,series_id,no_series,is_uncensored, EXISTS(SELECT 1 FROM jav_idol_map WHERE jav_id=jav.id) AS has_idols").Where("id=?", id).Take(&m).Error
	return m, err
}

type LinkedSeries struct {
	Name, Studio string
}

// LinkScanSeries returns only the series whose missing studio was filled.
func (s *Store) LinkScanSeries(ctx context.Context, id int64) (*LinkedSeries, error) {
	var linked LinkedSeries
	result := s.conn.WithContext(ctx).Raw(`UPDATE jav_series SET studio_id = j.studio_id
FROM jav AS j
WHERE j.id = ? AND j.studio_id IS NOT NULL AND jav_series.studio_id IS NULL
  AND jav_series.id = j.series_id
RETURNING name, (SELECT name FROM jav_studio WHERE id = jav_series.studio_id) AS studio`, id).Scan(&linked)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &linked, nil
}

type ScrapeScan struct {
	ID          int64  `json:"id"`
	DirectoryID int64  `json:"directory_id"`
	Trigger     string `json:"trigger"`
	Status      string `json:"status"`
	Started     int64  `json:"started"`
	Finished    int64  `json:"finished"`
	Error       string `json:"error"`
}

func (s *Store) SaveScan(r ScrapeScan) error {
	if r.DirectoryID == 0 {
		return nil
	}
	q := s.conn.Model(&models.Directory{}).Where("id=?", r.DirectoryID)
	if r.Finished != 0 {
		q = q.Where("last_scan_id=?", r.ID)
	}
	return q.UpdateColumns(map[string]any{"last_scan_id": r.ID, "scrape_status": r.Status, "scrape_started": r.Started, "scrape_finished": r.Finished, "scrape_error": r.Error}).Error
}

func (s *Store) QueueScrape(t *models.JavScrapeFileTask) error {
	return s.conn.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "location_id"}}, UpdateAll: true}, clause.Returning{Columns: []clause.Column{{Name: "id"}}}).Create(t).Error
}

// CheckFileTask rejects stages whose location has been requeued by another batch.
func (s *Store) CheckFileTask(taskID, scanID int64) error {
	var count int64
	if err := s.conn.Model(&models.JavScrapeFileTask{}).
		Where("id = ? AND scan_id = ? AND finished = 0", taskID, scanID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return context.Canceled
	}
	return nil
}

func (s *Store) SaveFileTask(t *models.JavScrapeFileTask) error {
	// Another scan may have claimed the same location while a retry was running.
	q := s.conn.Model(t).Where("scan_id=?", t.ScanID).Select("*").Omit("Location").Updates(t)
	if q.Error == nil && q.RowsAffected == 0 {
		return context.Canceled
	}
	return q.Error
}

func (s *Store) SaveMovieTask(j *models.JavScrapeMovieTask) error {
	return s.conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(j).Error
}

var ErrScrapeBusy = errors.New("scrape task is active")

const scrapeDirectoryAvailable = "COALESCE(d.is_delete,0)=0 AND COALESCE(d.missing,0)=0"

func (s *Store) ClaimScrape(ctx context.Context, id int64) (models.JavScrapeFileTask, error) {
	var file models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		var dir models.Directory
		if err := tx.Table("directory d").Select("d.id").Joins("JOIN jav_scrape_file_task t ON t.directory_id=d.id").
			Where("t.id=?", id).Where(scrapeDirectoryAvailable).Take(&dir).Error; err != nil {
			return err
		}
		return claimScrape(tx, id, &file)
	})
	return file, err
}

// 展示与原子认领共用条件，独立于详情是否展示共享影片进度。
func canRetrySQL(file string) string {
	return file + ".finished>0 AND NOT EXISTS (SELECT 1 FROM jav_scrape_movie_task busy WHERE busy.jav_id=" + file + ".jav_id AND busy.status IN ('running','pending'))"
}

func retryUpdates() map[string]any {
	return map[string]any{
		"status": models.ScrapePendingScrape, "finished": 0, "started": 0, "steps": nil,
		"error": "", "jav_id": 0, "code": "",
	}
}

// ClaimScanRetries 按列表的最终状态一次认领整个目录最近一次扫描的异常任务。
// 先取得写锁，保证检查、认领和读取文件身份使用同一批记录。
func (s *Store) ClaimScanRetries(ctx context.Context, scanID int64) ([]models.JavScrapeFileTask, error) {
	var files []models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		var dir models.Directory
		if err := tx.Table("directory d").Where("d.last_scan_id=?", scanID).Where(scrapeDirectoryAvailable).Take(&dir).Error; err != nil {
			return err
		}
		var active int64
		if err := tx.Model(&models.JavScrapeFileTask{}).Where("directory_id=? AND scan_id=?", dir.ID, scanID).Where("finished=0").Count(&active).Error; err != nil {
			return err
		}
		if dir.ScrapeStatus == "running" || active > 0 {
			return ErrScrapeBusy
		}
		ids := scrapeQuery(tx).Select("t.id").Where("t.directory_id=? AND t.scan_id=?", dir.ID, scanID).
			Where(effectiveStatus + " IN ('partial','failed')").Where(canRetrySQL("t"))
		result := tx.Model(&models.JavScrapeFileTask{}).Where("id IN (?)", ids).Updates(retryUpdates())
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		// 认领前没有未结束的任务，当前批次的待执行项就是本次重试的全部文件。
		return tx.Table("jav_scrape_file_task t").Select("t.*,vl.video_id").Joins(scrapeLocationJoin).
			Where("t.directory_id=? AND t.scan_id=? AND t.finished=0", dir.ID, scanID).
			Order("t.sequence,t.id").Scan(&files).Error
	})
	return files, err
}

func claimScrape(tx *gorm.DB, id int64, file *models.JavScrapeFileTask) error {
	q := tx.Model(&models.JavScrapeFileTask{}).
		Where("id=?", id).
		Where(canRetrySQL("jav_scrape_file_task")).
		Updates(retryUpdates())
	if q.Error != nil {
		return q.Error
	}
	if err := tx.Table("jav_scrape_file_task t").Select("t.*, vl.video_id").
		Joins(scrapeLocationJoin).
		Where("t.id=?", id).Take(file).Error; err != nil {
		return err
	}
	if q.RowsAffected == 0 {
		return ErrScrapeBusy
	}
	return nil
}

// ClaimVideoScrape claims the selected file without changing its scrape settings.
// Retries retain their directory scan and sequence. First-time tasks stand alone.
func (s *Store) ClaimVideoScrape(ctx context.Context, videoID, locationID, scanID int64) (models.JavScrapeFileTask, error) {
	var file models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		location, err := NewStore(tx).GetActiveVideoLocation(ctx, videoID, locationID)
		if err != nil {
			return err
		}
		if location == nil || location.DirectoryRef.Missing {
			return gorm.ErrRecordNotFound
		}
		var taskID int64
		if err := tx.Model(&models.JavScrapeFileTask{}).Where("location_id = ?", locationID).Pluck("id", &taskID).Error; err != nil {
			return err
		}
		if taskID != 0 {
			return claimScrape(tx, taskID, &file)
		}
		file = models.JavScrapeFileTask{
			LocationID: locationID, VideoID: videoID, DirectoryID: location.DirectoryID,
			ScanID: scanID, Sequence: 1, Status: models.ScrapePendingScrape,
		}
		return tx.Create(&file).Error
	})
	return file, err
}

func (s *Store) RecoverScrapes(ctx context.Context) error {
	return s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		end := time.Now().UnixMilli()
		for _, table := range []string{"jav_scrape_file_task", "jav_scrape_movie_task"} {
			if err := tx.Table(table).Where("finished=0").Updates(map[string]any{"status": "canceled", "finished": end,
				"steps": gorm.Expr(`CASE WHEN json_extract(steps,'$[#-1].status')='running' THEN json_set(steps,'$[#-1].status','canceled','$[#-1].finished',?) ELSE steps END`, end)}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&models.Directory{}).Where("scrape_status='running'").UpdateColumns(map[string]any{"scrape_status": "canceled", "scrape_finished": end}).Error
	})
}

type ScrapePage struct {
	Scan   *ScrapeScan      `json:"scan,omitempty"`
	Counts map[string]int64 `json:"counts"`
	Total  int64            `json:"total"`
	Tasks  []ScrapeListItem `json:"tasks"`
}

type ScrapeListItem struct {
	models.JavScrapeFileTask
	Filename      string `json:"filename"` // Current path relative to the scan directory.
	Current       string `json:"current"`
	DirectoryPath string `json:"directory_path"`
	JobStarted    int64  `json:"job_started"`
	JobFinished   int64  `json:"job_finished"`
	Shared        bool   `json:"shared"`
	CanRetry      bool   `json:"can_retry"`
	FileStatus    string `json:"file_status"`
	FileStepCount int    `json:"file_step_count"`
}

// file_status 保留文件的精确阶段，列表和筛选统一将三个执行阶段归为 running。
// 已处理的文件只共享影片的最终结果，其他文件的调度不改变它的阶段。
const effectiveStatus = `CASE
 WHEN t.status IN ('scraping','downloading_cover','enriching') THEN 'running'
 WHEN t.status='success' THEN coalesce(j.status,t.status)
 ELSE t.status END`

var scrapeColumns = `t.id,t.location_id,t.directory_id,t.scan_id,t.sequence,vl.video_id,vl.relative_path AS filename,t.code,t.jav_id,
 t.jav_id>0 AND EXISTS(SELECT 1 FROM jav_scrape_file_task sibling WHERE sibling.jav_id=t.jav_id AND sibling.id<>t.id) AS shared,
 ` + scrapeDirectoryAvailable + " AND " + canRetrySQL("t") + ` AS can_retry,
 t.started,t.finished,t.status AS file_status,d.path AS directory_path,
 CASE WHEN t.status='success' THEN j.finished END AS job_finished,
 CASE WHEN t.status='success' THEN coalesce(j.error,'') ELSE t.error END AS error,` + effectiveStatus + ` AS status,
 CASE t.status
 WHEN 'scraping' THEN json_extract(t.steps,'$[#-1].name')
 WHEN 'downloading_cover' THEN 'cover'
 WHEN 'enriching' THEN CASE WHEN json_extract(j.steps,'$[#-1].status')='running' THEN json_extract(j.steps,'$[#-1].name') END
 END AS current`

var scrapeListColumns = scrapeColumns + `,CASE WHEN t.status IN ('downloading_cover','pending_enrichment','enriching','success') THEN j.started END AS job_started`

const scrapeLocationJoin = "JOIN video_location vl ON vl.id=t.location_id"

func scrapeQuery(conn *gorm.DB) *gorm.DB {
	return conn.Table("jav_scrape_file_task t").Joins(`JOIN directory d ON d.id=t.directory_id
		LEFT JOIN jav_scrape_movie_task j ON j.jav_id=t.jav_id AND
			(t.status<>'success' OR j.status NOT IN ('pending','running'))`)
}

func (s *Store) ScrapePage(ctx context.Context, dir int64, status, query string, offset int) (ScrapePage, error) {
	p := ScrapePage{Counts: map[string]int64{}, Tasks: []ScrapeListItem{}}
	err := s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := scrapeQuery(tx).Where("t.scan_id=d.last_scan_id AND COALESCE(d.is_delete, 0) = 0")
		if dir > 0 {
			var d models.Directory
			if err := tx.First(&d, dir).Error; err != nil {
				return err
			}
			// Older scans stored a snapshot of the individual task outcomes.
			if d.ScrapeStatus == "partial" || d.ScrapeStatus == "success" {
				d.ScrapeStatus = "completed"
			}
			p.Scan = &ScrapeScan{ID: d.LastScanID, DirectoryID: dir, Started: d.ScrapeStarted, Finished: d.ScrapeFinished, Status: d.ScrapeStatus, Error: d.ScrapeError}
			q = q.Where("t.directory_id=?", dir)
		}
		q = q.Session(&gorm.Session{})
		var counts []struct {
			Status string
			N      int64
		}
		if err := q.Select(effectiveStatus + " AS status,count(*) AS n").Group(effectiveStatus).Scan(&counts).Error; err != nil {
			return err
		}
		for _, c := range counts {
			p.Counts[c.Status] = c.N
			p.Total += c.N
		}
		if status != "" {
			q = q.Where(effectiveStatus+"=?", status)
			p.Total = p.Counts[status]
		}
		q = q.Joins(scrapeLocationJoin)
		if query != "" {
			v := "%" + query + "%"
			q = q.Where("vl.relative_path LIKE ? OR t.code LIKE ?", v, v)
			if err := q.Count(&p.Total).Error; err != nil {
				return err
			}
		}
		return q.Select(scrapeListColumns).Order("t.sequence,t.id").Offset(offset).Limit(50).Scan(&p.Tasks).Error
	})
	return p, err
}

func (s *Store) VideoScrapes(ctx context.Context, id int64) ([]ScrapeListItem, error) {
	rows := []ScrapeListItem{}
	err := scrapeQuery(s.conn.WithContext(ctx)).Joins(scrapeLocationJoin).Select(scrapeListColumns).Where("vl.video_id=?", id).Order("t.started DESC,t.id DESC").Scan(&rows).Error
	return rows, err
}

func (s *Store) ScrapeDetail(ctx context.Context, id int64) (ScrapeListItem, error) {
	var detail struct {
		ScrapeListItem
		MovieSteps []models.JavScrapeStep `gorm:"serializer:json;type:text"`
	}
	err := scrapeQuery(s.conn.WithContext(ctx)).Joins(scrapeLocationJoin).
		Select(scrapeColumns+",t.steps,j.started AS job_started,j.steps AS movie_steps").
		Where("t.id=?", id).Take(&detail).Error
	if err != nil {
		return ScrapeListItem{}, err
	}
	detail.FileStepCount = len(detail.Steps)
	stage := detail.MovieStage()
	if stage == "" {
		// 旧记录没有 movie_stage，只能从仍可确定的文件状态推断。
		switch detail.FileStatus {
		case models.ScrapeDownloadingCover, models.ScrapePendingEnrichment:
			stage = models.MovieStageCover
		case models.ScrapeEnriching, "success":
			stage = models.MovieStageEnrichment
		}
	}
	switch stage {
	case models.MovieStageCover:
		if len(detail.MovieSteps) > 0 && detail.MovieSteps[0].Name == "cover" {
			detail.Steps = append(detail.Steps, detail.MovieSteps[0])
		}
	case models.MovieStageEnrichment:
		detail.Steps = append(detail.Steps, detail.MovieSteps...)
	default:
		detail.JobStarted = 0
	}
	return detail.ScrapeListItem, nil
}

func (s *Store) MovieTask(ctx context.Context, id int64) (models.JavScrapeMovieTask, error) {
	var job models.JavScrapeMovieTask
	err := s.conn.WithContext(ctx).Where("jav_id=?", id).First(&job).Error
	return job, err
}
