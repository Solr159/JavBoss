package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Filter preset routes have no query parameters. GET includes all referenced names.
func listJavFilterPresets(c *gin.Context) {
	list, err := db.Default().ListJavFilterPresets(c.Request.Context())
	if err != nil {
		respondPresetError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func presetID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "筛选 ID 无效", "Invalid preset ID")
		return 0, false
	}
	return id, true
}

func saveJavFilterPreset(c *gin.Context) {
	var id int64
	if c.Request.Method == http.MethodPatch {
		var ok bool
		if id, ok = presetID(c); !ok {
			return
		}
	}
	var request struct {
		Name    *string                  `json:"name"`
		Filters *models.JavPresetFilters `json:"filters"`
	}
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
		respondPresetError(c, db.ErrInvalidJavPreset)
		return
	}
	preset, err := db.Default().SaveJavFilterPreset(c.Request.Context(), id, request.Name, request.Filters)
	if err != nil {
		respondPresetError(c, err)
		return
	}
	if id == 0 {
		c.JSON(http.StatusCreated, preset)
		return
	}
	c.Status(http.StatusNoContent)
}

func deleteJavFilterPreset(c *gin.Context) {
	id, ok := presetID(c)
	if !ok {
		return
	}
	if err := db.Default().DeleteJavFilterPreset(c.Request.Context(), id); err != nil {
		respondPresetError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func respondPresetError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, db.ErrInvalidJavPreset):
		respondLocalizedError(c, http.StatusBadRequest, "筛选名称或条件无效", "Invalid preset name or filters")
	case errors.Is(err, gorm.ErrDuplicatedKey):
		respondLocalizedError(c, http.StatusConflict, "筛选名称已存在", "A preset with this name already exists")
	case errors.Is(err, gorm.ErrRecordNotFound):
		respondLocalizedError(c, http.StatusNotFound, "已存筛选不存在", "Saved filter not found")
	default:
		logging.Error("jav filter preset: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "已存筛选操作失败", "Saved filter operation failed")
	}
}
