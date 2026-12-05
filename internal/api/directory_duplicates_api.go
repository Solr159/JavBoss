package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"javboss/internal/common/logging"
	dbpkg "javboss/internal/db"
)

type duplicateVideoLocation struct {
	ID            int64  `json:"id"`
	DirectoryID   int64  `json:"directory_id"`
	DirectoryPath string `json:"directory_path"`
	Path          string `json:"path"`
	Filename      string `json:"filename"`
	Enabled       bool   `json:"enabled"`
	Missing       bool   `json:"missing"`
}

type duplicateVideoGroup struct {
	VideoID     int64                    `json:"video_id"`
	Size        int64                    `json:"size"`
	DurationSec int64                    `json:"duration_sec"`
	Locations   []duplicateVideoLocation `json:"locations"`
}

// GET /directories/:id/duplicates lists indexed fingerprint matches across all
// non-deleted directories. It does not read or hash video contents.
func findDirectoryDuplicates(c *gin.Context) {
	dir := cleanupDirectory(c)
	if dir == nil {
		return
	}
	locations, err := dbpkg.Default().DuplicateVideoLocations(c.Request.Context(), dir.ID)
	if err != nil {
		logging.Error("find duplicate videos: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "查找重复视频失败", "Failed to find duplicate videos")
		return
	}
	groups := make([]duplicateVideoGroup, 0)
	for start := 0; start < len(locations); {
		first := locations[start]
		group := duplicateVideoGroup{VideoID: first.VideoID, Size: first.Video.Size, DurationSec: first.Video.DurationSec}
		seen := make(map[string]bool)
		inSelectedDirectory := false
		for start < len(locations) && locations[start].VideoID == first.VideoID {
			loc := locations[start]
			start++
			path, _, err := resolveVideoPath(loc.RelativePath, loc.DirectoryRef.Path)
			if err != nil {
				continue
			}
			inSelectedDirectory = inSelectedDirectory || loc.DirectoryID == dir.ID
			// Overlapping directory roots can index the same path more than once.
			if seen[path] {
				continue
			}
			seen[path] = true
			group.Locations = append(group.Locations, duplicateVideoLocation{
				ID: loc.ID, DirectoryID: loc.DirectoryID, Path: path, Filename: loc.Filename,
				DirectoryPath: loc.DirectoryRef.Path,
				Enabled:       loc.DirectoryRef.Enabled, Missing: loc.DirectoryRef.Missing,
			})
		}
		if inSelectedDirectory && len(group.Locations) > 1 {
			groups = append(groups, group)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}
