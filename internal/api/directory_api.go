package api

import (
	"context"
	"errors"
	"javboss/internal/common/logging"
	dbpkg "javboss/internal/db"
	"javboss/internal/directory"
	"javboss/internal/models"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const maxDirectoryAutoScanIntervalMinutes = 525600

// listDirectories reports current-scan counts while scanning, otherwise directory totals.
func listDirectories(c *gin.Context) {
	dirs, err := dbpkg.Default().ListDirectories(c.Request.Context())
	if err != nil {
		logging.Error("list directories error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载目录列表失败", "Failed to load directories")
		return
	}
	type directoryResponse struct {
		models.Directory
		IsScanning       bool   `json:"is_scanning"`
		WorkStatus       string `json:"work_status"`
		ScannedFileCount int64  `json:"scanned_file_count"` // Current scan only; zero when idle.
		ScanElapsedMS    int64  `json:"scan_elapsed_ms"`    // Includes file scanning and JAV linking; zero when idle.
	}
	response := make([]directoryResponse, len(dirs))
	for i := range dirs {
		workStatus, progress := directory.DirectoryWorkSnapshot(dirs[i].ID)
		if progress != nil {
			dirs[i].ScannedVideoCount = progress.ScannedVideoCount
			dirs[i].ScrapedVideoCount = progress.ScrapedVideoCount
		}
		response[i] = directoryResponse{
			Directory:  dirs[i],
			IsScanning: workStatus == directory.DirectoryWorkScanning || workStatus == directory.DirectoryWorkStopping,
			WorkStatus: workStatus,
		}
		if progress != nil {
			response[i].ScannedFileCount = progress.ScannedFileCount
			response[i].ScanElapsedMS = progress.ElapsedMS
		}
	}
	c.JSON(http.StatusOK, response)
}

func createDirectory(c *gin.Context) {
	var req struct {
		Path                    string `json:"path"`
		CloudScanMode           bool   `json:"cloud_scan_mode"`
		AutoScanEnabled         *bool  `json:"auto_scan_enabled"`
		AutoScanIntervalMinutes *int   `json:"auto_scan_interval_minutes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "添加目录请求无效", "Invalid add-directory request")
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		respondLocalizedError(c, http.StatusBadRequest, "目录路径不能为空", "Directory path is required")
		return
	}

	if req.AutoScanIntervalMinutes != nil && (*req.AutoScanIntervalMinutes < 1 || *req.AutoScanIntervalMinutes > maxDirectoryAutoScanIntervalMinutes) {
		respondLocalizedError(c, http.StatusBadRequest, "自动扫描周期必须是 1 到 525600 之间的整数分钟", "The automatic scan interval must be a whole number between 1 and 525600 minutes")
		return
	}

	dir, err := dbpkg.Default().CreateDirectoryWithScanSettings(c.Request.Context(), req.Path, req.CloudScanMode, req.AutoScanEnabled, req.AutoScanIntervalMinutes)
	if err != nil {
		logging.Error("create directory error: %v", err)
		respondLocalizedError(c, http.StatusBadRequest, "添加目录失败，请检查路径是否有效或已存在", "Failed to add directory; check whether the path is valid or already exists")
		return
	}
	ctx := directory.Context()
	go func(created models.Directory) {
		if _, err := directory.ScanDirectory(ctx, created); err != nil {
			if errors.Is(err, directory.ErrDirectoryScanInProgress) || errors.Is(err, context.Canceled) {
				return
			}
			logging.Error("scan after create failed id=%d path=%s err=%v", created.ID, created.Path, err)
		}
	}(*dir)
	c.JSON(http.StatusCreated, dir)
}

func updateDirectory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "目录 ID 无效", "Invalid directory ID")
		return
	}

	var req struct {
		Path                    *string `json:"path"`
		IsDelete                *bool   `json:"is_delete"`
		Enabled                 *bool   `json:"enabled"`
		AutoScanEnabled         *bool   `json:"auto_scan_enabled"`
		AutoScanIntervalMinutes *int    `json:"auto_scan_interval_minutes"`
		CloudScanMode           *bool   `json:"cloud_scan_mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "修改目录请求无效", "Invalid directory update request")
		return
	}
	if req.Path != nil && strings.TrimSpace(*req.Path) == "" {
		respondLocalizedError(c, http.StatusBadRequest, "目录路径不能为空", "Directory path is required")
		return
	}
	if req.AutoScanIntervalMinutes != nil &&
		(*req.AutoScanIntervalMinutes < 1 || *req.AutoScanIntervalMinutes > maxDirectoryAutoScanIntervalMinutes) {
		respondLocalizedError(c, http.StatusBadRequest, "自动扫描周期必须在 1 到 525600 分钟之间", "The automatic scan interval must be between 1 and 525600 minutes")
		return
	}

	var releaseScanReservation func()
	if req.Path != nil || req.IsDelete != nil {
		reserveCtx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		release, err := directory.CancelAndReserveDirectoryScan(reserveCtx, id)
		cancel()
		if err != nil {
			logging.Error("cancel directory scan before update failed id=%d err=%v", id, err)
			respondLocalizedError(c, http.StatusConflict, "目录扫描正在停止，请稍后重试", "The directory scan is stopping; please try again shortly")
			return
		}
		releaseScanReservation = release
		defer func() {
			if releaseScanReservation != nil {
				releaseScanReservation()
			}
		}()
	}

	var dir *models.Directory
	if req.Path != nil || req.IsDelete != nil || req.Enabled != nil {
		dir, err = dbpkg.Default().UpdateDirectory(c.Request.Context(), id, req.Path, req.IsDelete, req.Enabled)
	} else {
		dir, err = dbpkg.Default().GetDirectory(c.Request.Context(), id)
	}
	if err != nil {
		logging.Error("update directory error: %v", err)
		respondLocalizedError(c, http.StatusBadRequest, "修改目录失败，请检查路径是否有效或已存在", "Failed to update directory; check whether the path is valid or already exists")
		return
	}
	if dir == nil {
		respondLocalizedError(c, http.StatusNotFound, "目录不存在", "Directory does not exist")
		return
	}
	if req.AutoScanEnabled != nil || req.AutoScanIntervalMinutes != nil || req.CloudScanMode != nil {
		dir, err = dbpkg.Default().UpdateDirectoryScanSettings(
			c.Request.Context(),
			id,
			req.AutoScanEnabled,
			req.AutoScanIntervalMinutes,
			req.CloudScanMode,
		)
		if err != nil {
			logging.Error("update directory scan settings error: %v", err)
			respondLocalizedError(c, http.StatusBadRequest, "修改目录扫描设置失败", "Failed to update directory scan settings")
			return
		}
		if dir == nil {
			respondLocalizedError(c, http.StatusNotFound, "目录不存在", "Directory does not exist")
			return
		}
	}
	if releaseScanReservation != nil {
		releaseScanReservation()
		releaseScanReservation = nil
	}
	shouldScan := req.Path != nil || (req.IsDelete != nil && !*req.IsDelete)
	go func(updated models.Directory, scan bool) {
		if updated.IsDelete || !scan {
			return
		}
		ctx := directory.Context()
		if _, err := directory.ScanDirectory(ctx, updated); err != nil {
			if errors.Is(err, directory.ErrDirectoryScanInProgress) || errors.Is(err, context.Canceled) {
				return
			}
			logging.Error("scan after update failed id=%d path=%s err=%v", updated.ID, updated.Path, err)
		}
	}(*dir, shouldScan)
	c.JSON(http.StatusOK, dir)
}

// POST /directories/:id/scan/stop requests cancellation of the current scan.
// It preserves queued screenshots and periodic scan settings. Poll GET /directories
// until work_status leaves "stopping"; repeating the request is safe.
func stopDirectoryScan(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "目录 ID 无效", "Invalid directory ID")
		return
	}
	dir, err := dbpkg.Default().GetDirectory(c.Request.Context(), id)
	if err != nil {
		logging.Error("get directory for stop scan failed id=%d err=%v", id, err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取目录失败", "Failed to load directory")
		return
	}
	if dir == nil || dir.IsDelete {
		respondLocalizedError(c, http.StatusNotFound, "目录不存在", "Directory does not exist")
		return
	}
	status := http.StatusOK
	if directory.StopDirectoryScan(*dir) {
		status = http.StatusAccepted
	}
	c.JSON(status, gin.H{"work_status": directory.DirectoryWorkStatus(id)})
}

