package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"javboss/internal/common"
	"javboss/internal/common/logging"
	dbpkg "javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
	"javboss/internal/mpv"
	"javboss/internal/util"
	"javboss/internal/video/metadata"
	"javboss/internal/video/screenshot"
	"javboss/internal/video/stream"
)

// listVideos accepts sort=watched (longest first) or watched_asc (shortest first)
// for cumulative watch time; legacy play_count sort values are aliases.
// directory_id selects an enabled library root. subdirectory is a relative directory
// within that root; it includes all descendants and requires directory_id.
// tag_ids uses stable video tag IDs with AND semantics and takes precedence over legacy tags.
func listVideos(c *gin.Context) {
	directoryIDs, subdirectory, valid := parseVideoDirectoryFilter(c)
	if !valid {
		return
	}
	limit := queryInt(c, "limit", 100)
	offset := queryInt(c, "offset", 0)
	tagFilter := parseTagQuery(c.Query("tags"))
	tagIDs := parseInt64CSV(c.Query("tag_ids"))
	if c.Query("tag_ids") != "" {
		for _, rawID := range strings.Split(c.Query("tag_ids"), ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
			if err != nil || id <= 0 {
				respondLocalizedError(c, http.StatusBadRequest, "标签 ID 无效", "Invalid tag ID")
				return
			}
		}
		tagFilter = nil
	}
	search := strings.TrimSpace(c.Query("search"))
	sort := strings.TrimSpace(c.Query("sort"))
	hideJav := queryBool(c, "hide_jav", false)
	seedParam := strings.TrimSpace(c.Query("seed"))
	var seed *int64
	if seedParam != "" {
		parsed, err := strconv.ParseInt(seedParam, 10, 64)
		if err != nil || parsed <= 0 {
			respondLocalizedError(c, http.StatusBadRequest, "随机种子无效", "Invalid random seed")
			return
		}
		seed = &parsed
	}

	filter := dbpkg.VideoFilter{HideJav: hideJav, Subdirectory: subdirectory, TagIDs: tagIDs}
	videos, err := dbpkg.Default().ListVideos(c.Request.Context(), limit, offset, tagFilter, search, sort, seed, directoryIDs, filter)
	if err != nil {
		logging.Error("list videos error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频列表失败", "Failed to load videos")
		return
	}

	total, err := dbpkg.Default().CountVideos(c.Request.Context(), tagFilter, search, directoryIDs, filter)
	if err != nil {
		logging.Error("count videos error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "统计视频数量失败", "Failed to count videos")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": videos,
		"total": total,
	})
}

func getVideo(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return
	}

	video, err := dbpkg.Default().GetVideo(c.Request.Context(), id)
	if err != nil {
		logging.Error("get video error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频信息失败", "Failed to load video information")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, video)
}

