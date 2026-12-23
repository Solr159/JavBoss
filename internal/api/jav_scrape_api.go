package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"javboss/internal/db"
	"javboss/internal/directory"
	"javboss/internal/jav/task"
)

func scrapeRoutes(r gin.IRoutes) {
	r.POST("/videos/:id/scrape", scrapeVideo)
	r.GET("/jav/scrape/events", scrapeEvents)
	r.GET("/jav/scrape/tasks", scrapeTasks)
	r.GET("/jav/scrape/videos/:id/tasks", func(c *gin.Context) {
		if id := scrapeID(c); id != 0 {
			rows, err := db.Default().VideoScrapes(c.Request.Context(), id)
			scrapeResult(c, rows, err)
		}
	})
	r.GET("/jav/scrape/tasks/:id", scrapeDetail)
	r.POST("/jav/scrape/tasks/:id/retry", retryScrape)
	r.POST("/jav/scrape/scans/:id/cancel", cancelScrape)
	r.POST("/jav/scrape/directories/:id/retry", retryDirectory)
}

func scrapeResult(c *gin.Context, value any, err error) {
	c.Header("Cache-Control", "no-store")
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		respondLocalizedError(c, status, "刮削任务操作失败", "Scrape task operation failed")
		return
	}
	c.JSON(http.StatusOK, value)
}

func scrapeID(c *gin.Context) int64 {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.AbortWithStatus(400)
		return 0
	}
	return id
}

// GET tasks accepts directory_id (omit for all directories), status, q (filename or code) and offset.
// The processing filter matches queued and running files. The processed filter matches all final results.
// During a directory scan, that directory's list and counts cover only the current scan.
// Each page contains up to 50 files. Retrying indicates a bulk retry for the requested directory.
func scrapeTasks(c *gin.Context) {
	directoryID := int64(queryInt(c, "directory_id", 0))
	page, err := db.Default().ScrapePage(c.Request.Context(), directoryID, c.Query("status"), c.Query("q"), max(0, queryInt(c, "offset", 0)))
	scrapeResult(c, struct {
		db.ScrapePage
		Retrying bool `json:"retrying"`
	}{page, task.RetryingDirectory(directoryID)}, err)
}

func scrapeDetail(c *gin.Context) {
	if id := scrapeID(c); id != 0 {
		d, err := db.Default().ScrapeDetail(c.Request.Context(), id)
		scrapeResult(c, d, err)
	}
}

func cancelScrape(c *gin.Context) {
	if id := scrapeID(c); id != 0 {
		if !task.Cancel(id) {
			c.Status(http.StatusConflict)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// POST /videos/:id/scrape accepts location_id and runs with the saved settings.
func scrapeVideo(c *gin.Context) {
	videoID := scrapeID(c)
	if videoID == 0 {
		return
	}
	var req struct {
		LocationID int64 `json:"location_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.LocationID <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "刮削参数无效", "Invalid scrape request")
		return
	}
	id, err := task.ScrapeVideo(directory.Context(), videoID, req.LocationID)
	if errors.Is(err, db.ErrScrapeBusy) {
		respondLocalizedError(c, http.StatusConflict, "刮削任务正在执行", "A scrape is already running")
		return
	}
	if err != nil {
		scrapeResult(c, nil, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"id": id})
}

// POST /jav/scrape/directories/:id/retry retries partial and failed files across all scans and pages.
func retryDirectory(c *gin.Context) {
	id := scrapeID(c)
	if id == 0 {
		return
	}
	count, err := task.RetryDirectory(directory.Context(), id)
	if errors.Is(err, db.ErrScrapeBusy) {
		respondLocalizedError(c, http.StatusConflict, "扫描或重试正在进行，请稍后再试。", "A scan or retry is in progress. Try again later.")
		return
	}
	if err != nil {
		scrapeResult(c, nil, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"count": count})
}

func retryScrape(c *gin.Context) {
	id := scrapeID(c)
	if id == 0 {
		return
	}
	err := task.Retry(directory.Context(), id)
	if errors.Is(err, db.ErrScrapeBusy) {
		c.Status(http.StatusConflict)
		return
	}
	scrapeResult(c, gin.H{"id": id}, err)
}

// Send coalesced invalidations. A reconnect always receives a fresh revision.
func scrapeEvents(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	controller := http.NewResponseController(c.Writer)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	end := time.NewTimer(5 * time.Minute)
	defer end.Stop()
	var last uint64
	var sent time.Time
	for {
		rev := task.Revision()
		if sent.IsZero() || rev != last || time.Since(sent) > 15*time.Second {
			data := ": heartbeat\n\n"
			if sent.IsZero() || rev != last {
				data = fmt.Sprintf("data: %d\n\n", rev)
			}
			_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprint(c.Writer, data); err != nil || controller.Flush() != nil {
				return
			}
			_ = controller.SetWriteDeadline(time.Time{})
			last, sent = rev, time.Now()
		}
		select {
		case <-c.Request.Context().Done():
			return
		case <-end.C:
			return
		case <-ticker.C:
		}
	}
}
