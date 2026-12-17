import { useEffect, useState } from 'react'
import ChevronRightIcon from '@mui/icons-material/ChevronRight'
import SettingsOutlinedIcon from '@mui/icons-material/SettingsOutlined'
import { startVideoScrape } from '@/features/jav/api'
import { VideoScrapeDetails } from '@/features/jav/components/ScrapeTasks'
import useVideoScrapeTask from '@/features/video/hooks/useVideoScrapeTask'
import {
  JAV_SCRAPE_OVERRIDE_SKIP,
  JAV_SCRAPE_OVERRIDE_MANUAL_PREFIX,
} from '@/features/video/scrapeModel'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'
import VideoScrapeSettingsModal from '@/features/video/components/VideoScrapeSettingsModal'

function describeSettings(override) {
  if (override === JAV_SCRAPE_OVERRIDE_SKIP) return zh('不刮削', 'Skip')
  if (override.toLowerCase().startsWith(JAV_SCRAPE_OVERRIDE_MANUAL_PREFIX)) {
    return (
      zh('手动刮削', 'Manual') + ' · ' + override.slice(JAV_SCRAPE_OVERRIDE_MANUAL_PREFIX.length)
    )
  }
  return override
    ? zh('自动刮削 · 指定番号 ', 'Automatic · Specified code ') + override
    : zh('自动刮削 · 根据文件名', 'Automatic · By filename')
}