func incrementVideoPlayCount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return
	}
	if err := dbpkg.Default().IncrementVideoPlayCount(c.Request.Context(), id); err != nil {
		logging.Error("increment play count error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "更新视频播放次数失败", "Failed to update video play count")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

type playbackSource struct {
	Kind     string `json:"kind"`
	Src      string `json:"src"`
	MimeType string `json:"mime_type"`
	Label    string `json:"label"`
}

type playbackInfo struct {
	VideoID       int64            `json:"video_id"`
	LocationID    int64            `json:"location_id"`
	PreferredKind string           `json:"preferred_kind"`
	Sources       []playbackSource `json:"sources"`
	VideoCodec    string           `json:"video_codec"`
	AudioCodec    string           `json:"audio_codec"`
}

type videoScreenshotInfo struct {
	VideoID    int64     `json:"video_id"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
	IsCover    bool      `json:"is_cover"`
}

type videoCoverRequest struct {
	ScreenshotName string `json:"screenshot_name"`
}

type renameVideoLocationRequest struct {
	Filename string `json:"filename"`
}

type videoJavScrapeSettingsRequest struct {
	Mode string `json:"mode"`
	Code string `json:"code"`
}

type videoJavManualScrapeRequest struct {
	LocationID   int64           `json:"location_id"`
	Code         string          `json:"code"`
	Title        string          `json:"title"`
	Studio       string          `json:"studio"`
	Series       string          `json:"series"`
	ReleaseDate  string          `json:"release_date"`
	DurationMin  *int            `json:"duration_min"`
	Tags         []string        `json:"tags"`
	Actors       []string        `json:"actors"`
	CoverURL     string          `json:"cover_url"`
	IsUncensored json.RawMessage `json:"is_uncensored"`
}

type videoJavExistingLinkRequest struct {
	LocationID int64  `json:"location_id"`
	Code       string `json:"code"`
}

type videoJavScrapeInfoResponse struct {
	Code         string   `json:"code"`
	Title        string   `json:"title"`
	Studio       string   `json:"studio"`
	Series       string   `json:"series"`
	ReleaseDate  string   `json:"release_date"`
	ReleaseUnix  int64    `json:"release_unix"`
	DurationMin  int      `json:"duration_min"`
	Tags         []string `json:"tags"`
	Actors       []string `json:"actors"`
	CoverURL     string   `json:"cover_url"`
	IsUncensored *bool    `json:"is_uncensored"`
}

type videoJavPossibleCodesResponse struct {
	Filename      string   `json:"filename"`
	PossibleCodes []string `json:"possible_codes"`
}

func getVideoStreams(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	video, fullPath, locationID, err := resolveVideoStreamTarget(c)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}

	mediaInfo, err := metadata.Load(c.Request.Context(), dbpkg.Default(), video, fullPath)
	if err != nil {
		logging.Error("probe playback support error: %v", err)
		respondPlaybackError(c, err)
		return
	}

	probe := util.AssessPlaybackSupport(mediaInfo)
	c.JSON(http.StatusOK, buildPlaybackInfo(video, locationID, &probe))
}

func buildPlaybackInfo(video *models.Video, locationID int64, probe *util.PlaybackProbeResult) playbackInfo {
	info := playbackInfo{
		VideoID:       video.ID,
		LocationID:    locationID,
		PreferredKind: "hls",
		Sources:       []playbackSource{},
		VideoCodec:    probe.VideoCodec,
		AudioCodec:    probe.AudioCodec,
	}
	if probe.SupportsDirect {
		info.PreferredKind = "direct"
	}
	// Advertise the original file even when the conservative server policy
	// rejects it. The browser decides whether its native decoder can try it.
	if mimeType := directMimeType(probe.Container); mimeType != "" {
		info.Sources = append(info.Sources, playbackSource{
			Kind:     "direct",
			Src:      buildDirectStreamURL(video, probe.Container),
			MimeType: mimeType,
			Label:    "Direct",
		})
	}
	info.Sources = append(info.Sources, playbackSource{
		Kind:     "hls",
		Src:      buildHLSStreamURL(video, locationID),
		MimeType: stream.MimeHLS,
		Label:    "HLS",
	})

	return info
}

func streamVideo(c *gin.Context) {
	if strings.TrimSpace(c.Query("location_id")) == "" {
		// Playback info includes the selected path so Range requests need no lookup.
		if fullPath, err := resolveStreamPathFromQuery(c); err == nil {
			serveVideoFile(c, fullPath)
			return
		}
	}
	_, fullPath, _, err := resolveVideoStreamTarget(c)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}
	serveVideoFile(c, fullPath)
}

func streamHLSManifest(c *gin.Context) {
	video, fullPath, _, err := resolveVideoStreamTarget(c)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}

	mediaInfo, err := metadata.Load(c.Request.Context(), dbpkg.Default(), video, fullPath)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}
	resolution := strings.TrimSpace(c.Query("resolution"))
	c.Header("Cache-Control", "no-cache")
	stream.ServeManifest(c.Writer, c.Request, fullPath, float64(video.DurationSec), resolution, mediaInfo)
}

func streamHLSSegment(c *gin.Context) {
	video, fullPath, locationID, err := resolveVideoStreamTarget(c)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}

	mediaInfo, err := metadata.Load(c.Request.Context(), dbpkg.Default(), video, fullPath)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}
	segment := strings.TrimSpace(c.Param("segment"))
	resolution := strings.TrimSpace(c.Query("resolution"))
	c.Header("Cache-Control", "no-cache")
	stream.ServeSegment(c.Writer, c.Request, stream.Options{
		StreamType: stream.StreamTypeHLS,
		SourcePath: fullPath,
		MediaInfo:  mediaInfo,
		Duration:   float64(video.DurationSec),
		Resolution: resolution,
		Key:        streamCacheKey(video.ID, locationID),
		Segment:    segment,
	})
}

func resolveStreamPathFromQuery(c *gin.Context) (string, error) {
	rawPath := c.Query("path")
	rawDirPath := c.Query("dir_path")
	fullPath, _, err := resolveVideoPath(rawPath, rawDirPath)
	return fullPath, err
}

func resolveVideoStreamTarget(c *gin.Context) (*models.Video, string, int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		return nil, "", 0, errors.New("invalid id")
	}

	locationID, err := parseLocationIDQuery(c)
	if err != nil {
		return nil, "", 0, err
	}

	video, err := dbpkg.Default().GetVideoForPlayback(c.Request.Context(), id, locationID)
	if err != nil {
		return nil, "", 0, err
	}
	if video == nil {
		return nil, "", 0, os.ErrNotExist
	}
	fullPath, _, err := resolveVideoPath(video.Path, video.DirectoryRef.Path)
	if err != nil {
		return nil, "", 0, err
	}
	if _, err := metadata.CheckFile(fullPath, video.Size, video.ModifiedAt); err != nil {
		return nil, "", 0, err
	}

	return video, fullPath, locationID, nil
}

func parseLocationIDQuery(c *gin.Context) (int64, error) {
	raw := strings.TrimSpace(c.Query("location_id"))
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid location_id")
	}
	return id, nil
}

func respondPlaybackError(c *gin.Context, err error) {
	c.Header("Cache-Control", "no-store")
	switch {
	case err == nil:
		return
	case errors.Is(err, os.ErrNotExist):
		respondLocalizedError(c, http.StatusNotFound, "视频文件或所在目录不存在", "Video file or directory does not exist")
	case errors.Is(err, context.Canceled):
		c.Status(499)
	case errors.Is(err, metadata.ErrFileChanged):
		respondLocalizedError(c, http.StatusConflict, "视频文件已修改，请重新扫描所在目录后再播放", "The video file has changed. Rescan its directory before playing.")
	case strings.Contains(err.Error(), "ffmpeg not found"), strings.Contains(err.Error(), "ffprobe not found"):
		respondLocalizedError(c, http.StatusServiceUnavailable, "缺少网页播放器所需组件", err.Error())
	case strings.Contains(err.Error(), "browser playback is not supported"):
		respondLocalizedError(c, http.StatusUnprocessableEntity, "当前视频不支持网页播放器播放", "This video cannot be played in the web player")
	case strings.Contains(err.Error(), "invalid segment"), strings.Contains(err.Error(), "invalid id"), strings.Contains(err.Error(), "invalid location_id"), strings.Contains(err.Error(), "invalid path"):
		respondLocalizedError(c, http.StatusBadRequest, "播放请求参数无效", "Invalid playback request")
	default:
		respondLocalizedError(c, http.StatusInternalServerError, "加载播放信息失败", "Failed to load playback information")
	}
}

func directMimeType(container string) string {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "mp4":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	case "mkv", "matroska":
		return "video/x-matroska"
	case "ogg", "ogv":
		return "video/ogg"
	default:
		return ""
	}
}

func buildDirectStreamURL(video *models.Video, container string) string {
	if video == nil {
		return ""
	}
	streamURL := "/videos/" + strconv.FormatInt(video.ID, 10) + "/stream"
	query := url.Values{
		"container": {container},
		"path":      {video.Path},
		"dir_path":  {video.DirectoryRef.Path},
	}
	return streamURL + "?" + query.Encode()
}

func buildHLSStreamURL(video *models.Video, locationID int64) string {
	if video == nil {
		return ""
	}
	streamURL := "/videos/" + strconv.FormatInt(video.ID, 10) + "/stream.m3u8"
	if locationID > 0 {
		streamURL += "?location_id=" + strconv.FormatInt(locationID, 10)
	}
	return streamURL
}

func streamCacheKey(videoID int64, locationID int64) string {
	if locationID > 0 {
		return fmt.Sprintf("%d_location_%d", videoID, locationID)
	}
	return strconv.FormatInt(videoID, 10)
}

func resolveVideoPrimaryPath(ctx context.Context, video *models.Video) (string, error) {
	if video == nil {
		return "", errors.New("video is nil")
	}
	loc, err := dbpkg.Default().GetPrimaryVideoLocation(ctx, video.ID)
	if err != nil {
		return "", err
	}
	if loc != nil {
		fullPath, _, err := resolveVideoPath(loc.RelativePath, loc.DirectoryRef.Path)
		return fullPath, err
	}
	return "", errors.New("video location missing")
}

func serveVideoFile(c *gin.Context, fullPath string) {
	if _, err := os.Stat(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "视频文件不存在", "Video file does not exist")
			return
		}
		logging.Error("stat stream file error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频文件失败", "Failed to inspect video file")
		return
	}
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		logging.Error("disable video stream write deadline error: %v", err)
	}
	// The advertised container also applies to Range and HEAD responses.
	if mimeType := directMimeType(c.Query("container")); mimeType != "" {
		c.Header("Content-Type", mimeType)
	}
	c.File(fullPath)
}

func openVideoFile(c *gin.Context) {
	if common.ContainerMode() {
		respondLocalizedError(c, http.StatusNotImplemented, "当前部署模式已禁用系统播放器", "Desktop file opening is disabled")
		return
	}
	fullPath, dirPath, err := resolveVideoPathFromBody(c)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "视频文件路径无效", "Invalid video file path")
		return
	}
	if err := ensureVideoFileExists(c, fullPath); err != nil {
		return
	}
	if err := util.OpenFile(fullPath); err != nil {
		logging.Error("open video file error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "使用系统播放器打开文件失败", "Failed to open file with the system player")
		return
	}
	incrementPlayCountByPath(c.Request.Context(), dirPath, fullPath)
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func playVideoFile(c *gin.Context) {
	if common.ContainerMode() {
		respondLocalizedError(c, http.StatusNotImplemented, "当前部署模式已禁用 MPV 播放", "MPV playback is disabled")
		return
	}
	req, fullPath, dirPath, err := resolveVideoPathRequestFromBody(c)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "视频文件路径无效", "Invalid video file path")
		return
	}
	if err := ensureVideoFileExists(c, fullPath); err != nil {
		return
	}
	videoID := resolvePlaybackVideoID(c.Request.Context(), req.VideoID, dirPath, fullPath)
	dataDir := ""
	if cfg := common.CurrentConfig(); cfg != nil {
		dataDir = filepath.Dir(cfg.DatabasePath)
	}
	if err := mpv.PlayVideo(fullPath, mpv.PlayOptions{
		NewWatchReporter:      localPlaybackReporter(videoID, 0, dirPath, fullPath),
		ResolveSubtitle:       localSubtitleResolver(videoID, 0, fullPath),
		SaveSubtitleOffset:    localSubtitleOffsetSaver(videoID),
		SaveSubtitleSelection: localSubtitleSelectionSaver(videoID),
		DataDir:               dataDir,
		VideoID:               videoID,
		StartTimeSec:          req.StartTimeSec,
	}); err != nil {
		logging.Error("play video file error: %v", err)
		if strings.Contains(err.Error(), "mpv not found") {
			respondLocalizedError(c, http.StatusServiceUnavailable, "未找到 MPV 播放器", err.Error())
			return
		}
		respondLocalizedError(c, http.StatusInternalServerError, "播放文件失败", "Failed to play file")
		return
	}
	if videoID > 0 {
		if err := dbpkg.Default().IncrementVideoPlayCount(c.Request.Context(), videoID); err != nil {
			logging.Error("increment play count error: %v", err)
		}
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

var openSystemPlaylist = util.OpenPlaylist

// playVideoPlaylist accepts ordered items (video_id, optional location_id) and
// player: "mpv" (default) or "system" (local access, opens an M3U8 playlist).
func playVideoPlaylist(c *gin.Context) {
	if common.ContainerMode() {
		respondLocalizedError(c, http.StatusNotImplemented, "当前部署模式已禁用外部播放器", "External playback is disabled")
		return
	}

	var req videoPlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
		respondLocalizedError(c, http.StatusBadRequest, "播放列表请求无效", "Invalid playlist request")
		return
	}

	if req.Player != "" && req.Player != "mpv" && req.Player != "system" {
		respondLocalizedError(c, http.StatusBadRequest, "播放器参数无效", "Invalid player")
		return
	}
	if req.Player == "system" && isRemoteRequest(c.Request.RemoteAddr) {
		respondLocalizedError(c, http.StatusForbidden, "远程访问不支持系统播放器批量播放", "System playlist playback requires local access")
		return
	}

	dataDir := ""
	if cfg := common.CurrentConfig(); cfg != nil {
		dataDir = filepath.Dir(cfg.DatabasePath)
	}
	items := make([]mpv.PlaylistItem, 0, len(req.Items))
	for _, requested := range req.Items {
		if requested.VideoID <= 0 || requested.LocationID < 0 {
			respondLocalizedError(c, http.StatusBadRequest, "播放列表包含无效视频", "Playlist contains an invalid video")
			return
		}

		var location *models.VideoLocation
		var err error
		if requested.LocationID > 0 {
			location, err = dbpkg.Default().GetActiveVideoLocation(c.Request.Context(), requested.VideoID, requested.LocationID)
		} else {
			location, err = dbpkg.Default().GetPrimaryVideoLocation(c.Request.Context(), requested.VideoID)
		}
		if err != nil {
			logging.Error("resolve playlist video location error: %v", err)
			respondLocalizedError(c, http.StatusInternalServerError, "加载播放列表失败", "Failed to load playlist")
			return
		}
		if location == nil {
			respondLocalizedError(c, http.StatusNotFound, "播放列表中的视频文件位置不存在", "A video location in the playlist does not exist")
			return
		}

		fullPath, _, err := resolveVideoPath(location.RelativePath, location.DirectoryRef.Path)
		if err != nil {
			respondLocalizedError(c, http.StatusBadRequest, "播放列表中的视频文件路径无效", "A video path in the playlist is invalid")
			return
		}
		if _, err := os.Stat(fullPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				respondLocalizedError(c, http.StatusNotFound, "播放列表中的视频文件不存在", "A video file in the playlist does not exist")
			} else {
				logging.Error("stat playlist video file error: %v", err)
				respondLocalizedError(c, http.StatusInternalServerError, "读取播放列表中的视频文件失败", "Failed to inspect a video file in the playlist")
			}
			return
		}

		videoID := requested.VideoID
		items = append(items, mpv.PlaylistItem{
			Path:  fullPath,
			Title: location.Filename,
			OnStarted: func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := dbpkg.Default().IncrementVideoPlayCount(ctx, videoID); err != nil {
					logging.Error("increment playlist video play count error: %v", err)
				}
			},
			Options: mpv.PlayOptions{
				NewWatchReporter:      localPlaybackReporter(videoID, location.ID, "", ""),
				ResolveSubtitle:       localSubtitleResolver(videoID, location.ID, fullPath),
				SaveSubtitleOffset:    localSubtitleOffsetSaver(videoID),
				SaveSubtitleSelection: localSubtitleSelectionSaver(videoID),
				DataDir:               dataDir,
				VideoID:               requested.VideoID,
			},
		})
	}

	if req.Player == "system" {
		paths := make([]string, len(items))
		for i, item := range items {
			paths[i] = item.Path
		}
		if err := openSystemPlaylist(paths); err != nil {
			logging.Error("open system playlist error: %v", err)
			respondLocalizedError(c, http.StatusInternalServerError, "使用系统播放器打开播放列表失败，请检查 M3U8 文件关联", "Failed to open playlist with the system player; check the M3U8 file association")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "count": len(items)})
		return
	}

	if err := mpv.PlayPlaylist(items); err != nil {
		logging.Error("play video playlist error: %v", err)
		if strings.Contains(err.Error(), "mpv not found") {
			respondLocalizedError(c, http.StatusServiceUnavailable, "未找到 MPV 播放器", err.Error())
			return
		}
		respondLocalizedError(c, http.StatusInternalServerError, "播放列表启动失败", "Failed to start playlist")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "count": len(items)})
}

func revealVideoLocation(c *gin.Context) {
	if isRemoteRequest(c.Request.RemoteAddr) {
		respondLocalizedError(c, http.StatusForbidden, "通过局域网访问时无法打开文件所在位置", "Cannot reveal file locations when accessing over the local network")
		return
	}
	if common.ContainerMode() {
		respondLocalizedError(c, http.StatusNotImplemented, "当前部署模式已禁用打开文件位置", "Desktop file revealing is disabled")
		return
	}
	fullPath, _, err := resolveVideoPathFromBody(c)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "视频文件路径无效", "Invalid video file path")
		return
	}
	if err := ensureVideoFileExists(c, fullPath); err != nil {
		return
	}
	if err := util.RevealFile(fullPath); err != nil {
		logging.Error("reveal video file error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "打开文件所在位置失败", "Failed to reveal file")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func renameVideoLocation(c *gin.Context) {
	videoID, locationID, ok := parseVideoLocationParams(c)
	if !ok {
		return
	}

	var req renameVideoLocationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "重命名请求无效", "Invalid rename request")
		return
	}
	filename := strings.TrimSpace(req.Filename)
	if !isSafeVideoFilename(filename) {
		respondLocalizedError(c, http.StatusBadRequest, "文件名无效", "Invalid filename")
		return
	}

	loc, err := dbpkg.Default().GetActiveVideoLocation(c.Request.Context(), videoID, locationID)
	if err != nil {
		logging.Error("get video location for rename error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频位置失败", "Failed to load video location")
		return
	}
	if loc == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频位置不存在", "Video location does not exist")
		return
	}

	currentRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(loc.RelativePath)))
	parentRel := filepath.ToSlash(filepath.Dir(filepath.FromSlash(currentRel)))
	nextRel := filename
	if parentRel != "." && parentRel != "" {
		nextRel = filepath.ToSlash(filepath.Join(parentRel, filename))
	}
	nextRel = filepath.ToSlash(filepath.Clean(filepath.FromSlash(nextRel)))
	if nextRel == "." || strings.HasPrefix(nextRel, "../") || nextRel == ".." {
		respondLocalizedError(c, http.StatusBadRequest, "文件名无效", "Invalid filename")
		return
	}
	if nextRel == currentRel {
		video, err := dbpkg.Default().GetVideoForLocation(c.Request.Context(), videoID, locationID)
		if err != nil {
			logging.Error("load unchanged video location error: %v", err)
			respondLocalizedError(c, http.StatusInternalServerError, "读取视频信息失败", "Failed to load video information")
			return
		}
		if video == nil {
			respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
			return
		}
		c.JSON(http.StatusOK, video)
		return
	}

	exists, err := dbpkg.Default().VideoLocationPathExists(c.Request.Context(), loc.DirectoryID, nextRel)
	if err != nil {
		logging.Error("check video location path error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "检查目标文件失败", "Failed to check target file")
		return
	}
	if exists {
		respondLocalizedError(c, http.StatusConflict, "目标文件已存在", "Target file already exists")
		return
	}

	oldFullPath, dirPath, err := resolveVideoPath(currentRel, loc.DirectoryRef.Path)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "原视频文件路径无效", "Invalid source video path")
		return
	}
	newFullPath, _, err := resolveVideoPath(nextRel, dirPath)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "目标视频文件路径无效", "Invalid target video path")
		return
	}
	info, err := os.Stat(oldFullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "视频文件或所在目录不存在", "Video file or directory does not exist")
			return
		}
		logging.Error("stat video before rename error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频文件失败", "Failed to inspect video file")
		return
	}
	if info.IsDir() {
		respondLocalizedError(c, http.StatusBadRequest, "目标路径不是文件", "Path is not a file")
		return
	}
	if targetInfo, err := os.Stat(newFullPath); err == nil {
		if !os.SameFile(info, targetInfo) {
			respondLocalizedError(c, http.StatusConflict, "目标文件已存在", "Target file already exists")
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		logging.Error("stat video rename target error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "检查目标文件失败", "Failed to inspect target file")
		return
	}

	if err := os.Rename(oldFullPath, newFullPath); err != nil {
		logging.Error("rename video file error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "重命名视频文件失败", "Failed to rename video file")
		return
	}
	modifiedAt := info.ModTime()
	if renamedInfo, err := os.Stat(newFullPath); err == nil {
		modifiedAt = renamedInfo.ModTime()
	}
	if _, err := dbpkg.Default().UpdateVideoLocationPath(c.Request.Context(), locationID, nextRel, modifiedAt); err != nil {
		if rollbackErr := os.Rename(newFullPath, oldFullPath); rollbackErr != nil {
			logging.Error("rollback video file rename failed: %v", rollbackErr)
		}
		if errors.Is(err, dbpkg.ErrVideoLocationPathConflict) {
			respondLocalizedError(c, http.StatusConflict, "目标文件已存在", "Target file already exists")
			return
		}
		logging.Error("update video location after rename error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "保存重命名结果失败", "Failed to save renamed video location")
		return
	}

	video, err := dbpkg.Default().GetVideoForLocation(c.Request.Context(), videoID, locationID)
	if err != nil {
		logging.Error("load renamed video location error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "重新加载视频失败", "Failed to reload video")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, video)
}

// PATCH /videos/jav-scrape accepts video ids and mode auto (filename) or skip.
// Saving settings does not enqueue a scrape.
func updateVideoJavScrapeSettingsBatch(c *gin.Context) {
	var req struct {
		IDs  []int64 `json:"ids" binding:"required,min=1,dive,gt=0"`
		Mode string  `json:"mode" binding:"required,oneof=auto skip"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "批量刮削设置无效", "Invalid bulk scrape settings")
		return
	}
	count, err := dbpkg.Default().UpdateVideoJavScrapeSettingsBatch(c.Request.Context(), req.IDs, req.Mode == "skip")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		respondLocalizedError(c, http.StatusNotFound, "部分视频已不存在，未保存任何修改", "Some selected videos no longer exist. No changes were saved.")
		return
	}
	if err != nil {
		logging.Error("update video scrape settings batch: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "批量保存刮削设置失败", "Failed to save bulk scrape settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": count})
}

func updateVideoJavScrapeSettings(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return
	}

	var req videoJavScrapeSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "刮削设置请求无效", "Invalid scrape settings request")
		return
	}
	override, ok := normalizeVideoJavScrapeOverride(req)
	if !ok {
		respondLocalizedError(c, http.StatusBadRequest, "JAV 刮削设置无效", "Invalid JAV scrape settings")
		return
	}

	video, err := dbpkg.Default().UpdateVideoJavScrapeOverride(c.Request.Context(), id, override)
	if err != nil {
		logging.Error("update video jav scrape settings error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "保存刮削设置失败", "Failed to save scrape settings")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, video)
}

// GET /videos/:id/jav-scrape/possible-codes accepts location_id to test a particular copy.
func getVideoJavScrapePossibleCodes(c *gin.Context) {
	id, ok := parsePositiveVideoID(c)
	if !ok {
		return
	}

	locationID, err := parseLocationIDQuery(c)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "文件位置无效", "Invalid file location")
		return
	}
	var video *models.Video
	if locationID > 0 {
		video, err = dbpkg.Default().GetVideoForLocation(c.Request.Context(), id, locationID)
	} else {
		video, err = dbpkg.Default().GetVideo(c.Request.Context(), id)
	}
	if err != nil {
		logging.Error("load video for jav scrape possible codes error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "提取番号失败", "Failed to extract JAV codes")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}

	filename := filepath.Base(filepath.FromSlash(video.Filename))
	c.JSON(http.StatusOK, videoJavPossibleCodesResponse{
		Filename:      filename,
		PossibleCodes: util.ExtractCodeFromName(filename),
	})
}

func lookupVideoJavScrape(c *gin.Context) {
	provider, ok := parseVideoJavScrapeLookupProvider(c.Query("provider"))
	if !ok {
		respondLocalizedError(c, http.StatusBadRequest, "自动填充来源无效", "Invalid autofill provider")
		return
	}
	lookupVideoJavScrapeByProvider(c, provider)
}

func lookupVideoJavScrapeByProvider(c *gin.Context, provider scrape.Provider) {
	if _, ok := parsePositiveVideoID(c); !ok {
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		respondLocalizedError(c, http.StatusBadRequest, "番号不能为空", "JAV code is required")
		return
	}

	providerLabel := videoJavScrapeLookupProviderLabel(provider)
	info, err := scrape.LookupJavByCode(c.Request.Context(), code, provider)
	if err != nil {
		if errors.Is(err, scrape.ErrNotFound) {
			respondLocalizedError(
				c,
				http.StatusNotFound,
				fmt.Sprintf("%s 中未找到对应元数据", providerLabel),
				fmt.Sprintf("%s metadata was not found", providerLabel),
			)
			return
		}
		logging.Error("lookup %s metadata code=%s: %v", provider.String(), code, err)
		respondLocalizedError(
			c,
			http.StatusInternalServerError,
			fmt.Sprintf("从 %s 获取元数据失败", providerLabel),
			fmt.Sprintf("Failed to fetch metadata from %s", providerLabel),
		)
		return
	}
	if info == nil {
		respondLocalizedError(
			c,
			http.StatusNotFound,
			fmt.Sprintf("%s 中未找到对应元数据", providerLabel),
			fmt.Sprintf("%s metadata was not found", providerLabel),
		)
		return
	}
	c.JSON(http.StatusOK, javInfoToVideoScrapeResponse(info))
}

func parseVideoJavScrapeLookupProvider(value string) (scrape.Provider, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "avmoo":
		return scrape.ProviderAvmoo, true
	case "javbus":
		return scrape.ProviderJavBus, true
	case "avsox":
		return scrape.ProviderAvsox, true
	default:
		return scrape.ProviderUnknown, false
	}
}

