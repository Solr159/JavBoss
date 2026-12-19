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

func (s *Store) ClaimScrape(ctx context.Context, id int64) (models.JavScrapeFileTask, error) {
	var t models.JavScrapeFileTask
	err := s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return claimScrape(tx, id, &t)
	})
	return t, err
}

func claimScrape(tx *gorm.DB, id int64, file *models.JavScrapeFileTask) error {
	q := tx.Model(&models.JavScrapeFileTask{}).
		Where("id=? AND finished>0", id).
		Where("NOT EXISTS (SELECT 1 FROM jav_scrape_movie_task j WHERE j.jav_id=jav_scrape_file_task.jav_id AND j.status IN ('running','pending'))").
		Updates(map[string]any{
			"status": "pending", "finished": 0, "started": 0, "steps": nil,
			"error": "", "jav_id": 0, "code": "",
		})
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
			ScanID: scanID, Sequence: 1, Status: "pending",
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
	FileStatus    string `json:"file_status"`
	FileStepCount int    `json:"file_step_count"`
}

// Never copy the movie outcome into the file status. Every reader sees retries
// through this join, including tasks outside the directory's latest scan.
const effectiveStatus = `CASE
 WHEN t.status='pending' THEN CASE WHEN t.jav_id>0 THEN 'pending_enrichment' ELSE 'pending_scrape' END
 WHEN t.status IN ('running','success') AND j.status='pending' THEN 'pending_enrichment'
 WHEN t.status='success' THEN coalesce(j.status,t.status)
 ELSE t.status END`
const scrapeColumns = `t.id,t.location_id,t.directory_id,t.scan_id,t.sequence,vl.video_id,vl.relative_path AS filename,t.code,t.jav_id,
 t.jav_id>0 AND EXISTS(SELECT 1 FROM jav_scrape_file_task sibling WHERE sibling.jav_id=t.jav_id AND sibling.id<>t.id) AS shared,
 t.started,t.finished,t.status AS file_status,d.path AS directory_path,j.started AS job_started,j.finished AS job_finished,
 CASE WHEN t.status='success' THEN coalesce(j.error,'') ELSE t.error END AS error,` + effectiveStatus + ` AS status,
 CASE WHEN j.status='running' AND t.status IN ('running','success') THEN json_extract(j.steps,'$[#-1].name')
 WHEN t.status='running' AND j.status IS NOT 'pending' THEN json_extract(t.steps,'$[#-1].name') END AS current`

const scrapeLocationJoin = "JOIN video_location vl ON vl.id=t.location_id"

func scrapeQuery(conn *gorm.DB) *gorm.DB {
	return conn.Table("jav_scrape_file_task t").Joins("JOIN directory d ON d.id=t.directory_id LEFT JOIN jav_scrape_movie_task j ON j.jav_id=t.jav_id AND t.status<>'pending'")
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
		return q.Select(scrapeColumns).Order("t.sequence,t.id").Offset(offset).Limit(50).Scan(&p.Tasks).Error
	})
	return p, err
}

func (s *Store) VideoScrapes(ctx context.Context, id int64) ([]ScrapeListItem, error) {
	rows := []ScrapeListItem{}
	err := scrapeQuery(s.conn.WithContext(ctx)).Joins(scrapeLocationJoin).Select(scrapeColumns).Where("vl.video_id=?", id).Order("t.started DESC,t.id DESC").Scan(&rows).Error
	return rows, err
}

func (s *Store) ScrapeDetail(ctx context.Context, id int64) (ScrapeListItem, error) {
	var d ScrapeListItem
	err := s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := scrapeQuery(tx).Joins(scrapeLocationJoin).Select(scrapeColumns+",t.steps").Where("t.id=?", id).Take(&d).Error; err != nil {
			return err
		}
		d.FileStepCount = len(d.Steps)
		if d.JavID == 0 || d.FileStatus == "pending" {
			return nil
		}
		var j models.JavScrapeMovieTask
		if err := tx.Where("jav_id=?", d.JavID).Find(&j).Error; err != nil {
			return err
		}
		d.Steps = append(d.Steps, j.Steps...)
		return nil
	})
	return d, err
}

func (s *Store) ScrapeLibrary(ctx context.Context) ([]models.JavScrapeFileTask, error) {
	var rows []models.JavScrapeFileTask
	q := s.conn.WithContext(ctx).Table("jav").Where("trim(code)<>''")
	err := q.Select("id AS jav_id, code").Order("id").Scan(&rows).Error
	return rows, err
}

func (s *Store) MovieTask(ctx context.Context, id int64) (models.JavScrapeMovieTask, error) {
	var job models.JavScrapeMovieTask
	err := s.conn.WithContext(ctx).Where("jav_id=?", id).First(&job).Error
	return job, err
}
