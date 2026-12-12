package api

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"javboss/internal/common"
	"javboss/internal/jav/enrichment"
)

// getJavIdolAvatar serves portraits downloaded by the independent avatar job.
// thumbnail=1 serves a cached 64px square thumbnail; omission returns the original.
func getJavIdolAvatar(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "女优 ID 无效", "Invalid idol ID")
		return
	}
	cfg := common.CurrentConfig()
	if cfg == nil || strings.TrimSpace(cfg.DatabasePath) == "" {
		respondLocalizedError(c, http.StatusInternalServerError, "应用配置尚未加载", "Application configuration is not loaded")
		return
	}
	c.Header("Cache-Control", "no-cache, must-revalidate")
	dir := filepath.Join(filepath.Dir(cfg.DatabasePath), "avatars")
	if path, ok := enrichment.FindIdolAvatarPath(dir, id); ok {
		if c.Query("thumbnail") == "1" {
			path, err = enrichment.IdolAvatarThumbnail(c.Request.Context(), path)
			if err != nil {
				respondLocalizedError(c, http.StatusInternalServerError, "生成女优头像缩略图失败", "Failed to generate idol avatar thumbnail")
				return
			}
		}
		c.File(path)
		return
	}
	respondLocalizedError(c, http.StatusNotFound, "女优头像不存在", "Idol avatar was not found")
}