func videoJavScrapeLookupProviderLabel(provider scrape.Provider) string {
	switch provider {
	case scrape.ProviderAvmoo:
		return "AvMoo"
	case scrape.ProviderJavBus:
		return "JavBus"
	case scrape.ProviderAvsox:
		return "AVSOX"
	default:
		return provider.String()
	}
}

func linkVideoExistingJav(c *gin.Context) {
	id, ok := parsePositiveVideoID(c)
	if !ok {
		return
	}

	var req videoJavExistingLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "关联番号请求无效", "Invalid JAV link request")
		return
	}
	code, valid := normalizeForcedJavScrapeCode(req.Code)
	if !valid {
		respondLocalizedError(c, http.StatusBadRequest, "番号无效", "Invalid JAV code")
		return
	}
	if req.LocationID <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频位置 ID 不能为空", "Video location ID is required")
		return
	}

	loc, err := dbpkg.Default().GetActiveVideoLocation(c.Request.Context(), id, req.LocationID)
	if err != nil {
		logging.Error("load video location for existing jav link video=%d location=%d: %v", id, req.LocationID, err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频位置失败", "Failed to load video location")
		return
	}
	if loc == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频位置不存在", "Video location does not exist")
		return
	}

	javRec, err := dbpkg.Default().LinkVideoLocationsToExistingJav(c.Request.Context(), code, id)
	if err != nil {
		logging.Error("link video to existing jav failed video=%d code=%s: %v", id, code, err)
		respondLocalizedError(c, http.StatusInternalServerError, "关联已有番号失败", "Failed to link existing JAV")
		return
	}
	if javRec == nil {
		respondLocalizedError(
			c,
			http.StatusNotFound,
			fmt.Sprintf("番号 %s 在 JAV 库中不存在", code),
			fmt.Sprintf("JAV code %s does not exist in the library", code),
		)
		return
	}

	video, err := dbpkg.Default().GetVideoForLocation(c.Request.Context(), id, loc.ID)
	if err != nil {
		logging.Error("existing jav link reload failed video=%d location=%d code=%s: %v", id, loc.ID, code, err)
		respondLocalizedError(c, http.StatusInternalServerError, "重新加载视频失败", "Failed to reload video")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, video)
}

