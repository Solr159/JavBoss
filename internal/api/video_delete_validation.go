package api

import (
	"io"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"javboss/internal/common/logging"
	dbpkg "javboss/internal/db"
)

// Check the root itself before treating a missing file as a stale database entry.
func verifyVideoDeletionRoot(c *gin.Context, root string) bool {
	dir, err := os.Open(root)
	if err == nil {
		defer dir.Close()
		info, statErr := dir.Stat()
		if statErr == nil && info.IsDir() {
			_, readErr := dir.ReadDir(1)
			if readErr == nil || readErr == io.EOF {
				return true
			}
		}
	}
	respondLocalizedError(c, http.StatusConflict, "目录当前不可用，已保留视频记录", "The directory is unavailable; the video location was preserved")
	return false
}

func verifyRetainedVideoLocation(c *gin.Context, videoID, retainID int64, target os.FileInfo) bool {
	loc, err := dbpkg.Default().GetVideoLocationForDeletion(c.Request.Context(), videoID, retainID)
	if err != nil {
		logging.Error("get retained video location: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取保留视频位置失败", "Failed to load the retained video location")
		return false
	}
	if loc != nil && !loc.DirectoryRef.Missing {
		path, _, pathErr := resolveVideoPath(loc.RelativePath, loc.DirectoryRef.Path)
		if pathErr == nil {
			info, statErr := os.Stat(path)
			if statErr == nil && info.Mode().IsRegular() && !os.SameFile(info, target) && info.Size() == target.Size() &&
				(loc.ModifiedAt.IsZero() || loc.ModifiedAt.Equal(info.ModTime())) {
				return true
			}
		}
	}
	respondLocalizedError(c, http.StatusConflict, "保留的视频文件不存在、不可用或已变化，已停止该组删除，请重新查找", "The retained video is missing, unavailable or changed; deletion of this group stopped. Refresh the results")
	return false
}
