import { ScreenshotDialog, ScreenshotGrid } from '@/features/video/components/ScreenshotGallery'
import Tooltip from '@/shared/ui/Tooltip'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import VideoThumbnail from '@/features/video/components/VideoThumbnail'
import ChevronLeftIcon from '@mui/icons-material/ChevronLeft'
import ChevronRightIcon from '@mui/icons-material/ChevronRight'
import RestoreIcon from '@mui/icons-material/Restore'
import { IconButton } from '@mui/material'
import { fetchVideoScreenshots } from '@/features/video/api'
import { useStore } from '@/store'
import { getVideoDisplayName } from '@/utils/display'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'
import AppModal from '@/shared/ui/AppModal'
import {
  PLAYER_HOTKEY_ACTIONS,
  formatPlayerHotkeyKey,
  parsePlayerHotkeys,
} from '@/utils/playerHotkeys'

export function ScreenshotEmptyHint({ playerHotkeys }) {
  const screenshotKey = useMemo(() => {
    const hotkeys = parsePlayerHotkeys(playerHotkeys)
    const screenshotHotkey = hotkeys.find(
      (item) => item.action === PLAYER_HOTKEY_ACTIONS.SCREENSHOT
    )
    return formatPlayerHotkeyKey(screenshotHotkey?.key)
  }, [playerHotkeys])

  if (!screenshotKey) return zh('暂无截图。', 'No screenshots yet.')
  return zh(
    `暂无截图。使用 MPV播放器 或 网页播放器 播放时按 ${screenshotKey} 键截图，会显示在此处。`,
    `No screenshots yet. Press ${screenshotKey} while playing with the MPV player or web player to capture one, and it will appear here.`
  )
}