func manualVideoJavScrape(c *gin.Context) {
	id, ok := parsePositiveVideoID(c)
	if !ok {
		return
	}

	var req videoJavManualScrapeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "手动刮削请求无效", "Invalid manual scrape request")
		return
	}
	info, err := manualScrapeRequestToJavInfo(req)
	if err != nil {
		messageZH := "手动刮削信息无效"
		messageEN := "Invalid manual scrape metadata"
		switch err.Error() {
		case "is_uncensored must be true, false or null":
			messageZH = "有码状态必须为未知、有码或无码"
			messageEN = "Censor state must be unknown, censored or uncensored"
		case "code is required":
			messageZH = "番号不能为空"
			messageEN = "JAV code is required"
		case "title is required":
			messageZH = "标题不能为空"
			messageEN = "Title is required"
		case "release_date is required":
			messageZH = "发行日期不能为空"
			messageEN = "Release date is required"
		case "release_date must be YYYY-MM-DD":
			messageZH = "发行日期格式必须为 YYYY-MM-DD"
			messageEN = "Release date must use the YYYY-MM-DD format"
		case "duration_min is required":
			messageZH = "时长不能为空"
			messageEN = "Duration is required"
		case "duration_min must be non-negative":
			messageZH = "时长不能为负数"
			messageEN = "Duration cannot be negative"
		}
		respondLocalizedError(c, http.StatusBadRequest, messageZH, messageEN)
		return
	}

	if req.LocationID <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频位置 ID 不能为空", "Video location ID is required")
		return
	}

	loc, err := dbpkg.Default().GetActiveVideoLocation(c.Request.Context(), id, req.LocationID)
	if err != nil {
		logging.Error("load video location for manual jav scrape video=%d location=%d: %v", id, req.LocationID, err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频位置失败", "Failed to load video location")
		return
	}
	if loc == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频位置不存在", "Video location does not exist")
		return
	}

	javRec, err := dbpkg.Default().SaveManualJavInfoAndLinkVideoLocations(c.Request.Context(), info, id)
	if err != nil {
		logging.Error("manual jav scrape save failed video=%d code=%s: %v", id, info.Code, err)
		respondLocalizedError(c, http.StatusBadRequest, "保存手动刮削信息失败", "Failed to save manual scrape metadata")
		return
	}
	if javRec == nil {
		respondLocalizedError(c, http.StatusNotFound, "未生成 JAV 元数据", "JAV metadata was not created")
		return
	}

	video, err := dbpkg.Default().GetVideoForLocation(c.Request.Context(), id, loc.ID)
	if err != nil {
		logging.Error("manual jav scrape reload failed video=%d location=%d code=%s: %v", id, loc.ID, info.Code, err)
		respondLocalizedError(c, http.StatusInternalServerError, "重新加载视频失败", "Failed to reload video")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	downloadManualJavCover(c.Request.Context(), info)
	c.JSON(http.StatusOK, video)
}

