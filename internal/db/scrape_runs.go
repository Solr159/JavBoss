package db

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"javboss/internal/models"
)

func fileRun(file *models.JavScrapeFileTask) models.JavScrapeFileRun {
	return models.JavScrapeFileRun{
		TaskID: file.ID, ScanID: file.ScanID, Code: file.Code,
		JavID: file.JavID, Status: file.Status, Started: file.Started, Steps: file.Steps,
	}
}

// QueueScrape 目录扫描可以接管先前的重试，不能改写上次已完成的结果。
func (s *Store) QueueScrape(ctx context.Context, file *models.JavScrapeFileTask) error {
	return s.movieWrite(ctx, func(tx *gorm.DB) error {
		var task models.JavScrapeFileTask
		if err := tx.Table("jav_scrape_file_task t").Select("t.id").Joins(scrapeLocationJoin).
			Where("t.location_id=? AND t.directory_id=? AND vl.video_id=?", file.LocationID, file.DirectoryID, file.VideoID).
			Take(&task).Error; err != nil {
			return err
		}
		file.ID = task.ID
		run := fileRun(file)
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&run).Error; err != nil {
			return err
		}
		return incrementScanCounter(tx, file, "scrape_total")
	})
}

func incrementScanCounter(tx *gorm.DB, file *models.JavScrapeFileTask, column string) error {
	return tx.Model(&models.Directory{}).
		Where("id=? AND last_scan_id=? AND scrape_status='running'", file.DirectoryID, file.ScanID).
		UpdateColumn(column, gorm.Expr(column+"+1")).Error
}

func (s *Store) CheckFileTask(taskID, scanID int64) error {
	var count int64
	if err := s.conn.Model(&models.JavScrapeFileRun{}).Where("task_id=? AND scan_id=?", taskID, scanID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return context.Canceled
	}
	return nil
}

// 文件运行权由任务 ID 和批次 ID 共同确定。删除进度与发布结果必须原子完成。
func (s *Store) SaveFileTask(file *models.JavScrapeFileTask) error {
	run := fileRun(file)
	if file.Finished == 0 {
		update := s.conn.Model(&run).Where("scan_id=?", file.ScanID).
			Select("code", "jav_id", "status", "started", "steps").Updates(&run)
		if update.Error == nil && update.RowsAffected == 0 {
			return context.Canceled
		}
		return update.Error
	}
	return s.conn.Transaction(func(tx *gorm.DB) error {
		remove := tx.Where("task_id=? AND scan_id=?", file.ID, file.ScanID).Delete(&models.JavScrapeFileRun{})
		if remove.Error != nil {
			return remove.Error
		}
		if remove.RowsAffected == 0 {
			return context.Canceled
		}
		if file.Status == "canceled" {
			return nil
		}
		if err := tx.Model(file).Select("*").Omit("Location").Updates(file).Error; err != nil {
			return err
		}
		return incrementScanCounter(tx, file, "scrape_done")
	})
}

// 影片锁覆盖整个执行期。历史结果始终可读，只有正常结束才替换。
func (s *Store) SaveMovieTask(job *models.JavScrapeMovieTask) error {
	if job.Status == "running" || job.Status == "pending" {
		run := models.JavScrapeMovieRun{JavID: job.JavID, Started: job.Started, Steps: job.Steps}
		return s.conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(&run).Error
	}
	return s.conn.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.JavScrapeMovieRun{}, job.JavID).Error; err != nil {
			return err
		}
		if job.Status == "canceled" {
			return nil
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(job).Error
	})
}

func (s *Store) RecoverScrapes(ctx context.Context) error {
	return s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM jav_scrape_file_run").Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM jav_scrape_movie_run").Error; err != nil {
			return err
		}
		return tx.Model(&models.Directory{}).Where("scrape_status='running'").
			UpdateColumns(map[string]any{"scrape_status": "canceled", "scrape_finished": time.Now().UnixMilli()}).Error
	})
}

var ErrScrapeBusy = errors.New("scrape task is active")