export default function VideoScrapeModal({ open, video, saving, onClose, ...settings }) {
  const [editing, setEditing] = useState(false)
  const [starting, setStarting] = useState(false)
  const [selectedLocation, setSelectedLocation] = useState(0)
  const [expanded, setExpanded] = useState(true)
  const [submitError, setSubmitError] = useState('')
  const currentLocation = video?.location_id || video?.locations?.[0]?.id
  const history = useVideoScrapeTask(open ? video?.id : null, selectedLocation || currentLocation)
  const locationId = selectedLocation || currentLocation || history.files[0]?.location_id
  const { task, running } = history

  useEffect(() => {
    if (!open) {
      setEditing(false)
      setSelectedLocation(0)
      setExpanded(true)
      setSubmitError('')
    }
  }, [open])

  if (!open || !video) return null
  const expired = task && !running && (task.started || task.finished) < video.manual_scraped_at
  const override = video.jav_scrape_override || ''
  const displayName = String(video.filename || video.path || `#${video.id}`).trim()
  const files = [...history.files]
  if (currentLocation && !files.some((file) => file.location_id === currentLocation)) {
    files.unshift({
      location_id: currentLocation,
      filename: video.path || video.filename,
      directory_path: video.directory?.path || video.directory_path,
    })
  }
  for (const location of video?.locations || []) {
    if (!files.some((file) => file.location_id === location.id)) {
      files.push({
        location_id: location.id,
        filename: location.relative_path || location.filename,
        directory_path: location.directory?.path,
      })
    }
  }

  const run = async () => {
    if (!locationId || running || starting) return
    setStarting(true)
    setSubmitError('')
    try {
      const result = await startVideoScrape(video.id, locationId)
      setExpanded(true)
      history.track(result.id)
    } catch (err) {
      setSubmitError(getErrorMessage(err))
    } finally {
      setStarting(false)
    }
  }

  return (
    <AppModal
      ariaLabel={zh('视频刮削', 'Video scrape')}
      className="px-4"
      closeDisabled={starting}
      contentClassName="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-lg bg-white dark:bg-ui-surface shadow-xl"
      onClose={onClose}
    >
      <div className="shrink-0 p-3 pb-0">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 className="min-w-0 truncate text-base font-semibold">
            {zh('视频刮削', 'Video scrape')}
          </h2>
          <button
            type="button"
            onClick={onClose}
            disabled={starting}
            className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 disabled:opacity-50 dark:text-ui-faint dark:hover:bg-ui-hover"
            aria-label={zh('关闭视频刮削', 'Close video scrape')}
          >
            ✕
          </button>
        </div>
        {files.length > 1 ? (
          <select
            className="form-field mb-3 w-full rounded border px-2 py-1.5 text-xs"
            aria-label={zh('文件位置', 'File location')}
            value={locationId}
            disabled={starting || running}
            onChange={(event) => {
              setSelectedLocation(Number(event.target.value))
              setExpanded(true)
              setSubmitError('')
            }}
          >
            {files.map((file) => (
              <option key={file.location_id} value={file.location_id}>
                {[file.directory_path, file.filename].filter(Boolean).join(' / ')}
              </option>
            ))}
          </select>
        ) : displayName ? (
          <div
            className="mb-3 truncate text-xs text-gray-500 dark:text-ui-faint"
            title={displayName}
          >
            {displayName}
          </div>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3">
        <div className="space-y-3">
          <button
            type="button"
            aria-haspopup="dialog"
            disabled={starting || running}
            onClick={() => {
              setSubmitError('')
              setEditing(true)
            }}
            className="flex w-full items-center gap-2 rounded-lg border border-gray-200 px-3 py-3 text-left text-sm hover:border-blue-400 hover:bg-blue-50/50 disabled:opacity-60 dark:border-ui-border dark:hover:bg-ui-hover"
          >
            <SettingsOutlinedIcon
              fontSize="small"
              className="text-gray-500 dark:text-ui-secondary"
            />
            <span className="shrink-0 font-medium">{zh('刮削设置', 'Scrape settings')}</span>
            <span className="ml-auto min-w-0 text-right text-xs text-gray-600 [overflow-wrap:anywhere] dark:text-ui-secondary">
              {describeSettings(override)}
            </span>
            <ChevronRightIcon fontSize="small" className="text-gray-400" />
          </button>
          {history.error && (
            <p role="alert" className="text-xs text-red-600 dark:text-red-300">
              {history.error}
            </p>
          )}
          {expired ? (
            <p className="rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-ui-hover dark:text-ui-secondary">
              {zh(
                '此视频已手动刮削，上次自动刮削结果已过期。',
                'This video was manually scraped. The previous automatic scrape is outdated.'
              )}
            </p>
          ) : task ? (
            <VideoScrapeDetails
              task={task}
              current={running}
              expanded={expanded}
              onToggle={() => setExpanded(!expanded)}
            />
          ) : (
            !history.error && (
              <p className="py-2 text-center text-xs text-gray-500 dark:text-ui-secondary">
                {history.loading
                  ? zh('正在加载刮削记录…', 'Loading scrape history…')
                  : zh('暂无刮削记录', 'No scrape history yet')}
              </p>
            )
          )}
        </div>
      </div>
      <div className="shrink-0 space-y-2 p-3">
        {submitError && (
          <p role="alert" className="text-sm text-red-600 dark:text-red-300">
            {submitError}
          </p>
        )}
        {!locationId && !history.loading && (
          <p className="text-xs text-amber-700 dark:text-amber-300">
            {zh('缺少文件位置，无法刮削。', 'A file location is required to scrape.')}
          </p>
        )}
        <div className="flex justify-end gap-2 text-sm">
          <button
            type="button"
            onClick={onClose}
            disabled={starting}
            className="rounded border px-3 py-1.5 hover:bg-gray-50 disabled:opacity-50 dark:hover:bg-ui-hover"
          >
            {zh('关闭', 'Close')}
          </button>
          {override !== JAV_SCRAPE_OVERRIDE_SKIP && (
            <button
              type="button"
              onClick={run}
              disabled={starting || running || !locationId || history.loading}
              className="rounded bg-ui-primary px-3 py-1.5 font-medium text-white hover:bg-ui-primary-hover disabled:opacity-50"
            >
              {starting || running
                ? zh('刮削中…', 'Scraping…')
                : task
                  ? zh('重新刮削', 'Scrape again')
                  : zh('立即刮削', 'Scrape now')}
            </button>
          )}
        </div>
      </div>
      {editing && (
        <VideoScrapeSettingsModal
          {...settings}
          video={video}
          saving={saving}
          locationId={locationId}
          filename={files.find((file) => file.location_id === locationId)?.filename}
          onClose={() => setEditing(false)}
        />
      )}
    </AppModal>
  )
}