func parsePositiveVideoID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return 0, false
	}
	return id, true
}

func manualScrapeRequestToJavInfo(req videoJavManualScrapeRequest) (*scrape.JavInfo, error) {
	code := util.NormalizeJavCode(req.Code)
	if code == "" {
		return nil, errors.New("code is required")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, errors.New("title is required")
	}
	if strings.TrimSpace(req.ReleaseDate) == "" {
		return nil, errors.New("release_date is required")
	}
	releaseUnix, err := parseJavEditReleaseUnix(req.ReleaseDate)
	if err != nil {
		return nil, err
	}
	if req.DurationMin == nil {
		return nil, errors.New("duration_min is required")
	}
	durationMin := *req.DurationMin
	if durationMin < 0 {
		return nil, errors.New("duration_min must be non-negative")
	}
	var isUncensored *bool
	if err := json.Unmarshal(req.IsUncensored, &isUncensored); err != nil {
		return nil, errors.New("is_uncensored must be true, false or null")
	}
	info := &scrape.JavInfo{
		Code:         code,
		Title:        title,
		Studio:       strings.TrimSpace(req.Studio),
		Series:       strings.TrimSpace(req.Series),
		ReleaseUnix:  releaseUnix,
		DurationMin:  durationMin,
		Tags:         normalizeTextList(req.Tags),
		Actors:       normalizeTextList(req.Actors),
		CoverURL:     strings.TrimSpace(req.CoverURL),
		IsUncensored: isUncensored,
		Provider:     scrape.ProviderManualScrape,
	}
	return info, nil
}

func normalizeTextList(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func javInfoToVideoScrapeResponse(info *scrape.JavInfo) videoJavScrapeInfoResponse {
	if info == nil {
		return videoJavScrapeInfoResponse{}
	}
	return videoJavScrapeInfoResponse{
		Code:         info.Code,
		Title:        info.Title,
		Studio:       info.Studio,
		Series:       info.Series,
		ReleaseDate:  formatUnixDate(info.ReleaseUnix),
		ReleaseUnix:  info.ReleaseUnix,
		DurationMin:  info.DurationMin,
		Tags:         append([]string(nil), info.Tags...),
		Actors:       append([]string(nil), info.Actors...),
		CoverURL:     info.CoverURL,
		IsUncensored: info.IsUncensored,
	}
}

func formatUnixDate(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02")
}

func downloadManualJavCover(ctx context.Context, info *scrape.JavInfo) {
	if info == nil || strings.TrimSpace(info.Code) == "" || strings.TrimSpace(info.CoverURL) == "" {
		return
	}
	cfg := common.CurrentConfig()
	if cfg == nil || strings.TrimSpace(cfg.JavCoverDir) == "" {
		return
	}
	coverCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := cover.DownloadFromURL(coverCtx, cfg.JavCoverDir, info.Code, info.CoverURL); err != nil {
		logging.Error("manual jav cover download failed code=%s: %v", info.Code, err)
	}
}

func normalizeVideoJavScrapeOverride(req videoJavScrapeSettingsRequest) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(req.Mode)) {
	case "", "auto":
		return "", true
	case "skip":
		return models.JavScrapeOverrideSkip, true
	case "code":
		code, ok := normalizeForcedJavScrapeCode(req.Code)
		return code, ok
	default:
		return "", false
	}
}