const scrapeDirectoryAvailable = "COALESCE(d.is_delete,0)=0 AND COALESCE(d.missing,0)=0"

// 重试会更换批次号，本轮已完成的文件要等目录扫描结束后才能重试。
const canRetry = `NOT t.active
 AND (d.scrape_status IS NOT 'running' OR t.scan_id IS NOT d.last_scan_id)
 AND NOT EXISTS (SELECT 1 FROM jav_scrape_movie_run busy WHERE busy.jav_id=t.jav_id)`
const retryFileColumns = "t.id,t.location_id,t.directory_id,vl.video_id," + canRetry + " AS can_retry"

type retryCandidate struct {
	ID, LocationID, DirectoryID, VideoID int64
	CanRetry                             bool
}

func (s *Store) ClaimScrape(ctx context.Context, id, runID int64) (models.JavScrapeFileTask, error) {
	var file models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		return claimScrape(tx, runID, &file, "t.id=?", id)
	})
	return file, err
}

func (s *Store) ClaimVideoScrape(ctx context.Context, videoID, locationID, runID int64) (models.JavScrapeFileTask, error) {
	var file models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		return claimScrape(tx, runID, &file, "vl.video_id=? AND t.location_id=? AND d.enabled=1", videoID, locationID)
	})
	return file, err
}

func claimScrape(tx *gorm.DB, runID int64, file *models.JavScrapeFileTask, condition string, args ...any) error {
	var row retryCandidate
	if err := scrapeQuery(tx).Joins(scrapeLocationJoin).Where(scrapeDirectoryAvailable).
		Where(condition, args...).Select(retryFileColumns).Take(&row).Error; err != nil {
		return err
	}
	if !row.CanRetry {
		return ErrScrapeBusy
	}
	*file = row.retryFile(runID)
	run := fileRun(file)
	return tx.Create(&run).Error
}

func (row retryCandidate) retryFile(runID int64) models.JavScrapeFileTask {
	return models.JavScrapeFileTask{
		ID: row.ID, LocationID: row.LocationID, DirectoryID: row.DirectoryID, VideoID: row.VideoID,
		ScanID: runID, Status: models.ScrapePendingScrape,
	}
}

// ClaimDirectoryRetries 在同一写事务内检查目录并一次认领所有页的异常任务。
func (s *Store) ClaimDirectoryRetries(ctx context.Context, directoryID, runID int64) ([]models.JavScrapeFileTask, error) {
	var files []models.JavScrapeFileTask
	err := s.movieWrite(ctx, func(tx *gorm.DB) error {
		var dir models.Directory
		if err := tx.Table("directory d").Where("d.id=?", directoryID).Where(scrapeDirectoryAvailable).Take(&dir).Error; err != nil {
			return err
		}
		var active int64
		if err := tx.Table("jav_scrape_file_run r").Joins("JOIN jav_scrape_file_task f ON f.id=r.task_id").
			Where("f.directory_id=?", directoryID).Count(&active).Error; err != nil {
			return err
		}
		if dir.ScrapeStatus == "running" || active > 0 {
			return ErrScrapeBusy
		}
		var candidates []retryCandidate
		if err := scrapeQuery(tx).Joins(scrapeLocationJoin).Select(retryFileColumns).
			Where("t.directory_id=?", directoryID).Where(effectiveStatus + " IN ('partial','failed')").
			Order("t.id").Scan(&candidates).Error; err != nil {
			return err
		}
		// 其他目录也可能占用共享影片，不能静默漏掉这些异常任务。
		for _, row := range candidates {
			if !row.CanRetry {
				return ErrScrapeBusy
			}
		}
		files = make([]models.JavScrapeFileTask, len(candidates))
		runs := make([]models.JavScrapeFileRun, len(candidates))
		for index, row := range candidates {
			files[index] = row.retryFile(runID)
			runs[index] = fileRun(&files[index])
		}
		if len(runs) == 0 {
			return nil
		}
		return tx.CreateInBatches(&runs, 100).Error
	})
	return files, err
}
