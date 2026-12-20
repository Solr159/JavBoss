package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	dbpkg "javboss/internal/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PATCH /jav/series/:id saves both names against the editor's original_name and
// original_zh_name. Legacy translation-only clients may omit the snapshot.
func updateJavSeriesTranslation(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, 400, "系列 ID 无效", "Invalid series ID")
		return
	}
	var req struct {
		OriginalName   *string `json:"original_name"`
		OriginalZhName *string `json:"original_zh_name"`
		Name           *string `json:"name"`
		ZhName         *string `json:"zh_name"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 65536)
	if err := c.ShouldBindJSON(&req); err != nil || req.ZhName == nil || len(*req.ZhName) > 8192 {
		respondLocalizedError(c, 400, "系列译名无效或过长", "Invalid series translation or name too long")
		return
	}
	expectedName := req.OriginalName
	if expectedName == nil {
		expectedName = req.Name
	} else if req.Name == nil || strings.TrimSpace(*req.Name) == "" || len(*req.Name) > 8192 {
		respondLocalizedError(c, 400, "系列原名不能为空或过长", "The original series name is required and must not be too long")
		return
	} else if req.OriginalZhName == nil {
		respondLocalizedError(c, 400, "缺少编辑前的系列译名，请刷新页面后重试", "Missing original series translation. Refresh the page and try again.")
		return
	}
	ctx := c.Request.Context()
	item, err := javSeriesDomain.Get(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		respondLocalizedError(c, 404, "系列不存在", "Series was not found")
		return
	}
	if err != nil {
		respondLocalizedError(c, 500, "读取系列失败", "Failed to load series")
		return
	}
	// Check the editor snapshot here. The conditional UPDATE also guards the
	// interval between reading this row and writing it.
	if (expectedName != nil && *expectedName != item.Source) ||
		(req.OriginalZhName != nil && *req.OriginalZhName != item.Translation) {
		respondLocalizedError(c, 409, "系列已更改，请重新打开编辑窗口", "The series changed; reopen the editor")
		return
	}
	name := item.Source
	if req.OriginalName != nil {
		name = strings.TrimSpace(*req.Name)
	}
	text := strings.TrimSpace(*req.ZhName)
	saved, err := dbpkg.Default().UpdateJavSeriesNames(ctx, item, name, text)
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		respondLocalizedError(c, 409, "该系列原名已存在", "A series with this original name already exists")
		return
	}
	if err != nil {
		respondLocalizedError(c, 500, "保存系列失败", "Failed to save series")
		return
	}
	if !saved {
		respondLocalizedError(c, 409, "系列已更改，请重新打开编辑窗口", "The series changed; reopen the editor")
		return
	}
	item.Source, item.Translation = name, text
	c.JSON(http.StatusOK, javSeriesDomain.response(item))
}