func normalizeForcedJavScrapeCode(raw string) (string, bool) {
	code := util.NormalizeJavCode(raw)
	if code == "" || len(code) > 64 {
		return "", false
	}
	for _, r := range code {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_':
		default:
			return "", false
		}
	}
	return code, true
}

// DELETE /videos/:id/locations/:location_id optionally accepts retain_location_id.
// With that guard, a different copy of the same video must still exist before deleting the file.
func deleteVideoLocation(c *gin.Context) {
	videoID, locationID, ok := parseVideoLocationParams(c)
	if !ok {
		return
	}

	var retainID int64
	if raw, supplied := c.GetQuery("retain_location_id"); supplied {
		var err error
		retainID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || retainID <= 0 || retainID == locationID {
			respondLocalizedError(c, http.StatusBadRequest, "保留位置 ID 无效", "Invalid retained location ID")
			return
		}
	}

	if failure := deleteVideoFile(c.Request.Context(), videoID, locationID, retainID); failure != nil {
		respondLocalizedError(c, failure.status, failure.ZH, failure.EN)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

type videoDeletionFailure struct {
	status int
	ZH     string `json:"error_zh"`
	EN     string `json:"error_en"`
}

func deleteVideoFile(ctx context.Context, videoID, locationID, retainID int64) *videoDeletionFailure {
	loc, err := dbpkg.Default().GetVideoLocationForDeletion(ctx, videoID, locationID)
	if err != nil {
		logging.Error("get video location for delete error: %v", err)
		return &videoDeletionFailure{http.StatusInternalServerError, "读取视频位置失败", "Failed to load video location"}
	}
	if loc == nil {
		return &videoDeletionFailure{http.StatusNotFound, "视频位置不存在", "Video location does not exist"}
	}
	if loc.DirectoryRef.Missing {
		return &videoDeletionFailure{http.StatusConflict, "目录缺失，无法删除视频", "The directory is missing; video cannot be deleted"}
	}

	fullPath, _, err := resolveVideoPath(loc.RelativePath, loc.DirectoryRef.Path)
	if err != nil {
		return &videoDeletionFailure{http.StatusBadRequest, "视频文件路径无效", "Invalid video file path"}
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			logging.Error("stat video before delete error: %v", err)
			return &videoDeletionFailure{http.StatusInternalServerError, "读取视频文件失败", "Failed to inspect video file"}
		}
		// ENOENT can also mean a disconnected root, rather than a deleted file.
		if failure := verifyVideoDeletionRoot(loc.DirectoryRef.Path); failure != nil {
			return failure
		}
	} else if info.IsDir() {
		return &videoDeletionFailure{http.StatusBadRequest, "目标路径不是文件", "Path is not a file"}
	} else {
		// Recheck immediately before every physical deletion, not just at preview time.
		if retainID > 0 {
			if failure := verifyRetainedVideoLocation(ctx, videoID, retainID, info); failure != nil {
				return failure
			}
		}
		if err := util.MoveFileToTrash(fullPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if failure := verifyVideoDeletionRoot(loc.DirectoryRef.Path); failure != nil {
					return failure
				}
			} else {
				logging.Error("delete video file error: %v", err)
				return &videoDeletionFailure{http.StatusInternalServerError, "删除视频文件失败", "Failed to delete video file"}
			}
		}
	}

	if err := dbpkg.Default().DeleteVideoLocationsByIDs(ctx, []int64{locationID}); err != nil {
		logging.Error("delete video location record error: %v", err)
		return &videoDeletionFailure{http.StatusInternalServerError, "更新视频记录失败", "Failed to update video record"}
	}
	return nil
}