export default function VideoScreenshotsModal({
  anchor,
  video,
  playerHotkeys,
  onClose,
  onPlayAtTime,
  allowSetCover = true,
  refreshKey,
}) {
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [previewItem, setPreviewItem] = useState(null)
  const [deletingItem, setDeletingItem] = useState(null)
  const [settingCoverName, setSettingCoverName] = useState('')
  const open = Boolean(video?.id)
  const title = useMemo(() => getVideoDisplayName(video), [video])
  const currentCoverName = useMemo(() => items.find((item) => item?.is_cover)?.name || '', [items])
  const defaultCoverPreviewSrc = useMemo(() => {
    if (!video?.id) return ''
    const params = new URLSearchParams({ default: '1' })
    const version = [currentCoverName, video?.updated_at || ''].join('|')
    if (version) params.set('v', version)
    return `/videos/${video.id}/thumbnail?${params.toString()}`
  }, [currentCoverName, video?.id, video?.updated_at])

  useEffect(() => {
    let cancelled = false
    if (!open) return undefined

    setLoading(true)
    setError('')
    setItems([])
    setPreviewItem(null)
    setDeletingItem(null)
    setSettingCoverName('')
    fetchVideoScreenshots(video.id)
      .then((nextItems) => {
        if (!cancelled) setItems(nextItems)
      })
      .catch((err) => {
        console.error(zh('加载截图失败', 'Failed to load screenshots'), err)
        if (!cancelled) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [open, video?.id, refreshKey])

  if (!open) return null

  const handleDeleteScreenshot = async (item) => {
    if (!video?.id || !item?.name || deletingItem) return
    setDeletingItem(item)
    setError('')
    try {
      await useStore.getState().deleteVideoScreenshot(video.id, item)
      setItems((current) => current.filter((candidate) => candidate.name !== item.name))
      setPreviewItem((current) => (current?.name === item.name ? null : current))
    } catch (err) {
      console.error(zh('删除截图失败', 'Failed to delete screenshot'), err)
      setError(getErrorMessage(err))
    } finally {
      setDeletingItem(null)
    }
  }

  const handleSetCover = async (item) => {
    if (!video?.id || !item?.name || settingCoverName || item.is_cover) return
    setSettingCoverName(item.name)
    setError('')
    try {
      await useStore.getState().saveVideoCover(video.id, item.name)
      setItems((current) =>
        current.map((candidate) => ({
          ...candidate,
          is_cover: candidate.name === item.name,
        }))
      )
    } catch (err) {
      console.error(zh('保存视频封面失败', 'Failed to save video cover'), err)
      setError(getErrorMessage(err))
    } finally {
      setSettingCoverName('')
    }
  }

  const handleResetCover = async () => {
    if (!video?.id || settingCoverName || !currentCoverName) return
    setSettingCoverName(currentCoverName)
    setError('')
    try {
      await useStore.getState().saveVideoCover(video.id)
      setItems((current) => current.map((candidate) => ({ ...candidate, is_cover: false })))
    } catch (err) {
      console.error(zh('恢复默认封面失败', 'Failed to restore default cover'), err)
      setError(getErrorMessage(err))
    } finally {
      setSettingCoverName('')
    }
  }

  return (
    <ScreenshotDialog
      anchor={anchor}
      title={title}
      onClose={onClose}
      actions={
        allowSetCover && currentCoverName ? (
          <Tooltip
            arrow
            placement="left"
            title={zh('恢复默认封面', 'Restore default cover')}
            slotProps={{
              popper: {
                sx: {
                  pointerEvents: 'none',
                  zIndex: (theme) => theme.zIndex.modal + 1000,
                },
                modifiers: [
                  {
                    name: 'offset',
                    options: {
                      offset: [0, 4],
                    },
                  },
                ],
              },
            }}
          >
            <span className="group relative inline-flex">
              <IconButton
                size="small"
                onClick={handleResetCover}
                disabled={Boolean(settingCoverName)}
                aria-label={zh('恢复默认封面', 'Restore default cover')}
              >
                <RestoreIcon sx={{ fontSize: 16 }} />
              </IconButton>
              <DefaultCoverPreview src={defaultCoverPreviewSrc} />
            </span>
          </Tooltip>
        ) : null
      }
    >
      {loading ? (
        <div className="flex min-h-14 items-center justify-center rounded border border-dashed border-gray-200 text-xs text-gray-500 dark:border-ui-border dark:text-ui-faint">
          {zh('加载中...', 'Loading...')}
        </div>
      ) : error ? (
        <div className="rounded border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
          {error}
        </div>
      ) : items.length === 0 ? (
        <div className="flex min-h-14 items-center justify-center rounded border border-dashed border-gray-200 px-4 text-center text-xs text-gray-500 dark:border-ui-border dark:text-ui-faint">
          <ScreenshotEmptyHint playerHotkeys={playerHotkeys} />
        </div>
      ) : (
        <ScreenshotGrid
          video={video}
          items={items}
          onPreview={setPreviewItem}
          onPlayAtTime={onPlayAtTime}
          onDelete={handleDeleteScreenshot}
          deletingItem={deletingItem}
          onSetCover={allowSetCover ? handleSetCover : undefined}
          settingCoverName={settingCoverName}
        />
      )}
      {previewItem ? (
        <ScreenshotPreviewModal
          item={previewItem}
          items={items}
          onClose={() => setPreviewItem(null)}
          onSelect={setPreviewItem}
        />
      ) : null}
    </ScreenshotDialog>
  )
}

function DefaultCoverPreview({ src }) {
  const [imageFailed, setImageFailed] = useState(false)

  useEffect(() => {
    setImageFailed(false)
  }, [src])

  return (
    <span className="pointer-events-none invisible absolute -right-8 top-full z-[2000] mt-2 w-72 max-w-[80vw] overflow-hidden rounded border border-gray-200 bg-white text-gray-900 opacity-0 shadow-lg transition group-focus-within:visible group-focus-within:opacity-100 group-hover:visible group-hover:opacity-100 dark:border-ui-border dark:bg-ui-surface dark:text-ui-text">
      <div className="border-b border-gray-100 px-3 py-2 text-xs font-medium dark:border-ui-border">
        {zh('默认封面预览', 'Default cover preview')}
      </div>
      <div className="flex aspect-video items-center justify-center bg-gray-100 dark:bg-ui-muted">
        {src && !imageFailed ? (
          <VideoThumbnail
            src={src}
            alt={zh('默认封面预览', 'Default cover preview')}
            className="h-full w-full object-cover"
            onError={() => setImageFailed(true)}
          />
        ) : (
          <div className="px-3 text-center text-xs text-gray-500 dark:text-ui-faint">
            {zh('默认封面待生成', 'Default cover pending')}
          </div>
        )}
      </div>
    </span>
  )
}

function screenshotPreviewIdentity(item) {
  return `${item?.video_id || item?.video?.id || ''}:${item?.name || item?.url || ''}`
}

function PreviewImage({ item }) {
  const [loaded, setLoaded] = useState(false)

  return (
    <img
      src={item.url}
      alt={item.name || zh('MPV 截图', 'MPV screenshot')}
      className={`max-h-[78vh] max-w-full object-contain shadow-2xl ${
        loaded ? 'visible' : 'invisible'
      }`}
      onLoad={() => setLoaded(true)}
      onError={() => setLoaded(false)}
    />
  )
}

export function ScreenshotPreviewModal({ item, items, onClose, onSelect }) {
  const lastWheelAtRef = useRef(0)
  const itemIdentity = screenshotPreviewIdentity(item)
  const currentIndex = useMemo(
    () => items.findIndex((candidate) => screenshotPreviewIdentity(candidate) === itemIdentity),
    [itemIdentity, items]
  )
  const canNavigate = items.length > 1 && currentIndex >= 0
  const counterText =
    currentIndex >= 0 ? `${currentIndex + 1}/${items.length}` : `1/${Math.max(1, items.length)}`
  const goBy = useCallback(
    (direction) => {
      if (!canNavigate) return
      const nextIndex = (currentIndex + direction + items.length) % items.length
      onSelect?.(items[nextIndex])
    },
    [canNavigate, currentIndex, items, onSelect]
  )

  useEffect(() => {
    if (!item?.url) return undefined

    const handleWheel = (event) => {
      event.preventDefault()
      event.stopPropagation()
      const now = Date.now()
      if (now - lastWheelAtRef.current < 180) return
      lastWheelAtRef.current = now
      goBy(event.deltaY > 0 ? 1 : -1)
    }

    window.addEventListener('wheel', handleWheel, {
      passive: false,
      capture: true,
    })

    return () => {
      window.removeEventListener('wheel', handleWheel, true)
    }
  }, [goBy, item?.url])

  if (!item?.url) return null

  return (
    <AppModal
      ariaLabel={zh('截图预览', 'Screenshot preview')}
      className="p-4"
      contentClassName="image-preview-modal relative flex flex-col items-center justify-center"
      onClose={onClose}
      zIndex={1900}
    >
      <button
        type="button"
        onClick={onClose}
        className="fixed right-4 top-4 z-10 rounded bg-black/50 px-3 py-1 text-xl leading-none text-white hover:bg-black/70"
        aria-label={zh('关闭截图预览', 'Close screenshot preview')}
      >
        ×
      </button>
      <div className="relative z-10 flex max-w-[82vw] items-center justify-center">
        <div className="flex max-h-[78vh] max-w-full items-center justify-center">
          <PreviewImage key={itemIdentity} item={item} />
        </div>
      </div>
      <div className="fixed bottom-10 left-1/2 z-20 flex -translate-x-1/2 items-center justify-center gap-2.5">
        {canNavigate ? (
          <IconButton
            data-image-navigation="previous"
            onClick={(event) => {
              event.stopPropagation()
              goBy(-1)
            }}
            aria-label={zh('上一张图片', 'Previous image')}
            className="!h-11 !w-11 !bg-black/55 !text-white !shadow-lg hover:!bg-black/75"
          >
            <ChevronLeftIcon className="!text-[36px]" />
          </IconButton>
        ) : null}
        <div className="flex h-11 min-w-14 items-center justify-center rounded bg-black/50 px-3 text-center text-base font-semibold text-white shadow-lg">
          {counterText}
        </div>
        {canNavigate ? (
          <IconButton
            data-image-navigation="next"
            onClick={(event) => {
              event.stopPropagation()
              goBy(1)
            }}
            aria-label={zh('下一张图片', 'Next image')}
            className="!h-11 !w-11 !bg-black/55 !text-white !shadow-lg hover:!bg-black/75"
          >
            <ChevronRightIcon className="!text-[36px]" />
          </IconButton>
        ) : null}
      </div>
    </AppModal>
  )
}