func scanDirectory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "目录 ID 无效", "Invalid directory ID")
		return
	}

	dir, err := dbpkg.Default().GetDirectory(c.Request.Context(), id)
	if err != nil {
		logging.Error("get directory for manual scan failed id=%d err=%v", id, err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取目录失败", "Failed to load directory")
		return
	}
	if dir == nil || dir.IsDelete {
		respondLocalizedError(c, http.StatusNotFound, "目录不存在", "Directory does not exist")
		return
	}
	if directory.DirectoryWorkStatus(id) != directory.DirectoryWorkIdle {
		respondLocalizedError(c, http.StatusConflict, "目录正在执行其他任务，请稍后重试", "The directory is busy; please try again later")
		return
	}
	if err := directory.StartManualDirectoryScan(*dir); err != nil {
		if errors.Is(err, directory.ErrDirectoryScanInProgress) {
			respondLocalizedError(c, http.StatusConflict, "目录正在执行其他任务，请稍后重试", "The directory is busy; please try again later")
			return
		}
		logging.Error("start manual directory scan failed id=%d err=%v", id, err)
		respondLocalizedError(c, http.StatusInternalServerError, "启动目录扫描失败", "Failed to start the directory scan")
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"work_status": directory.DirectoryWorkScanning})
}

// POST /directories/:id/process accepts mode, layout, overwrite_nfo, target_folder and export_fanart.
// target_folder is a folder name inside the selected directory and defaults to JAV.
// overwrite_nfo defaults to false and only applies when generating same-name NFO files.
// NFO and cropped <video>-poster.jpg are generated by default.
// export_fanart defaults to false and additionally exports the full cover as <video>-fanart.<ext>.
func processDirectory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "目录 ID 无效", "Invalid directory ID")
		return
	}

	var req struct {
		Mode         string `json:"mode"`
		Layout       string `json:"layout"`
		OverwriteNFO bool   `json:"overwrite_nfo"`
		TargetFolder string `json:"target_folder"`
		ExportFanart bool   `json:"export_fanart"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "目录处理请求无效", "Invalid directory processing request")
		return
	}

	dir, err := dbpkg.Default().GetDirectory(c.Request.Context(), id)
	if err != nil {
		logging.Error("get directory for processing failed id=%d err=%v", id, err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取目录失败", "Failed to load directory")
		return
	}
	if dir == nil || dir.IsDelete {
		respondLocalizedError(c, http.StatusNotFound, "目录不存在", "Directory does not exist")
		return
	}
	if dir.Missing {
		respondLocalizedError(c, http.StatusConflict, "目录当前不可用", "The directory is currently unavailable")
		return
	}

	startCtx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := directory.StartDirectoryProcessing(startCtx, *dir, req.Mode, req.Layout, req.OverwriteNFO, req.TargetFolder, req.ExportFanart); err != nil {
		switch {
		case errors.Is(err, directory.ErrInvalidDirectoryProcessMode):
			respondLocalizedError(c, http.StatusBadRequest, "目录处理模式无效", "Invalid directory processing mode")
		case errors.Is(err, directory.ErrInvalidDirectoryProcessLayout):
			respondLocalizedError(c, http.StatusBadRequest, "目录整理方式无效", "Invalid directory organization layout")
		case errors.Is(err, directory.ErrInvalidDirectoryTargetFolder):
			respondLocalizedError(c, http.StatusBadRequest, "目标文件夹名称无效，请填写所选目录下的文件夹名", "Invalid target folder name; enter a folder name inside the selected directory")
		case errors.Is(err, directory.ErrDirectoryWorkInProgress),
			errors.Is(err, directory.ErrDirectoryScanInProgress),
			errors.Is(err, context.DeadlineExceeded):
			respondLocalizedError(c, http.StatusConflict, "目录正在执行其他任务，请稍后重试", "The directory is busy; please try again later")
		default:
			logging.Error("start directory processing failed id=%d mode=%s err=%v", id, req.Mode, err)
			respondLocalizedError(c, http.StatusInternalServerError, "启动目录处理失败", "Failed to start directory processing")
		}
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"work_status": directory.DirectoryWorkStatus(id)})
}