// POST /videos/locations/delete accepts explicit video/location pairs. Filesystem
// operations cannot be rolled back, so report each failure alongside deleted IDs.
func deleteVideoLocationsBatch(c *gin.Context) {
	var req struct {
		Items []struct {
			VideoID    int64 `json:"video_id" binding:"gt=0"`
			LocationID int64 `json:"location_id" binding:"gt=0"`
		} `json:"items" binding:"required,min=1,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "批量删除请求无效", "Invalid bulk deletion request")
		return
	}
	seen := make(map[int64]bool, len(req.Items))
	for _, item := range req.Items {
		if seen[item.LocationID] {
			respondLocalizedError(c, http.StatusBadRequest, "文件位置重复", "Duplicate file location")
			return
		}
		seen[item.LocationID] = true
	}
	if !disableCleanupWriteDeadline(c) {
		return
	}
	deleted := make([]int64, 0, len(req.Items))
	failed := make([]gin.H, 0)
	ctx := c.Request.Context()
	for _, item := range req.Items {
		if ctx.Err() != nil {
			return
		}
		if failure := deleteVideoFile(ctx, item.VideoID, item.LocationID, 0); failure != nil {
			failed = append(failed, gin.H{"location_id": item.LocationID, "error_zh": failure.ZH, "error_en": failure.EN})
			continue
		}
		deleted = append(deleted, item.LocationID)
	}
	c.JSON(http.StatusOK, gin.H{"deleted_location_ids": deleted, "failed": failed})
}

func parseVideoLocationParams(c *gin.Context) (int64, int64, bool) {
	videoID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || videoID <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return 0, 0, false
	}
	locationID, err := strconv.ParseInt(c.Param("location_id"), 10, 64)
	if err != nil || locationID <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频位置 ID 无效", "Invalid video location ID")
		return 0, 0, false
	}
	return videoID, locationID, true
}

func isSafeVideoFilename(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	return filepath.Base(name) == name
}

type videoPathRequest struct {
	VideoID      int64   `json:"video_id"`
	Path         string  `json:"path"`
	DirPath      string  `json:"dir_path"`
	StartTimeSec float64 `json:"start_time"`
}

type videoPlaylistItemRequest struct {
	VideoID    int64 `json:"video_id"`
	LocationID int64 `json:"location_id"`
}

type videoPlaylistRequest struct {
	Player string                     `json:"player"`
	Items  []videoPlaylistItemRequest `json:"items"`
}

func resolveVideoPathFromBody(c *gin.Context) (string, string, error) {
	_, fullPath, dirPath, err := resolveVideoPathRequestFromBody(c)
	return fullPath, dirPath, err
}

func resolveVideoPathRequestFromBody(c *gin.Context) (videoPathRequest, string, string, error) {
	var req videoPathRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return req, "", "", errors.New("invalid payload")
	}
	if req.StartTimeSec < 0 {
		return req, "", "", errors.New("invalid start_time")
	}
	fullPath, dirPath, err := resolveVideoPath(req.Path, req.DirPath)
	return req, fullPath, dirPath, err
}

func resolveVideoPath(rawPath, rawDirPath string) (string, string, error) {
	if strings.TrimSpace(rawPath) == "" || strings.TrimSpace(rawDirPath) == "" {
		return "", "", errors.New("path and dir_path are required")
	}

	dirPath := filepath.Clean(rawDirPath)
	if dirPath == "." || !filepath.IsAbs(dirPath) {
		return "", "", errors.New("invalid dir_path")
	}

	cleanPath := filepath.Clean(filepath.FromSlash(rawPath))
	if cleanPath == "." {
		return "", "", errors.New("invalid path")
	}

	fullPath := cleanPath
	if !filepath.IsAbs(cleanPath) {
		fullPath = filepath.Join(dirPath, cleanPath)
	}

	relCheck, err := filepath.Rel(dirPath, fullPath)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return "", "", errors.New("invalid path")
	}
	return fullPath, dirPath, nil
}

func ensureVideoFileExists(c *gin.Context, fullPath string) error {
	if _, err := os.Stat(fullPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "视频文件或所在目录不存在", "Video file or directory does not exist")
			return err
		}
		logging.Error("stat stream file error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频文件失败", "Failed to inspect video file")
		return err
	}
	return nil
}

func incrementPlayCountByPath(ctx context.Context, dirPath, fullPath string) {
	if strings.TrimSpace(dirPath) == "" || strings.TrimSpace(fullPath) == "" {
		return
	}
	relPath, err := filepath.Rel(dirPath, fullPath)
	if err != nil {
		logging.Error("resolve relative path for play count: %v", err)
		return
	}
	relPath = filepath.ToSlash(filepath.Clean(relPath))
	if relPath == "." || relPath == ".." || strings.HasPrefix(relPath, "../") {
		return
	}
	if err := dbpkg.Default().IncrementVideoPlayCountByPath(ctx, dirPath, relPath); err != nil {
		logging.Error("increment play count by path error: %v", err)
	}
}

func resolvePlaybackVideoID(ctx context.Context, requestedID int64, dirPath, fullPath string) int64 {
	if requestedID > 0 {
		video, err := dbpkg.Default().GetVideo(ctx, requestedID)
		if err != nil {
			logging.Error("get playback video error: %v", err)
		} else if video != nil {
			if candidate, err := resolveVideoPrimaryPath(ctx, video); err == nil && sameCleanPath(candidate, fullPath) {
				return video.ID
			}
		}
	}

	if strings.TrimSpace(dirPath) == "" || strings.TrimSpace(fullPath) == "" {
		return 0
	}
	relPath, err := filepath.Rel(dirPath, fullPath)
	if err != nil {
		logging.Error("resolve relative path for playback video id: %v", err)
		return 0
	}
	relPath = filepath.ToSlash(filepath.Clean(relPath))
	if relPath == "." || relPath == ".." || strings.HasPrefix(relPath, "../") {
		return 0
	}
	videoID, err := dbpkg.Default().GetVideoIDByPath(ctx, dirPath, relPath)
	if err != nil {
		logging.Error("lookup playback video id by path error: %v", err)
		return 0
	}
	return videoID
}

func sameCleanPath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

const thumbnailWaitTimeout = 20 * time.Second

func getThumbnail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return
	}

	video, err := dbpkg.Default().GetVideo(c.Request.Context(), id)
	if err != nil {
		logging.Error("get screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频缩略图信息失败", "Failed to load video thumbnail information")
		return
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}

	cfg := common.CurrentConfig()
	if cfg == nil {
		respondLocalizedError(c, http.StatusInternalServerError, "应用配置尚未加载", "Application configuration is not loaded")
		return
	}
	dataDir := filepath.Dir(cfg.DatabasePath)
	if !defaultVideoThumbnailRequested(c) {
		if path, ok := customVideoCoverPath(dataDir, video); ok {
			c.File(path)
			return
		}
	}

	serveThumbnail(c, video, screenshot.GetThumbnail)
}

func serveThumbnail(c *gin.Context, video *models.Video, wait func(context.Context, *models.Video) (string, error)) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), thumbnailWaitTimeout)
	defer cancel()
	path, err := wait(ctx, video)
	if err == nil {
		c.File(path)
		return
	}
	if c.Request.Context().Err() != nil {
		return
	}
	c.Header("Cache-Control", "no-store")
	if errors.Is(err, screenshot.ErrThumbnailPending) {
		respondLocalizedError(c, http.StatusNotFound, "缩略图待后台生成", "Thumbnail is pending background generation")
		return
	}
	if errors.Is(err, screenshot.ErrNoThumbnail) {
		respondLocalizedError(c, http.StatusNotFound, "视频没有可用的缩略图时间点", "No thumbnail timestamp is available for this video")
		return
	}
	c.Header("Retry-After", "3")
	respondLocalizedError(c, http.StatusServiceUnavailable, "视频缩略图暂不可用，请稍后重试", "Video thumbnail is temporarily unavailable; retry shortly")
}

func defaultVideoThumbnailRequested(c *gin.Context) bool {
	return c.Query("default") == "1"
}

func updateVideoCover(c *gin.Context) {
	var req videoCoverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "更新视频封面请求无效", "Invalid video cover update request")
		return
	}

	name := filepath.Base(strings.TrimSpace(req.ScreenshotName))
	if !isScreenshotImageName(name) || name != strings.TrimSpace(req.ScreenshotName) {
		respondLocalizedError(c, http.StatusBadRequest, "截图文件名无效", "Invalid screenshot filename")
		return
	}

	id, screenshotDir, ok := resolveVideoScreenshotDir(c)
	if !ok {
		return
	}
	screenshotPath := filepath.Join(screenshotDir, name)
	if _, err := os.Stat(screenshotPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "用于封面的截图不存在", "The screenshot selected as cover does not exist")
			return
		}
		logging.Error("stat video cover screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取封面截图失败", "Failed to inspect the cover screenshot")
		return
	}

	updated, err := dbpkg.Default().UpdateVideoCoverScreenshotName(c.Request.Context(), id, name)
	if err != nil {
		logging.Error("update video cover error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "保存视频封面失败", "Failed to save video cover")
		return
	}
	if updated == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, updated)
}

func resetVideoCover(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return
	}
	updated, err := dbpkg.Default().UpdateVideoCoverScreenshotName(c.Request.Context(), id, "")
	if err != nil {
		logging.Error("reset video cover error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "恢复默认视频封面失败", "Failed to restore the default video cover")
		return
	}
	if updated == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return
	}
	c.JSON(http.StatusOK, updated)
}

func listVideoScreenshots(c *gin.Context) {
	id, screenshotDir, ok := resolveVideoScreenshotDir(c)
	if !ok {
		return
	}
	video, err := dbpkg.Default().GetVideo(c.Request.Context(), id)
	if err != nil {
		logging.Error("get video for screenshot cover state error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频封面状态失败", "Failed to load video cover state")
		return
	}
	coverName := ""
	if video != nil {
		coverName = strings.TrimSpace(video.CoverScreenshotName)
	}

	items, err := readVideoScreenshotInfos(id, coverName, screenshotDir)
	if err != nil {
		logging.Error("read video screenshots error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频截图失败", "Failed to load video screenshots")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func listVideosScreenshots(c *gin.Context) {
	videoIDs := parseInt64CSV(c.Query("video_id_list"))
	if len(videoIDs) == 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 列表不能为空", "Video ID list is required")
		return
	}
	if len(videoIDs) > 100 {
		respondLocalizedError(c, http.StatusBadRequest, "一次最多查询 100 个视频的截图", "At most 100 videos can be queried at once")
		return
	}
	cfg := common.CurrentConfig()
	if cfg == nil {
		respondLocalizedError(c, http.StatusInternalServerError, "应用配置尚未加载", "Application configuration is not loaded")
		return
	}

	coverNames, err := dbpkg.Default().ListVideoCoverScreenshotNames(c.Request.Context(), videoIDs)
	if err != nil {
		logging.Error("list video cover screenshot names error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频封面截图信息失败", "Failed to load video cover screenshot information")
		return
	}

	dataDir := filepath.Dir(cfg.DatabasePath)
	items := make([]videoScreenshotInfo, 0)
	for _, videoID := range videoIDs {
		coverName, exists := coverNames[videoID]
		if !exists {
			continue
		}
		screenshotDir := filepath.Join(
			dataDir,
			"video",
			strconv.FormatInt(videoID, 10),
			"screenshot",
		)
		videoItems, err := readVideoScreenshotInfos(videoID, coverName, screenshotDir)
		if err != nil {
			logging.Error("read video screenshots error (video_id=%d): %v", videoID, err)
			respondLocalizedError(c, http.StatusInternalServerError, "加载视频截图失败", "Failed to load video screenshots")
			return
		}
		items = append(items, videoItems...)
	}

	c.JSON(http.StatusOK, gin.H{"items": items})
}

func readVideoScreenshotInfos(id int64, coverName, screenshotDir string) ([]videoScreenshotInfo, error) {
	entries, err := os.ReadDir(screenshotDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []videoScreenshotInfo{}, nil
		}
		return nil, fmt.Errorf("read screenshot directory: %w", err)
	}

	items := make([]videoScreenshotInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !isScreenshotImageName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			logging.Error("stat video screenshot error: %v", err)
			continue
		}
		name := entry.Name()
		imageURL := "/videos/" + strconv.FormatInt(id, 10) + "/screenshots/" + url.PathEscape(name)
		imageURL += "?mtime=" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
		items = append(items, videoScreenshotInfo{
			VideoID:    id,
			Name:       name,
			URL:        imageURL,
			Size:       info.Size(),
			ModifiedAt: info.ModTime(),
			IsCover:    name == coverName,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ModifiedAt.Before(items[j].ModifiedAt)
	})

	return items, nil
}

func createVideoScreenshot(c *gin.Context) {
	video, fullPath, _, err := resolveVideoStreamTarget(c)
	if err != nil {
		respondPlaybackError(c, err)
		return
	}
	cfg := common.CurrentConfig()
	if cfg == nil {
		respondLocalizedError(c, http.StatusInternalServerError, "应用配置尚未加载", "Application configuration is not loaded")
		return
	}

	var req struct {
		Second float64 `json:"second"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondLocalizedError(c, http.StatusBadRequest, "创建视频截图请求无效", "Invalid video screenshot request")
		return
	}
	if req.Second < 0 {
		respondLocalizedError(c, http.StatusBadRequest, "截图时间不能为负数", "Screenshot time cannot be negative")
		return
	}
	if video.DurationSec > 0 && req.Second > float64(video.DurationSec)+1 {
		respondLocalizedError(c, http.StatusBadRequest, "截图时间超出视频时长", "Screenshot time exceeds the video duration")
		return
	}

	dataDir := filepath.Dir(cfg.DatabasePath)
	screenshotDir := filepath.Join(dataDir, "video", strconv.FormatInt(video.ID, 10), "screenshot")
	name := playbackScreenshotName(req.Second)
	screenshotPath := filepath.Join(screenshotDir, name)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	if err := screenshot.CaptureFile(ctx, fullPath, req.Second, screenshotPath); err != nil {
		logging.Error("create video screenshot error: %v", err)
		if strings.Contains(err.Error(), "ffmpeg not found") || strings.Contains(err.Error(), "mpv not found") {
			respondLocalizedError(c, http.StatusServiceUnavailable, "缺少截图所需的 FFmpeg 或 MPV 组件", "FFmpeg or MPV required for screenshots was not found")
			return
		}
		respondLocalizedError(c, http.StatusInternalServerError, "创建视频截图失败", "Failed to create video screenshot")
		return
	}

	info, err := os.Stat(screenshotPath)
	if err != nil {
		logging.Error("stat created video screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取新建的视频截图失败", "Failed to inspect the created video screenshot")
		return
	}
	imageURL := "/videos/" + strconv.FormatInt(video.ID, 10) + "/screenshots/" + url.PathEscape(name)
	imageURL += "?mtime=" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
	c.JSON(http.StatusCreated, videoScreenshotInfo{
		VideoID:    video.ID,
		Name:       name,
		URL:        imageURL,
		Size:       info.Size(),
		ModifiedAt: info.ModTime(),
	})
}

