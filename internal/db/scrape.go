package db

import (
	"context"
	"errors"

	"gorm.io/gorm"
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
	Total       int64  `json:"total"`
	Done        int64  `json:"done"`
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
	fields := map[string]any{"last_scan_id": r.ID, "scrape_status": r.Status, "scrape_started": r.Started, "scrape_finished": r.Finished, "scrape_error": r.Error}
	if r.Finished == 0 {
		fields["scrape_total"], fields["scrape_done"] = 0, 0
	}
	return q.UpdateColumns(fields).Error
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
 t.jav_id>0 AND (EXISTS(SELECT 1 FROM jav_scrape_file_task sibling WHERE sibling.jav_id=t.jav_id AND sibling.id<>t.id)
 OR EXISTS(SELECT 1 FROM jav_scrape_file_run sibling WHERE sibling.jav_id=t.jav_id AND sibling.task_id<>t.id)) AS shared,
 ` + scrapeDirectoryAvailable + " AND " + canRetry + ` AS can_retry,
 t.started,t.finished,t.status AS file_status,d.path AS directory_path,
 CASE WHEN t.status='success' THEN j.finished END AS job_finished,
 CASE WHEN t.status='success' THEN coalesce(j.error,'') ELSE t.error END AS error,` + effectiveStatus + ` AS status,
 CASE t.status
 WHEN 'scraping' THEN json_extract(t.steps,'$[#-1].name')
 WHEN 'downloading_cover' THEN 'cover'
 WHEN 'enriching' THEN CASE WHEN json_extract(m.steps,'$[#-1].status')='running' THEN json_extract(m.steps,'$[#-1].name') END
 END AS current`

var scrapeListColumns = scrapeColumns + `,CASE WHEN t.status IN ('downloading_cover','pending_enrichment','enriching','success') THEN coalesce(m.started,j.started) END AS job_started`

const scrapeLocationJoin = "JOIN video_location vl ON vl.id=t.location_id"

// 只为执行中的文件叠加运行进度。已结束的文件继续展示共享影片的有效结果。
const currentFileTasks = `(SELECT f.id,f.location_id,f.directory_id,r.task_id IS NOT NULL AS active,
 coalesce(r.scan_id,f.scan_id) AS scan_id, coalesce(r.sequence,f.sequence) AS sequence,
 coalesce(r.status,f.status) AS status, coalesce(r.started,f.started) AS started,
 coalesce(r.code,f.code) AS code, coalesce(r.jav_id,f.jav_id) AS jav_id,
 CASE WHEN r.task_id IS NULL THEN f.finished ELSE 0 END AS finished,
 CASE WHEN r.task_id IS NULL THEN f.error ELSE '' END AS error,
 CASE WHEN r.task_id IS NULL THEN f.steps ELSE r.steps END AS steps
 FROM jav_scrape_file_task f LEFT JOIN jav_scrape_file_run r ON r.task_id=f.id) t`

func scrapeQuery(conn *gorm.DB) *gorm.DB {
	return conn.Table(currentFileTasks).Joins(`JOIN directory d ON d.id=t.directory_id
		LEFT JOIN jav_scrape_movie_task j ON j.jav_id=t.jav_id
		LEFT JOIN jav_scrape_movie_run m ON t.active AND m.jav_id=t.jav_id`)
}

func (s *Store) ScrapePage(ctx context.Context, dir int64, status, query string, offset int) (ScrapePage, error) {
	p := ScrapePage{Counts: map[string]int64{}, Tasks: []ScrapeListItem{}}
	err := s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := scrapeQuery(tx).Where("COALESCE(d.is_delete, 0) = 0")
		if dir > 0 {
			var d models.Directory
			if err := tx.First(&d, dir).Error; err != nil {
				return err
			}
			// Older scans stored a snapshot of the individual task outcomes.
			if d.ScrapeStatus == "partial" || d.ScrapeStatus == "success" {
				d.ScrapeStatus = "completed"
			}
			p.Scan = &ScrapeScan{
				ID: d.LastScanID, DirectoryID: dir, Status: d.ScrapeStatus, Error: d.ScrapeError,
				Started: d.ScrapeStarted, Finished: d.ScrapeFinished, Total: d.ScrapeTotal, Done: d.ScrapeDone,
			}
			q = q.Where("t.directory_id=?", dir)
			if d.ScrapeStatus == "running" {
				// 入队时批次号在运行记录中，完成后随结果保留在文件任务中。
				q = q.Where("t.scan_id=?", d.LastScanID)
			}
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
		switch {
		case status == "processing":
			q = q.Where("t.active")
		case status == "processed":
			q = q.Where("NOT t.active AND t.status <> 'unprocessed'")
		case status != "":
			q = q.Where(effectiveStatus+"=?", status)
			p.Total = p.Counts[status]
		}
		q = q.Joins(scrapeLocationJoin)
		if query != "" {
			v := "%" + query + "%"
			q = q.Where("vl.relative_path LIKE ? OR t.code LIKE ?", v, v)
		}
		if query != "" || status == "processing" || status == "processed" {
			if err := q.Count(&p.Total).Error; err != nil {
				return err
			}
		}
		return q.Select(scrapeListColumns).Order("t.id").Offset(offset).Limit(50).Scan(&p.Tasks).Error
	})
	return p, err
}

func (s *Store) VideoScrapes(ctx context.Context, id int64) ([]ScrapeListItem, error) {
	rows := []ScrapeListItem{}
	err := scrapeQuery(s.conn.WithContext(ctx)).Joins(scrapeLocationJoin).Select(scrapeListColumns).Where("vl.video_id=? AND t.status<>'unprocessed'", id).Order("t.started DESC,t.id DESC").Scan(&rows).Error
	return rows, err
}

func (s *Store) ScrapeDetail(ctx context.Context, id int64) (ScrapeListItem, error) {
	var detail struct {
		ScrapeListItem
		MovieSteps []models.JavScrapeStep `gorm:"serializer:json;type:text"`
	}
	err := scrapeQuery(s.conn.WithContext(ctx)).Joins(scrapeLocationJoin).
		Select(scrapeColumns+",t.steps,coalesce(m.started,j.started) AS job_started,CASE WHEN m.jav_id IS NULL THEN j.steps ELSE m.steps END AS movie_steps").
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
