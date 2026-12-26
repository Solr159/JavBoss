import { useStore } from '@/store'
import { useCallback, useLayoutEffect, useEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import QueuePlayNextRoundedIcon from '@mui/icons-material/QueuePlayNextRounded'
import SkipPreviousRoundedIcon from '@mui/icons-material/SkipPreviousRounded'
import SkipNextRoundedIcon from '@mui/icons-material/SkipNextRounded'
import PlaybackPlaylist from '@/features/playback/components/PlaybackPlaylist'
import SubtitleOffsetSettings from '@/features/playback/components/SubtitleOffsetSettings'
import usePlayerPanels from '@/features/playback/hooks/usePlayerPanels'
import usePlaybackScreenshots, {
  currentScreenshot,
} from '@/features/playback/hooks/usePlaybackScreenshots'
import PlaybackScreenshots from '@/features/playback/components/PlaybackScreenshots'
import PhotoLibraryRoundedIcon from '@mui/icons-material/PhotoLibraryRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import CircularProgress from '@mui/material/CircularProgress'
import videojs from 'video.js'
import zhCN from 'video.js/dist/lang/zh-CN.json'
import 'video.js/dist/video-js.css'
import '@/features/playback/components/PlayerModal.css'
import { createVideoScreenshot, fetchPlaybackInfo } from '@/features/video/api'
import { getVideoDisplayName } from '@/utils/display'
import {
  PLAYER_HOTKEY_ACTIONS,
  formatPlayerHotkeyKey,
  normalizePlayerHotkeyKey,
  parsePlayerHotkeys,
} from '@/utils/playerHotkeys'
import { zh } from '@/utils/i18n'
import AppModal from '@/shared/ui/AppModal'
import { getErrorMessage } from '@/utils/errors'
import { selectPlaybackSource, startBrowserPlayback } from '@/utils/browserPlayback'
import { startWatchTracking } from '@/features/playback/watchTime'
import { createBrowserResume } from '@/features/playback/browserResume'
import { startSubtitleLoading } from '@/features/playback/subtitles'
import { registerSubtitleMenu } from '@/features/playback/subtitleMenu'
import { registerTimeDisplay } from '@/features/playback/timeDisplay'
import { registerPreviewDisplay } from '@/features/playback/previewDisplay'
import {
  createPlaybackSession,
  reportPlaybackSession,
  resolveVideoSubtitle,
  fetchVideoSubtitleSettings,
} from '@/features/playback/api'
import { fetchTools } from '@/features/settings/api'

registerSubtitleMenu(videojs)
registerTimeDisplay(videojs)
registerPreviewDisplay(videojs)

const VOLUME_STORAGE_KEY = 'javboss.player.volume'
const SUBTITLE_RESULT_DURATION_MS = 3000

function formatSignedAmount(amount) {
  return amount > 0 ? `+${amount}` : String(amount)
}

export default function PlayerModal({
  video,
  playlist = [],
  currentIndex = 0,
  onSelectVideo,
  startTime = null,
  resumePlayback = true,
  subtitleEnabled = false,
  onClose,
  hotkeys = null,
  showHotkeyHint = true,
}) {
  const isOpen = Boolean(video)
  const [player, setPlayer] = useState(null)
  const activePlaybackRef = useRef(null)
  const stopSourceRef = useRef(null)
  const stopSubtitlesRef = useRef(null)
  const [videoContainer, setVideoContainer] = useState(null)
  const onEndedRef = useRef(null)
  const panelActions = useRef({})
  const onCloseRef = useRef(onClose)
  const hotkeyMapRef = useRef(new Map())
  const screenshotInFlightRef = useRef(false)
  const screenshotNoticeTimerRef = useRef(null)
  const [playbackInfo, setPlaybackInfo] = useState(null)
  const [playbackError, setPlaybackError] = useState('')
  const [subtitleStatus, setSubtitleStatus] = useState('')
  const [subtitleRevision, setSubtitleRevision] = useState(0)
  const [subtitleSettingsHost, setSubtitleSettingsHost] = useState(null)
  const [subtitleSettingsOpen, setSubtitleSettingsOpen] = useState(false)
  const [loadingPlayback, setLoadingPlayback] = useState(false)
  const [startupFinishedVideo, setStartupFinishedVideo] = useState(null)
  const [screenshotNotice, setScreenshotNotice] = useState('')
  const [hotkeyHintVisible, setHotkeyHintVisible] = useState(false)
  const normalizedHotkeys = useMemo(() => parsePlayerHotkeys(hotkeys), [hotkeys])
  const captureKeys = useMemo(
    () =>
      normalizedHotkeys
        .filter((item) => item.action === PLAYER_HOTKEY_ACTIONS.SCREENSHOT)
        .map((item) => formatPlayerHotkeyKey(item.key)),
    [normalizedHotkeys]
  )
  const hotkeyHintLines = useMemo(() => {
    const lines = normalizedHotkeys
      .filter((item) => item.action !== PLAYER_HOTKEY_ACTIONS.SCREENSHOT)
      .map((item) => {
        const key = formatPlayerHotkeyKey(item.key)
        const amount = formatSignedAmount(item.amount)
        if (item.action === PLAYER_HOTKEY_ACTIONS.SEEK) {
          return zh(`${key}：进度 ${amount} 秒`, `${key}: Seek ${amount} seconds`)
        }
        return zh(`${key}：音量 ${amount}%`, `${key}: Volume ${amount}%`)
      })
    lines.push(zh('空格：暂停/继续', 'Space: Pause/Resume'))
    lines.push(zh('ESC：退出播放器', 'ESC: Close player'))
    lines.push(zh('1：展开/收起播放列表', '1: Toggle playlist'))
    lines.push(
      zh('2：展开/收起视频截图', '2: Toggle screenshots'),
      '',
      ...captureKeys.map((key) => key + zh('：截图', ': Screenshot')),
      zh('3：跳转到上一张截图', '3: Jump to previous screenshot'),
      zh('4：跳转到下一张截图', '4: Jump to next screenshot'),
      zh('右键点击截图：删除截图', 'Right-click a screenshot to delete it'),
      '',
      zh('Tab：显示/隐藏快捷键提示', 'Tab: Toggle shortcut hints'),
      zh(
        '你可在「设置 → 播放器 → 网页播放器」里关闭此信息显示',
        'You can hide this message under Settings → Player → Web Player.'
      )
    )
    return lines
  }, [normalizedHotkeys, captureKeys])
  const selectedSource = useMemo(() => {
    if (playbackInfo?.video !== video) return null
    return selectPlaybackSource(playbackInfo, document.createElement('video'))
  }, [playbackInfo, video])

  const shots = usePlaybackScreenshots(selectedSource?.src ? video.id : null, player)
  const panels = usePlayerPanels(isOpen, playlist.length > 1, shots.items.length > 0)
  const { playerWindow, fullscreen } = panels
  useEffect(() => {
    onEndedRef.current = () => {
      if (currentIndex + 1 < playlist.length) onSelectVideo?.(currentIndex + 1)
    }
  }, [currentIndex, playlist.length, onSelectVideo])

  useEffect(() => {
    setHotkeyHintVisible(isOpen && showHotkeyHint)
  }, [isOpen, showHotkeyHint])

  const showNotice = useCallback((playback, message, duration = 1600) => {
    if (!playback || activePlaybackRef.current !== playback) return
    clearTimeout(screenshotNoticeTimerRef.current)
    setScreenshotNotice(message)
    screenshotNoticeTimerRef.current = window.setTimeout(() => setScreenshotNotice(''), duration)
  }, [])

  function seekShot(index) {
    const playback = activePlaybackRef.current
    if (!playback || playback.video !== video || !player || player.isDisposed()) return
    if (shots.items[index]) player.currentTime(shots.items[index].second)
    else
      showNotice(
        playback,
        index < 0
          ? zh('没有上一张截图', 'No previous screenshot')
          : zh('没有下一张截图', 'No next screenshot')
      )
  }
  async function deleteShot(item) {
    const playback = activePlaybackRef.current
    try {
      await useStore.getState().deleteVideoScreenshot(video.id, item)
      if (activePlaybackRef.current === playback) shots.refresh()
    } catch {
      showNotice(playback, zh('删除截图失败', 'Failed to delete screenshot'))
    }
  }

  useLayoutEffect(() => {
    panelActions.current = {
      1: panels.toggleList,
      2: panels.toggleShots,
      3: () => seekShot(currentScreenshot(shots.items, player.currentTime()) - 1),
      4: () => seekShot(currentScreenshot(shots.items, player.currentTime()) + 1),
      Tab: () => setHotkeyHintVisible((visible) => !visible),
      captured: () => {
        shots.refresh()
        if (!shots.items.length && !panels.shots && fullscreen) panels.toggleShots()
      },
      fullscreen: panels.changeFullscreen,
    }
  })

  useEffect(() => {
    hotkeyMapRef.current = new Map(normalizedHotkeys.map((item) => [item.key, item]))
  }, [normalizedHotkeys])

  useEffect(() => {
    onCloseRef.current = onClose
  }, [onClose])

  useEffect(() => {
    return () => {
      if (screenshotNoticeTimerRef.current !== null) {
        window.clearTimeout(screenshotNoticeTimerRef.current)
        screenshotNoticeTimerRef.current = null
      }
    }
  }, [video?.id, video?.location_id])

  useEffect(() => {
    if (!video?.id) {
      setPlaybackInfo(null)
      setPlaybackError('')
      setLoadingPlayback(false)
      setScreenshotNotice('')
      return
    }

    let cancelled = false
    setLoadingPlayback(true)
    setPlaybackError('')
    setPlaybackInfo(null)
    setScreenshotNotice('')

    fetchPlaybackInfo(video.id, { locationId: video.location_id })
      .then((info) => {
        if (cancelled) return
        setPlaybackInfo({ ...info, video })
      })
      .catch((err) => {
        if (cancelled) return
        const message = getErrorMessage(err)
        setPlaybackError(message)
        setPlaybackInfo({ video, sources: [] })
      })
      .finally(() => {
        if (cancelled) return
        setLoadingPlayback(false)
      })

    return () => {
      cancelled = true
    }
  }, [video])

  useEffect(() => {
    if (!isOpen || !videoContainer) return

    // Video.js removes its element on dispose; let React own only the container.
    const videoElement = document.createElement('video-js')
    videoElement.classList.add('video-js', 'vjs-big-play-centered', 'h-full', 'w-full')
    videoElement.setAttribute('playsinline', '')
    videoContainer.appendChild(videoElement)
    const player = videojs(videoElement, {
      language: 'zh-CN',
      languages: { 'zh-cn': zhCN },
      persistTextTrackSettings: true,
      textTrackSettings: { componentClass: 'JavBossTextTrackSettings' },
      playbackRates: [0.5, 0.75, 1, 1.25, 1.5, 2],
      controlBar: {
        children: [
          'playToggle',
          'skipBackward',
          'skipForward',
          'volumePanel',
          'currentTimeDisplay',
          'timeDivider',
          'durationDisplay',
          'subsCapsButton',
          'progressControl',
          'liveDisplay',
          'seekToLive',
          'customControlSpacer',
          'playbackRateMenuButton',
          'chaptersButton',
          'descriptionsButton',
          'audioTrackButton',
          'pictureInPictureToggle',
          'fullscreenToggle',
        ],
        progressControl: {
          componentClass: 'JavBossPreviewProgressControl',
          seekBar: {
            playProgressBar: { timeTooltip: false },
            mouseTimeDisplay: {
              componentClass: 'JavBossPreviewDisplay',
              timeTooltip: { componentClass: 'JavBossPreviewTimeTooltip' },
            },
          },
        },
        subsCapsButton: { componentClass: 'JavBossSubtitleButton' },
        currentTimeDisplay: { componentClass: 'JavBossCurrentTimeDisplay' },
        remainingTimeDisplay: false,
      },
      controls: false,
      autoplay: false,
      preload: 'auto',
      errorDisplay: false,
    })

    setPlayer(player)
    const playerEl = player.el()
    const subtitleSettings = player.getChild('textTrackSettings')
    // Put React's per-video setting inside the native dialog, so it shares
    // Video.js's fullscreen container, scrolling and keyboard handling.
    const settingsHost = document.createElement('div')
    settingsHost.className = 'player-subtitle-offset-settings-host'
    // Keep Video.js's global style controls separate from per-video offsets.
    subtitleSettings.contentEl().appendChild(settingsHost)
    setSubtitleSettingsHost(settingsHost)
    subtitleSettings.on('modalopen', () => setSubtitleSettingsOpen(true))
    subtitleSettings.on('modalclose', () => setSubtitleSettingsOpen(false))
    // The native dialog has no outside-click option. Consume the click before
    // it reaches playback controls, then use its normal close behavior.
    const closeSubtitleSettingsOutside = (event) => {
      if (!subtitleSettings.opened() || subtitleSettings.el().contains(event.target)) return
      event.preventDefault()
      event.stopPropagation()
      subtitleSettings.close()
    }
    playerEl.addEventListener('click', closeSubtitleSettingsOutside, true)
    const savedVolume = (() => {
      try {
        const raw = localStorage.getItem(VOLUME_STORAGE_KEY)
        if (raw == null) return null
        const value = Number.parseFloat(raw)
        return Number.isFinite(value) ? value : null
      } catch {
        return null
      }
    })()

    if (savedVolume != null) {
      player.volume(Math.min(1, Math.max(0, savedVolume)))
    }

    const seekBy = (offsetSeconds) => {
      if (!activePlaybackRef.current) return
      const current = player.currentTime() || 0
      const duration = player.duration()
      let next = current + offsetSeconds
      if (Number.isFinite(duration)) {
        next = Math.min(Math.max(0, next), duration)
      } else {
        next = Math.max(0, next)
      }
      player.currentTime(next)
    }

    const adjustVolume = (delta) => {
      const current = player.volume()
      const next = Math.min(1, Math.max(0, current + delta))
      player.volume(next)
    }

    const captureScreenshot = () => {
      const playback = activePlaybackRef.current
      if (!playback || screenshotInFlightRef.current) return
      const { video, locationId } = playback
      const second = Math.max(0, Number(player.currentTime()) || 0)
      screenshotInFlightRef.current = true
      showNotice(playback, zh('已截图', 'Screenshot taken'))
      createVideoScreenshot(video.id, { second, locationId })
        .then(() => {
          if (activePlaybackRef.current === playback) panelActions.current.captured()
        })
        .catch((err) => {
          console.error(zh('截图失败', 'Failed to capture screenshot'), err)
          showNotice(playback, zh('截图失败', 'Screenshot failed'), 3000)
        })
        .finally(() => {
          screenshotInFlightRef.current = false
        })
    }

    const handleKeyDown = (event) => {
      if (subtitleSettings.opened()) return
      const target = event.target
      if (
        target instanceof Element &&
        (target.isContentEditable ||
          target.closest('input, textarea, select, [contenteditable="true"]'))
      ) {
        return
      }
      const key = normalizePlayerHotkeyKey(event.key || '')
      const configured = hotkeyMapRef.current.get(key)
      const markHandled = () => {
        event.preventDefault()
        event.stopPropagation()
      }
      if (
        configured &&
        (configured.action === PLAYER_HOTKEY_ACTIONS.SEEK ||
          configured.action === PLAYER_HOTKEY_ACTIONS.VOLUME ||
          configured.action === PLAYER_HOTKEY_ACTIONS.SCREENSHOT)
      ) {
        markHandled()
        if (configured.action === PLAYER_HOTKEY_ACTIONS.SEEK) {
          seekBy(configured.amount)
        } else if (configured.action === PLAYER_HOTKEY_ACTIONS.VOLUME) {
          adjustVolume(configured.amount / 100)
        } else if (configured.action === PLAYER_HOTKEY_ACTIONS.SCREENSHOT) {
          captureScreenshot()
        }
        return
      }
      if (
        ['1', '2', '3', '4', 'Tab'].includes(key) &&
        !event.ctrlKey &&
        !event.altKey &&
        !event.metaKey &&
        !event.shiftKey
      ) {
        markHandled()
        if (!event.repeat || key === '3' || key === '4') panelActions.current[key]()
        return
      }
      switch (key) {
        case ' ':
        case 'Spacebar': {
          markHandled()
          if (!activePlaybackRef.current) return
          if (player.paused()) {
            player.play()
          } else {
            player.pause()
          }
          break
        }
        case 'Escape':
          markHandled()
          onCloseRef.current?.()
          break
        default:
          return
      }
    }

    const focusPlayer = () => {
      playerEl?.focus({ preventScroll: true })
    }

    if (playerEl && !playerEl.hasAttribute('tabindex')) {
      playerEl.setAttribute('tabindex', '-1')
    }

    window.addEventListener('keydown', handleKeyDown, true)

    const handleVolumeChange = () => {
      try {
        localStorage.setItem(VOLUME_STORAGE_KEY, String(player.volume()))
      } catch {
        return
      }
    }

    const handleFullscreen = () => {
      panelActions.current.fullscreen(player.isFullscreen())
      focusPlayer()
    }
    player.ready(focusPlayer)
    player.on('fullscreenchange', handleFullscreen)
    player.on('volumechange', handleVolumeChange)

    return () => {
      // Stop per-video work before disposing the shared player, including on unmount.
      stopSourceRef.current?.()
      setSubtitleSettingsOpen(false)
      setSubtitleSettingsHost((current) => (current === settingsHost ? null : current))
      window.removeEventListener('keydown', handleKeyDown, true)
      playerEl.removeEventListener('click', closeSubtitleSettingsOutside, true)
      player.off('fullscreenchange', handleFullscreen)
      player.off('volumechange', handleVolumeChange)
      player.dispose()
      setPlayer((current) => (current === player ? null : current))
    }
  }, [isOpen, videoContainer, showNotice])

  useEffect(() => {
    if (!player || player.isDisposed() || loadingPlayback || !video || !selectedSource?.src) return

    const playback = {
      video,
      locationId: playbackInfo.location_id || video.location_id,
    }
    activePlaybackRef.current = playback
    const previewDisplay = player
      .getChild('controlBar')
      .getChild('progressControl')
      .getChild('seekBar')
      .getChild('mouseTimeDisplay')
    previewDisplay?.setSource({
      id: video.id,
      locationId: playback.locationId,
    })
    setStartupFinishedVideo(null)
    const finishStartup = () => {
      if (activePlaybackRef.current === playback) setStartupFinishedVideo(video)
    }
    player.on('playing', finishStartup)
    player.controls(true)
    // startBrowserPlayback restores the position before requesting playback.
    player.autoplay(false)
    const stopWatchTracking = startWatchTracking(player, {
      create: () => createPlaybackSession(video.id, playback.locationId),
      report: (session, total) => reportPlaybackSession(video.id, session, total),
    })
    const resume = createBrowserResume({
      videoId: video.id,
      locationId: playback.locationId,
      enabled: resumePlayback,
    })
    const hasExplicitStart = startTime != null && Number.isFinite(Number(startTime))
    const stopPlayback = startBrowserPlayback(
      player,
      selectedSource,
      playbackInfo.sources.find((source) => source.kind === 'hls'),
      hasExplicitStart ? startTime : resume.position,
      (error) => {
        if (activePlaybackRef.current !== playback) return
        const message = error.message || zh('视频播放失败', 'Video playback failed')
        setPlaybackError(message)
      },
      {
        resume: !hasExplicitStart,
        onPosition: resume.record,
        onEnded: resume.complete,
        onAutoplayBlocked: finishStartup,
        beforeTranscode: async () => {
          const tools = await fetchTools()
          if (!tools.ffmpeg?.installed && !tools.ffmpeg?.upgrade_available) {
            throw new Error(
              zh(
                '此视频需要转码播放，但尚未安装 FFmpeg。请前往「设置 → 工具」下载 FFmpeg，安装完成后重新打开视频。',
                'This video requires transcoding, but FFmpeg is not installed. Download FFmpeg in Settings → Tools, then reopen the video after installation.'
              )
            )
          }
        },
      }
    )
    window.addEventListener('pagehide', resume.flush)
    const handleEnded = () => onEndedRef.current?.()
    player.on('ended', handleEnded)

    const stop = () => {
      if (activePlaybackRef.current !== playback) return
      activePlaybackRef.current = null
      previewDisplay?.setSource(null)
      stopSourceRef.current = null
      player.getChild('textTrackSettings')?.close()
      stopSubtitlesRef.current?.()
      stopWatchTracking()
      stopPlayback()
      resume.flush()
      window.removeEventListener('pagehide', resume.flush)
      player.off('ended', handleEnded)
      player.off('playing', finishStartup)
      player.autoplay(false)
      player.pause()
      player.controls(false)
      // Unload the old source and its handler even if the next info request fails.
      // reset() keeps the player/fullscreen container but resets audio and rate settings.
      const volume = player.volume()
      const muted = player.muted()
      const playbackRate = player.playbackRate()
      player.reset()
      player.volume(volume)
      player.muted(muted)
      player.playbackRate(playbackRate)
    }
    stopSourceRef.current = stop
    return stop
  }, [player, video, startTime, resumePlayback, selectedSource, playbackInfo, loadingPlayback])

  // Reload only the subtitle track after an offset change, preserving playback.
  useEffect(() => {
    setSubtitleStatus('')
    const playback = activePlaybackRef.current
    if (!playback || playback.video !== video || player?.isDisposed()) return
    let resultTimer = null
    const stopLoading = startSubtitleLoading(player, {
      autoDownload: subtitleEnabled,
      getSettings: (signal) => fetchVideoSubtitleSettings(video.id, signal),
      saveSelection: (track) => useStore.getState().saveSubtitleSettings(video.id, { track }),
      // Always ask for existing subtitles; the server gates online downloads.
      resolve: (signal, manual, options) =>
        resolveVideoSubtitle(video.id, playback.locationId, signal, manual, options),
      onStatus: (status) => {
        if (activePlaybackRef.current !== playback) return
        window.clearTimeout(resultTimer)
        setSubtitleStatus(status)
        if (status && status !== 'searching' && status !== 'disabled') {
          resultTimer = window.setTimeout(() => {
            if (activePlaybackRef.current === playback) setSubtitleStatus('')
          }, SUBTITLE_RESULT_DURATION_MS)
        }
      },
    })
    const stop = () => {
      window.clearTimeout(resultTimer)
      stopLoading()
    }
    stopSubtitlesRef.current = stop
    return () => {
      stop()
      if (stopSubtitlesRef.current === stop) stopSubtitlesRef.current = null
    }
  }, [
    player,
    video,
    subtitleEnabled,
    subtitleRevision,
    selectedSource,
    playbackInfo,
    loadingPlayback,
    startTime,
    resumePlayback,
  ])

  if (!video) return null

  const playerEl = player && !player.isDisposed() ? player.el() : null
  const controlBar = playerEl && player.getChild('controlBar').el()
  const leftPanel = panels.list && (
    <PlaybackPlaylist
      items={playlist.length ? playlist : [video]}
      currentIndex={currentIndex}
      onSelect={onSelectVideo}
      resize={panels.list}
    />
  )
  const rightPanel = panels.shots && (
    <PlaybackScreenshots
      shots={shots}
      resize={panels.shots}
      captureKey={captureKeys.join(' / ')}
      onSeek={seekShot}
      onDelete={deleteShot}
    />
  )
  const displayName = getVideoDisplayName(video)
  const startupPending =
    !playbackError &&
    (loadingPlayback ||
      playbackInfo?.video !== video ||
      (selectedSource?.src && startupFinishedVideo !== video))
  const loadingOverlay = startupPending ? (
    <div
      data-player-loading
      role="status"
      className="player-loading absolute inset-0 z-20 flex flex-col items-center justify-center gap-4 text-sm text-slate-300"
    >
      <CircularProgress size={28} thickness={3} color="inherit" aria-hidden="true" />
      {zh('正在加载视频…', 'Loading video...')}
    </div>
  ) : null
  const subtitleStatusText =
    {
      searching: zh('正在查找字幕…', 'Finding subtitles...'),
      ready: zh('字幕已加载', 'Subtitles loaded'),
      existing: zh('检测到已有字幕', 'Existing subtitles detected'),
      not_found: zh('未找到中文字幕', 'No Chinese subtitles found'),
      ambiguous: zh('无法自动匹配字幕', 'Cannot match subtitles automatically'),
      error: zh('字幕下载失败', 'Subtitle download failed'),
      settings_error: zh('字幕选择保存失败', 'Could not save subtitle selection'),
    }[subtitleStatus] || ''

  return (
    <AppModal
      ariaLabel={displayName || zh('视频播放', 'Video playback')}
      backdropColor="rgba(3, 7, 18, 0.78)"
      backdropBlur="6px"
      contentClassName="player-window"
      contentProps={{ style: playerWindow.style, ...playerWindow.pointerProps }}
      onClose={onClose}
      closeDisabled={subtitleSettingsOpen}
      zIndex={1700}
    >
      <div className="flex h-full min-h-0 flex-col p-2">
        <header
          className="player-header flex min-w-0 shrink-0 cursor-move touch-none select-none items-center gap-2"
          onPointerDown={playerWindow.onMoveStart}
          title={zh('拖动标题栏移动播放器', 'Drag the title bar to move the player')}
        >
          <h2
            className="min-w-0 flex-1 truncate text-xs font-semibold leading-4"
            title={displayName}
          >
            {displayName}
          </h2>
          {playlist.length > 1 ? (
            <>
              <button
                type="button"
                aria-label={zh('上一个视频', 'Previous video')}
                title={zh('上一个视频', 'Previous video')}
                disabled={currentIndex === 0}
                onClick={() => onSelectVideo?.(currentIndex - 1)}
                className="player-toolbar-button"
              >
                <SkipPreviousRoundedIcon fontSize="small" />
              </button>
              <span className="shrink-0 text-xs tabular-nums text-zinc-500 dark:text-slate-400">
                {currentIndex + 1} / {playlist.length}
              </span>
              <button
                type="button"
                aria-label={zh('下一个视频', 'Next video')}
                title={zh('下一个视频', 'Next video')}
                disabled={currentIndex === playlist.length - 1}
                onClick={() => onSelectVideo?.(currentIndex + 1)}
                className="player-toolbar-button"
              >
                <SkipNextRoundedIcon fontSize="small" />
              </button>
              <button
                type="button"
                aria-label={zh('播放列表', 'Playlist')}
                title={zh('播放列表', 'Playlist')}
                aria-expanded={Boolean(panels.list)}
                aria-controls="browser-playlist"
                onClick={panels.toggleList}
                className="player-toolbar-button"
              >
                <QueuePlayNextRoundedIcon sx={{ fontSize: 18 }} />
              </button>
            </>
          ) : null}
          <button
            type="button"
            aria-label={zh('关闭', 'Close')}
            title={zh('关闭', 'Close')}
            onClick={onClose}
            className="player-toolbar-button player-close-button"
          >
            <CloseRoundedIcon sx={{ fontSize: 16 }} />
          </button>
        </header>
        <div className="flex min-h-0 min-w-0 flex-1">
          {!fullscreen && leftPanel}
          <div
            style={{
              '--player-left': (fullscreen && panels.list ? panels.list.width + 8 : 0) + 'px',
              '--player-right': (fullscreen && panels.shots ? panels.shots.width + 8 : 0) + 'px',
            }}
            className={`player-shell relative min-w-0 flex-1 bg-black ${startupPending ? 'player-starting' : ''}`}
          >
            {controlBar &&
              createPortal(
                <>
                  <button
                    type="button"
                    className="vjs-control vjs-button player-panel-toggle"
                    title={zh('展开/收起播放列表', 'Toggle playlist')}
                    aria-expanded={Boolean(panels.list)}
                    aria-controls="browser-playlist"
                    onClick={panels.toggleList}
                  >
                    <QueuePlayNextRoundedIcon sx={{ fontSize: 19 }} />
                  </button>
                  <button
                    type="button"
                    className="vjs-control vjs-button player-panel-toggle"
                    title={zh('展开/收起视频截图', 'Toggle screenshots')}
                    aria-expanded={Boolean(panels.shots)}
                    aria-controls="browser-screenshots"
                    onClick={panels.toggleShots}
                  >
                    <PhotoLibraryRoundedIcon sx={{ fontSize: 18 }} />
                  </button>
                </>,
                controlBar
              )}
            {fullscreen &&
              playerEl &&
              createPortal(
                <div className="player-fullscreen-panels pointer-events-none absolute inset-0 z-30 flex">
                  {leftPanel}
                  <div className="flex-1" />
                  {rightPanel}
                </div>,
                playerEl
              )}
            {playerEl && !playbackError && (screenshotNotice || hotkeyHintVisible)
              ? createPortal(
                  <div className="pointer-events-none absolute left-[calc(var(--player-left)+12px)] right-[calc(var(--player-right)+12px)] top-3 z-10 flex flex-col items-start gap-2">
                    {screenshotNotice ? (
                      <div className="player-notice px-3 py-1.5 text-sm font-medium">
                        {screenshotNotice}
                      </div>
                    ) : null}
                    {hotkeyHintVisible ? (
                      <div className="player-notice player-hotkey-hint max-h-[calc(100vh-12rem)] overflow-hidden px-3 py-2 text-[11px] leading-[15px]">
                        {hotkeyHintLines.map((line, index) => (
                          <div key={`${index}-${line}`}>{line || '\u00a0'}</div>
                        ))}
                      </div>
                    ) : null}
                  </div>,
                  playerEl
                )
              : null}
            <div ref={setVideoContainer} data-vjs-player className="h-full w-full" />
            {subtitleStatusText &&
            !playbackError &&
            !loadingPlayback &&
            playbackInfo?.video === video &&
            player &&
            !player.isDisposed()
              ? createPortal(
                  <div
                    role="status"
                    aria-atomic="true"
                    className="player-subtitle-status player-notice pointer-events-none absolute bottom-2 left-3 z-10 max-w-[calc(100%-1.5rem)] px-2.5 py-1 text-xs leading-5"
                  >
                    {subtitleStatusText}
                  </div>,
                  player.el()
                )
              : null}
            {player && !player.isDisposed()
              ? createPortal(loadingOverlay, player.el())
              : loadingOverlay}
            {playbackError && player && !player.isDisposed()
              ? createPortal(
                  <div className="absolute inset-0 z-20 flex items-center justify-center bg-black/80 p-6">
                    <div
                      role="alert"
                      className="max-w-lg text-center text-sm leading-6 text-red-200"
                    >
                      {playbackError}
                    </div>
                  </div>,
                  player.el()
                )
              : null}
          </div>
          {!fullscreen && rightPanel}
        </div>
      </div>
      {['n', 'e', 's', 'w', 'ne', 'se', 'sw', 'nw'].map((direction) => (
        <div
          key={direction}
          aria-hidden="true"
          data-player-resize={direction}
          className="player-window-resize"
          onPointerDown={(event) => playerWindow.onResizeStart(event, direction)}
        />
      ))}
      {subtitleSettingsOpen && subtitleSettingsHost && player && !player.isDisposed()
        ? createPortal(
            <SubtitleOffsetSettings
              key={video.id}
              video={video}
              onClose={() => player.getChild('textTrackSettings').close()}
              onSaved={() => {
                if (activePlaybackRef.current?.video === video) {
                  setSubtitleRevision((revision) => revision + 1)
                }
              }}
            />,
            subtitleSettingsHost
          )
        : null}
    </AppModal>
  )
}