func getVideoScreenshot(c *gin.Context) {
	_, screenshotDir, ok := resolveVideoScreenshotDir(c)
	if !ok {
		return
	}

	name := filepath.Base(strings.TrimSpace(c.Param("name")))
	if !isScreenshotImageName(name) || name != strings.TrimSpace(c.Param("name")) {
		respondLocalizedError(c, http.StatusBadRequest, "截图文件名无效", "Invalid screenshot filename")
		return
	}

	screenshotPath := filepath.Join(screenshotDir, name)
	if _, err := os.Stat(screenshotPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "视频截图不存在", "Video screenshot does not exist")
			return
		}
		logging.Error("stat video screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "读取视频截图失败", "Failed to inspect video screenshot")
		return
	}

	c.File(screenshotPath)
}

func deleteVideoScreenshot(c *gin.Context) {
	id, screenshotDir, ok := resolveVideoScreenshotDir(c)
	if !ok {
		return
	}

	name := filepath.Base(strings.TrimSpace(c.Param("name")))
	if !isScreenshotImageName(name) || name != strings.TrimSpace(c.Param("name")) {
		respondLocalizedError(c, http.StatusBadRequest, "截图文件名无效", "Invalid screenshot filename")
		return
	}

	screenshotPath := filepath.Join(screenshotDir, name)
	if err := util.MoveFileToTrash(screenshotPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			respondLocalizedError(c, http.StatusNotFound, "视频截图不存在", "Video screenshot does not exist")
			return
		}
		logging.Error("delete video screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "删除视频截图失败", "Failed to delete video screenshot")
		return
	}

	if err := dbpkg.Default().ClearVideoCoverScreenshotNameIfMatch(c.Request.Context(), id, name); err != nil {
		logging.Error("clear deleted video cover screenshot error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "更新视频封面状态失败", "Failed to update video cover state")
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func resolveVideoScreenshotDir(c *gin.Context) (int64, string, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondLocalizedError(c, http.StatusBadRequest, "视频 ID 无效", "Invalid video ID")
		return 0, "", false
	}

	video, err := dbpkg.Default().GetVideo(c.Request.Context(), id)
	if err != nil {
		logging.Error("get video for screenshots error: %v", err)
		respondLocalizedError(c, http.StatusInternalServerError, "加载视频截图信息失败", "Failed to load video screenshot information")
		return 0, "", false
	}
	if video == nil {
		respondLocalizedError(c, http.StatusNotFound, "视频不存在", "Video does not exist")
		return 0, "", false
	}
	cfg := common.CurrentConfig()
	if cfg == nil {
		respondLocalizedError(c, http.StatusInternalServerError, "应用配置尚未加载", "Application configuration is not loaded")
		return 0, "", false
	}

	dataDir := filepath.Dir(cfg.DatabasePath)
	return id, filepath.Join(dataDir, "video", strconv.FormatInt(id, 10), "screenshot"), true
}

func playbackScreenshotName(second float64) string {
	totalMillis := int64(second*1000 + 0.5)
	if totalMillis < 0 {
		totalMillis = 0
	}
	totalSeconds := totalMillis / 1000
	millis := totalMillis % 1000
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60
	if millis > 0 {
		return fmt.Sprintf("mpv_%02d-%02d-%02d.%03d.jpg", hours, minutes, seconds, millis)
	}
	return fmt.Sprintf("mpv_%02d-%02d-%02d.jpg", hours, minutes, seconds)
}

func isScreenshotImageName(name string) bool {
	if strings.TrimSpace(name) == "" || filepath.Base(name) != name {
		return false
	}
	if !strings.HasPrefix(name, "mpv_") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}

func customVideoCoverPath(dataDir string, video *models.Video) (string, bool) {
	if video == nil || video.ID <= 0 {
		return "", false
	}
	name := strings.TrimSpace(video.CoverScreenshotName)
	if !isScreenshotImageName(name) {
		return "", false
	}
	screenshotPath := filepath.Join(dataDir, "video", strconv.FormatInt(video.ID, 10), "screenshot", name)
	if _, err := os.Stat(screenshotPath); err != nil {
		return "", false
	}
	return screenshotPath, true
}
