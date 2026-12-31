import { ScreenshotDialog, ScreenshotGrid } from '@/features/video/components/ScreenshotGallery'
import { useEffect, useState } from 'react'
import { useStore } from '@/store'
import { fetchVideoScreenshotsByIds } from '@/features/video/api'
import {
  ScreenshotEmptyHint,
  ScreenshotPreviewModal,
} from '@/features/video/components/VideoScreenshotsModal'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

function screenshotItemsMatch(current, next) {
  if (current.length !== next.length) return false
  return current.every((item, index) => {
    const candidate = next[index]
    return (
      Number(item?.video?.id) === Number(candidate?.video?.id) &&
      item?.name === candidate?.name &&
      item?.url === candidate?.url &&
      Boolean(item?.is_cover) === Boolean(candidate?.is_cover)
    )
  })
}

export function JavScreenshotGrid({ videos, onPlayAtTime }) {
  const playerHotkeys = useStore((state) => state.config?.player_hotkeys)
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(false)
  const [failedCount, setFailedCount] = useState(0)
  const [error, setError] = useState('')
  const [deletingItem, setDeletingItem] = useState(null)
  const [previewItem, setPreviewItem] = useState(null)
  const videoIdentity = (videos || [])
    .map((video) => `${video?.id || ''}:${video?.updated_at || ''}`)
    .join('|')

  useEffect(() => {
    let cancelled = false
    let refreshInFlight = false
    let initialLoad = true
    const videoById = new Map()
    for (const video of videos || []) {
      const videoId = Number(video?.id)
      if (videoId > 0 && !videoById.has(videoId)) videoById.set(videoId, video)
    }
    setItems([])
    setFailedCount(0)
    setError('')
    setDeletingItem(null)
    if (videoById.size === 0) {
      setLoading(false)
      return undefined
    }

    setLoading(true)
    const refreshScreenshots = async () => {
      if (refreshInFlight) return
      refreshInFlight = true
      try {
        const screenshots = await fetchVideoScreenshotsByIds(Array.from(videoById.keys()))
        if (cancelled) return
        setItems((current) => {
          const nextItems = screenshots.flatMap((screenshot) => {
            const video = videoById.get(Number(screenshot?.video_id))
            return video ? [{ ...screenshot, video }] : []
          })
          return screenshotItemsMatch(current, nextItems) ? current : nextItems
        })
        setFailedCount(0)
      } catch {
        if (!cancelled) setFailedCount(1)
      } finally {
        refreshInFlight = false
        if (!cancelled && initialLoad) {
          initialLoad = false
          setLoading(false)
        }
      }
    }

    void refreshScreenshots()
    const refreshTimer = window.setInterval(() => {
      void refreshScreenshots()
    }, 1000)

    return () => {
      cancelled = true
      window.clearInterval(refreshTimer)
    }
  }, [videoIdentity, videos])

  const handleDeleteScreenshot = async (screenshot) => {
    const video = screenshot.video
    if (!video?.id || !screenshot?.name || deletingItem) return
    setDeletingItem(screenshot)
    setError('')
    try {
      await useStore.getState().deleteVideoScreenshot(video.id, screenshot)
      setItems((current) =>
        current.filter(
          (candidate) =>
            !(
              Number(candidate?.video?.id) === Number(video.id) &&
              candidate?.name === screenshot.name
            )
        )
      )
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setDeletingItem(null)
    }
  }

  if (loading || items.length === 0) {
    return (
      <div className="flex min-h-14 items-center justify-center rounded-lg border border-dashed border-gray-200 px-4 py-3 text-center text-xs leading-5 text-gray-500 dark:border-ui-border dark:text-ui-faint">
        {loading ? (
          zh('正在加载视频截图…', 'Loading video screenshots...')
        ) : failedCount > 0 ? (
          getErrorMessage()
        ) : (
          <ScreenshotEmptyHint playerHotkeys={playerHotkeys} />
        )}
      </div>
    )
  }

  return (
    <>
      {failedCount > 0 ? (
        <div className="mb-2 rounded border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-xs text-amber-700 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-300">
          {zh(
            '截图实时刷新失败，正在保留现有结果并继续重试。',
            'Live screenshot refresh failed. Existing results are preserved while retrying.'
          )}
        </div>
      ) : null}
      {error ? (
        <div className="mb-2 rounded border border-red-200 bg-red-50 px-2.5 py-1.5 text-xs text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
          {error}
        </div>
      ) : null}
      <ScreenshotGrid
        items={items}
        onPreview={setPreviewItem}
        onPlayAtTime={onPlayAtTime}
        onDelete={handleDeleteScreenshot}
        deletingItem={deletingItem}
      />
      {previewItem ? (
        <ScreenshotPreviewModal
          item={previewItem}
          items={items}
          onClose={() => setPreviewItem(null)}
          onSelect={setPreviewItem}
        />
      ) : null}
    </>
  )
}

export default function JavScreenshotsModal({ anchor, videos, title, onClose, onPlayAtTime }) {
  return (
    <ScreenshotDialog anchor={anchor} title={title} onClose={onClose}>
      <JavScreenshotGrid videos={videos} onPlayAtTime={onPlayAtTime} />
    </ScreenshotDialog>
  )
}
