import Tooltip from '@/shared/ui/Tooltip'
import { useEffect, useState } from 'react'
import BuildRoundedIcon from '@mui/icons-material/BuildRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import DeleteOutlineRoundedIcon from '@mui/icons-material/DeleteOutlineRounded'
import EditRoundedIcon from '@mui/icons-material/EditRounded'
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined'
import PlayArrowRoundedIcon from '@mui/icons-material/PlayArrowRounded'
import SettingsRoundedIcon from '@mui/icons-material/SettingsRounded'
import StopRoundedIcon from '@mui/icons-material/StopRounded'
import { CircularProgress, IconButton, Switch } from '@mui/material'

import { directoryWorkStatus, formatScanElapsedTime } from '@/features/directories/scanStatus'
import DirectoryScrapeTasksModal from '@/features/directories/components/DirectoryScrapeTasksModal'
import DirectoryPickerModal from '@/features/directories/components/DirectoryPickerModal'
import DirectoryCleanupPanel from '@/features/directories/components/DirectoryCleanupPanel'
import DirectoryDuplicatesPanel from '@/features/directories/components/DirectoryDuplicatesPanel'
import { fetchTools } from '@/features/settings/api'
import AppModal from '@/shared/ui/AppModal'
import { useStore } from '@/store'
import { apiHostPath, displayHostPath, hostPathsEnabled } from '@/utils/hostPath'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

const DIRECTORY_PROCESS_SIDECAR = 'sidecar'
const DIRECTORY_PROCESS_CLEANUP = 'cleanup'
const DIRECTORY_PROCESS_DUPLICATES = 'duplicates'
const DIRECTORY_PROCESS_ORGANIZE = 'organize'
const DIRECTORY_PROCESS_ORGANIZE_WITH_SIDECAR = 'organize_with_sidecar'
const DIRECTORY_PROCESS_LAYOUT_PREFIX = 'prefix'
const DIRECTORY_PROCESS_LAYOUT_CODE = 'code'
const DIRECTORY_PROCESS_LAYOUT_IDOL = 'idol'

const directoryProcessOptions = () => [
  {
    mode: DIRECTORY_PROCESS_DUPLICATES,
    title: zh('查找重复视频', 'Find duplicate videos'),
    description: zh(
      '查找当前目录视频的重复位置，勾选后批量删除。',
      'Find duplicate locations of videos in this directory, then select copies to delete.'
    ),
  },
  {
    mode: DIRECTORY_PROCESS_CLEANUP,
    title: zh('垃圾文件清理', 'Clean junk files'),
    description: zh(
      '扫描广告、杂项和系统垃圾文件，预览并勾选后清理。',
      'Find ads, miscellaneous files and system junk, then preview and select files to clean.'
    ),
  },
  {
    mode: DIRECTORY_PROCESS_SIDECAR,
    title: zh('生成 NFO 和封面', 'Generate NFO and covers'),
    description: zh(
      '在视频旁生成媒体库可用的 NFO 和封面。',
      'Generate media-library-compatible NFO files and covers beside each video.'
    ),
  },
  {
    mode: DIRECTORY_PROCESS_ORGANIZE,
    title: zh('整理目录', 'Organize directories'),
    description: zh(
      '按所选方式移动视频，可同时移动附属文件，也可在整理后生成 NFO 和封面。',
      'Organize videos by layout. Optionally move companion files and generate NFO files and covers.'
    ),
  },
]

const directoryProcessLayoutOptions = (targetFolder) => [
  {
    layout: DIRECTORY_PROCESS_LAYOUT_PREFIX,
    title: zh('按番号前缀', 'By code prefix'),
    example: `${targetFolder}/IPX/IPX-001/...`,
  },
  {
    layout: DIRECTORY_PROCESS_LAYOUT_CODE,
    title: zh('按完整番号', 'By complete code'),
    example: `${targetFolder}/IPX-001/...`,
  },
  {
    layout: DIRECTORY_PROCESS_LAYOUT_IDOL,
    title: zh('按女优', 'By idol'),
    example: zh(`${targetFolder}/女优名/IPX-001/...`, `${targetFolder}/IDOL NAME/IPX-001/...`),
  },
]

const formatScanFinishedAt = (summary) => {
  const timestamp = Number(summary?.finished_at_unix_ms)
  if (!Number.isFinite(timestamp) || timestamp <= 0) return ''
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(zh('zh-CN', 'en-US'), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date)
}

const formatScanDuration = (summary) => {
  const durationMS = Number(summary?.duration_ms)
  if (!Number.isFinite(durationMS) || durationMS < 1000) {
    return zh('不足 1 秒', 'Less than 1 second')
  }
  const totalSeconds = Math.max(1, Math.round(durationMS / 1000))
  if (totalSeconds < 60) {
    return zh(`${totalSeconds} 秒`, `${totalSeconds} sec`)
  }
  const totalMinutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  if (totalMinutes < 60) {
    return zh(`${totalMinutes} 分 ${seconds} 秒`, `${totalMinutes} min ${seconds} sec`)
  }
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  return zh(`${hours} 小时 ${minutes} 分`, `${hours} hr ${minutes} min`)
}

const directoryWorkStatusDisplay = (status) => {
  switch (status) {
    case 'scanning_junk':
    case 'cleaning_junk':
      return {
        label:
          status === 'scanning_junk'
            ? zh('当前状态：扫描垃圾文件中', 'Status: Scanning junk files')
            : zh('当前状态：清理垃圾文件中', 'Status: Cleaning junk files'),
        badge: 'bg-amber-50 dark:bg-amber-950 text-amber-700 dark:text-amber-300',
        dot: 'animate-pulse bg-amber-500',
      }
    case 'scanning':
      return {
        label: zh('当前状态：扫描及刮削中', 'Status: Scanning and scraping'),
        badge: 'bg-blue-50 dark:bg-ui-blue-surface text-ui-primary-hover dark:text-blue-300',
        dot: 'animate-pulse bg-blue-500',
      }
    case 'stopping':
      return {
        label: zh('当前状态：正在停止…', 'Status: Stopping...'),
        badge: 'bg-amber-50 dark:bg-amber-950 text-amber-700 dark:text-amber-300',
        dot: 'bg-amber-500',
      }
    case 'organizing':
      return {
        label: zh('当前状态：整理中', 'Status: Organizing'),
        badge: 'bg-amber-50 dark:bg-amber-950 text-amber-700 dark:text-amber-300',
        dot: 'animate-pulse bg-amber-500',
      }
    case 'generating_sidecar':
      return {
        label: zh('当前状态：生成 NFO 和封面中', 'Status: Generating NFO and covers'),
        badge: 'bg-violet-50 dark:bg-violet-950 text-violet-700 dark:text-violet-300',
        dot: 'animate-pulse bg-violet-500',
      }
    case 'organizing_with_sidecar':
      return {
        label: zh(
          '当前状态：整理目录并生成 NFO 和封面中',
          'Status: Organizing and generating NFO and covers'
        ),
        badge: 'bg-amber-50 dark:bg-amber-950 text-amber-700 dark:text-amber-300',
        dot: 'animate-pulse bg-amber-500',
      }
    default:
      return {
        label: zh('当前状态：空闲', 'Status: Idle'),
        badge: 'bg-zinc-100 dark:bg-ui-muted text-zinc-600 dark:text-ui-secondary',
        dot: 'bg-zinc-400 dark:bg-ui-faint',
      }
  }
}

function DirectoryRowIconButton({ label, disabled = false, children, ...props }) {
  return (
    <Tooltip title={label} arrow>
      <span className="inline-flex">
        <IconButton
          {...props}
          type="button"
          size="small"
          disabled={disabled}
          aria-label={label}
          className="!h-7 !w-7 !rounded-md !p-1 disabled:!opacity-60"
          sx={{
            border: '1px solid',
            borderColor: 'var(--theme-border, #e0e0e0)',
            backgroundColor: 'var(--theme-surface, #fff)',
            color: 'var(--theme-text, #424242)',
            '& .MuiSvgIcon-root': { fontSize: 18 },
            '&:hover': {
              borderColor: 'var(--theme-border, #9e9e9e)',
              backgroundColor: 'var(--theme-muted, #f5f5f5)',
              color: 'var(--theme-text, #000)',
            },
            '&.Mui-disabled': {
              borderColor: 'var(--theme-border, #eee)',
              backgroundColor: 'var(--theme-surface, #fff)',
            },
          }}
        >
          {children}
        </IconButton>
      </span>
    </Tooltip>
  )
}

function ScanSettingSwitch({ id, name, label, description, checked, onChange, disabled }) {
  return (
    <div className="px-4 py-3">
      <label htmlFor={id} className="flex cursor-pointer items-center justify-between gap-4">
        <span className="text-sm font-medium text-zinc-900 dark:text-ui-text">{label}</span>
        <Switch
          size="small"
          checked={checked}
          onChange={(event) => onChange(event.target.checked)}
          disabled={disabled}
          slotProps={{
            input: {
              id,
              name,
              role: 'switch',
              'aria-describedby': `${id}-help`,
            },
          }}
        />
      </label>
      <p id={`${id}-help`} className="mt-0.5 text-xs text-zinc-500 dark:text-ui-faint">
        {description}
      </p>
    </div>
  )
}

export default function DirectoryManager({
  open,
  directories,
  onOpenFFmpegTools,
  onCreate,
  onUpdate,
  onDelete,
  onProcess,
  onScan,
  onStopScan,
  onRefresh,
  serverOS = '',
}) {
  const useHostPaths = useStore((state) => hostPathsEnabled(state.config))
  const [scrapeDirectory, setScrapeDirectory] = useState(null)
  const [path, setPath] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [pickerTarget, setPickerTarget] = useState(null)
  const picking = pickerTarget !== null
  const [error, setError] = useState('')
  const [adding, setAdding] = useState(false)
  const [ffmpegPrompt, setFFmpegPrompt] = useState(null)
  const [checkingFFmpeg, setCheckingFFmpeg] = useState(false)

  const [editId, setEditId] = useState(null)
  const [editPath, setEditPath] = useState('')
  const [rowErrorId, setRowErrorId] = useState(null)
  const [rowErrorMsg, setRowErrorMsg] = useState('')
  const [savingId, setSavingId] = useState(null)
  const [savingEnabledId, setSavingEnabledId] = useState(null)
  const [deletePrompt, setDeletePrompt] = useState(null)
  const deletingId = deletePrompt?.pending ? deletePrompt.id : null
  const deleteTarget =
    deletePrompt && directories.find((d) => d.id === deletePrompt.id && !d.is_delete)
  const deleteBlocked = directoryWorkStatus(deleteTarget) !== 'idle'
  const [processingId, setProcessingId] = useState(null)
  const [scanningId, setScanningId] = useState(null)
  const [stoppingId, setStoppingId] = useState(null)
  const [scanSettingsDirectory, setScanSettingsDirectory] = useState(null)
  const [scanPrompt, setScanPrompt] = useState(null)
  const scanTarget =
    scanPrompt &&
    directories.find(
      (dir) => dir.id === scanPrompt.id && dir.path === scanPrompt.path && !dir.is_delete
    )
  const [scanSettingsCloudMode, setScanSettingsCloudMode] = useState(false)
  const [savingScanSettingsId, setSavingScanSettingsId] = useState(null)
  const [scanSettingsError, setScanSettingsError] = useState('')
  const scanSettingsSaving = submitting || savingScanSettingsId != null
  const [toolDirectory, setToolDirectory] = useState(null)
  const [duplicatesDirectory, setDuplicatesDirectory] = useState(null)
  const [duplicatesBusy, setDuplicatesBusy] = useState(false)
  const [cleanupDirectory, setCleanupDirectory] = useState(null)
  const [cleanupBusy, setCleanupBusy] = useState('')
  const [toolMode, setToolMode] = useState(DIRECTORY_PROCESS_SIDECAR)
  const [toolLayout, setToolLayout] = useState(DIRECTORY_PROCESS_LAYOUT_PREFIX)
  const [toolConfiguring, setToolConfiguring] = useState(false)
  const [toolMoveAttachments, setToolMoveAttachments] = useState(true)
  const [toolOverwriteNFO, setToolOverwriteNFO] = useState(false)
  const [toolExportFanart, setToolExportFanart] = useState(false)
  const [toolTargetFolder, setToolTargetFolder] = useState('JAV')
  const generateAfterOrganizing = toolMode === DIRECTORY_PROCESS_ORGANIZE_WITH_SIDECAR
  const selectedTool = generateAfterOrganizing ? DIRECTORY_PROCESS_ORGANIZE : toolMode
  const showSidecarOptions = toolMode === DIRECTORY_PROCESS_SIDECAR || generateAfterOrganizing
  const targetFolder = toolTargetFolder.trim() || 'JAV'
  const pathExample = {
    windows: 'D:\\Videos',
    darwin: '/Volumes/Videos',
    linux: '/mnt/videos',
  }[serverOS]
  const pathPlaceholder = useHostPaths
    ? zh(
        '输入宿主机目录路径，例如 /mnt/disk1/videos',
        'Enter a host folder path, e.g. /mnt/disk1/videos'
      )
    : pathExample
      ? zh(`输入目录路径，例如 ${pathExample}`, `Enter a folder path, e.g. ${pathExample}`)
      : zh('输入服务端的完整目录路径', 'Enter the full folder path on the server')
  const pathHelperText = zh(
    '建议优先使用“选择目录”，也可以手动输入完整目录路径。',
    'Use "Choose directory" when possible, or enter the full folder path manually.'
  )
  const displayPath = (value) => displayHostPath(value, useHostPaths)
  const apiPath = (value) => apiHostPath(value, useHostPaths)

  useEffect(() => {
    if (open) {
      setScrapeDirectory(null)
      setPickerTarget(null)
      setPath('')
      setError('')
      setAdding(false)
      setEditId(null)
      setEditPath('')
      setDeletePrompt(null)
      setScanPrompt(null)
      setRowErrorId(null)
      setRowErrorMsg('')
      setScanSettingsDirectory(null)
      setScanSettingsError('')
      setToolDirectory(null)
      setCleanupDirectory(null)
      setCleanupBusy('')
      setDuplicatesDirectory(null)
      setDuplicatesBusy(false)
      setToolMode(DIRECTORY_PROCESS_SIDECAR)
      setToolTargetFolder('JAV')
      setToolLayout(DIRECTORY_PROCESS_LAYOUT_PREFIX)
      setToolConfiguring(false)
      setToolMoveAttachments(true)
      setToolOverwriteNFO(false)
      setToolExportFanart(false)
    }
  }, [open])

  useEffect(() => {
    if (!open || !onRefresh || scrapeDirectory) return undefined

    let refreshing = false
    const refresh = async () => {
      if (refreshing) return
      refreshing = true
      try {
        await onRefresh()
      } catch {
        // Keep the last successful counts visible and retry on the next interval.
      } finally {
        refreshing = false
      }
    }

    refresh()
    const timer = window.setInterval(refresh, 1000)
    return () => window.clearInterval(timer)
  }, [onRefresh, open, scrapeDirectory])

  const checkFFmpeg = async () => {
    if (!onOpenFFmpegTools) return true
    setCheckingFFmpeg(true)
    try {
      const { ffmpeg } = await fetchTools()
      if (ffmpeg.installed || ffmpeg.upgrade_available) return true
      setFFmpegPrompt(ffmpeg)
      return false
    } finally {
      setCheckingFFmpeg(false)
    }
  }

  const handleAddDirectory = async () => {
    setError('')
    try {
      if (await checkFFmpeg()) setAdding(true)
    } catch (err) {
      setError(getErrorMessage(err))
    }
  }

  const handleSubmit = (e) => {
    e.preventDefault()
    setError('')
    if (!path.trim()) {
      setError(zh('路径不能为空', 'Path cannot be empty'))
      return
    }
    openScanSettings({ path: apiPath(path) })
  }

  const startEdit = (dir) => {
    setEditId(dir.id)
    setEditPath(displayPath(dir.path))
    setRowErrorId(null)
    setRowErrorMsg('')
  }

  const cancelEdit = () => {
    setEditId(null)
    setEditPath('')
    setRowErrorId(null)
    setRowErrorMsg('')
  }

  const handleEditSubmit = async (e) => {
    if (e?.preventDefault) e.preventDefault()
    if (!editId) return
    const trimmed = editPath.trim()
    if (!trimmed) {
      setRowErrorId(editId)
      setRowErrorMsg(zh('路径不能为空', 'Path cannot be empty'))
      return
    }
    setSavingId(editId)
    setRowErrorId(null)
    setRowErrorMsg('')
    try {
      const original = directories.find((directory) => directory.id === editId)
      const nextPath = apiPath(trimmed)
      if (original && nextPath === original.path) {
        cancelEdit()
        return
      }
      await onUpdate?.(editId, { path: nextPath })
      cancelEdit()
    } catch (err) {
      setRowErrorId(editId)
      setRowErrorMsg(getErrorMessage(err))
    } finally {
      setSavingId(null)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget?.id || deleteBlocked || deletingId != null) return
    const { id } = deleteTarget
    setRowErrorId(null)
    setRowErrorMsg('')
    setDeletePrompt({ id, pending: true })
    try {
      await onDelete(id)
      setDeletePrompt(null)
      if (editId === id) cancelEdit()
    } catch (err) {
      setDeletePrompt({ id, error: getErrorMessage(err) })
    }
  }

  const handleEnabledChange = async (dir, enabled) => {
    if (!dir?.id || dir.is_delete) return
    setSavingEnabledId(dir.id)
    setRowErrorId(null)
    setRowErrorMsg('')
    try {
      await onUpdate?.(dir.id, { enabled })
    } catch (err) {
      setRowErrorId(dir.id)
      setRowErrorMsg(getErrorMessage(err))
    } finally {
      setSavingEnabledId(null)
    }
  }

  const handleProcess = async (dir, mode, layout) => {
    if (!dir?.id || directoryWorkStatus(dir) !== 'idle') return

    setToolDirectory(null)
    if (mode === DIRECTORY_PROCESS_DUPLICATES) {
      setDuplicatesDirectory(dir)
      return
    }
    if (mode === DIRECTORY_PROCESS_CLEANUP) {
      setCleanupDirectory(dir)
      return
    }
    setProcessingId(dir.id)
    setRowErrorId(null)
    setRowErrorMsg('')
    try {
      await onProcess?.(
        dir.id,
        mode,
        layout,
        mode !== DIRECTORY_PROCESS_ORGANIZE && toolOverwriteNFO,
        mode === DIRECTORY_PROCESS_SIDECAR ? 'JAV' : targetFolder,
        mode !== DIRECTORY_PROCESS_ORGANIZE && toolExportFanart,
        toolMoveAttachments
      )
    } catch (err) {
      setRowErrorId(dir.id)
      setRowErrorMsg(getErrorMessage(err))
    } finally {
      setProcessingId(null)
    }
  }

  const openScanPrompt = async (dir) => {
    setRowErrorId(null)
    try {
      if (await checkFFmpeg()) setScanPrompt(dir)
    } catch (err) {
      setRowErrorId(dir.id)
      setRowErrorMsg(getErrorMessage(err))
    }
  }

  const handleScan = async (event) => {
    event.preventDefault()
    const dir = scanTarget
    const skipExistingEnrichment = new FormData(event.currentTarget).has('skip_existing_enrichment')
    setScanPrompt(null)
    if (!dir?.id || directoryWorkStatus(dir) !== 'idle') return

    setScanningId(dir.id)
    setRowErrorId(null)
    setRowErrorMsg('')
    try {
      await onScan?.(dir.id, skipExistingEnrichment)
    } catch (err) {
      setRowErrorId(dir.id)
      setRowErrorMsg(getErrorMessage(err))
    } finally {
      setScanningId(null)
    }
  }

  const handleStopScan = async (dir) => {
    if (!dir?.id || directoryWorkStatus(dir) !== 'scanning' || stoppingId === dir.id) return
    setStoppingId(dir.id)
    setRowErrorId(null)
    setRowErrorMsg('')
    try {
      await onStopScan?.(dir.id)
    } catch (err) {
      setRowErrorId(dir.id)
      setRowErrorMsg(getErrorMessage(err))
    } finally {
      setStoppingId(null)
    }
  }

  const openScanSettings = (dir) => {
    if (!dir || dir.is_delete) return
    setScanSettingsDirectory(dir)
    setScanSettingsCloudMode(Boolean(dir.cloud_scan_mode))
    setScanSettingsError('')
    setRowErrorId(null)
    setRowErrorMsg('')
  }

  const handleScanSettingsSubmit = async (event) => {
    event?.preventDefault?.()
    if (!scanSettingsDirectory || scanSettingsSaving) return
    const id = scanSettingsDirectory?.id
    if (id) setSavingScanSettingsId(id)
    else setSubmitting(true)
    setScanSettingsError('')
    try {
      const settings = { cloud_scan_mode: scanSettingsCloudMode }
      if (id) {
        await onUpdate?.(id, settings)
      } else {
        await onCreate?.({ path: scanSettingsDirectory.path, ...settings })
        setPath('')
        setAdding(false)
      }
      setScanSettingsDirectory(null)
    } catch (err) {
      setScanSettingsError(getErrorMessage(err))
    } finally {
      setSavingScanSettingsId(null)
      setSubmitting(false)
    }
  }

  const currentToolDirectory = directories.find((directory) => directory.id === toolDirectory?.id)
  const toolDirectoryWorking =
    processingId === toolDirectory?.id ||
    (currentToolDirectory != null && directoryWorkStatus(currentToolDirectory) !== 'idle')
  const currentScanSettingsDirectory =
    directories.find((directory) => directory.id === scanSettingsDirectory?.id) ||
    scanSettingsDirectory
  const scanSettingsWorkStatus = directoryWorkStatus(currentScanSettingsDirectory)
  const scanSettingsRunning = scanSettingsWorkStatus === 'scanning'

  return (
    <div className="space-y-3">
      {directories.length > 0 && (
        <div className="divide-y rounded border">
          {directories.map((d) => {
            const isEditing = editId === d.id
            const status = stoppingId === d.id ? 'stopping' : directoryWorkStatus(d)
            const scanActive = status === 'scanning' || status === 'stopping'
            const statusDisplay = directoryWorkStatusDisplay(status)
            const lastScanFinishedAt = formatScanFinishedAt(d.last_scan_summary)
            const scanModeDisplay = d.cloud_scan_mode
              ? zh('网盘模式', 'Cloud drive mode')
              : zh('普通模式', 'Normal mode')
            const working =
              savingId === d.id ||
              savingEnabledId === d.id ||
              deletingId === d.id ||
              processingId === d.id ||
              scanningId === d.id ||
              status !== 'idle'
            return (
              <div
                key={d.id}
                className={`relative flex flex-col gap-2 p-3 md:grid md:grid-cols-[minmax(0,1fr)_auto] md:items-start md:gap-x-4 ${
                  isEditing ? 'rounded border bg-gray-50 dark:bg-ui-canvas' : ''
                }`}
              >
                <div className="min-w-0 space-y-1 pr-12 md:pr-0">
                  {!isEditing ? (
                    <div className="flex min-w-0 items-center gap-2">
                      <div className="min-w-0 truncate text-sm font-medium">
                        {displayPath(d.path)}
                      </div>
                    </div>
                  ) : (
                    <form onSubmit={handleEditSubmit} className="space-y-2">
                      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                        <input
                          value={editPath}
                          onChange={(e) => setEditPath(e.target.value)}
                          className="form-field w-full rounded border px-3 py-2 text-sm sm:min-w-[420px] sm:flex-1"
                          placeholder={pathPlaceholder}
                        />
                        <button
                          type="button"
                          onClick={() => {
                            setRowErrorId(null)
                            setRowErrorMsg('')
                            setPickerTarget('edit')
                          }}
                          disabled={picking || working}
                          className="rounded border px-3 py-2 text-sm hover:bg-gray-100 disabled:opacity-60 dark:hover:bg-ui-hover"
                        >
                          {picking
                            ? zh('选择中…', 'Picking...')
                            : zh('选择目录', 'Choose directory')}
                        </button>
                      </div>
                      <div className="text-xs text-ui-primary-hover dark:text-blue-300">
                        {pathHelperText}
                      </div>
                    </form>
                  )}
                  <div className="flex flex-wrap items-center gap-2">
                    {!isEditing && (
                      <div className="flex items-center divide-x divide-zinc-200 text-xs text-zinc-500 dark:divide-ui-border dark:text-ui-faint">
                        {scanActive && (
                          <span
                            className="pr-3"
                            title={zh(
                              '本轮已遍历的文件数，包含非视频文件，不含文件夹',
                              'Files visited in this scan, including non-video files and excluding folders'
                            )}
                          >
                            {zh('已扫描文件', 'Scanned files')}{' '}
                            <strong className="font-semibold tabular-nums text-zinc-800 dark:text-ui-text">
                              {Number(d.scanned_file_count) || 0}
                            </strong>
                          </span>
                        )}
                        <span className={scanActive ? 'px-3' : 'pr-3'}>
                          {zh('已入库视频', 'Videos in library')}{' '}
                          <strong className="font-semibold tabular-nums text-zinc-800 dark:text-ui-text">
                            {Number(d.scanned_video_count) || 0}
                          </strong>
                        </span>
                        <span className="pl-3">
                          {zh('已刮削视频', 'Scraped videos')}{' '}
                          <strong className="font-semibold tabular-nums text-zinc-800 dark:text-ui-text">
                            {Number(d.scraped_video_count) || 0}
                          </strong>
                        </span>
                      </div>
                    )}
                    {!isEditing && (
                      <span
                        className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${statusDisplay.badge}`}
                      >
                        <span className={`mr-1.5 h-1.5 w-1.5 rounded-full ${statusDisplay.dot}`} />
                        <span role="status">{statusDisplay.label}</span>
                        {scanActive && (
                          <span className="ml-1.5 tabular-nums">
                            {formatScanElapsedTime(d.scan_elapsed_ms)}
                          </span>
                        )}
                      </span>
                    )}
                    {d.missing && (
                      <span className="inline-flex items-center rounded-full bg-red-50 px-2 py-0.5 text-xs font-medium text-red-700 dark:bg-red-950 dark:text-red-300">
                        {zh('目录缺失', 'Missing')}
                      </span>
                    )}
                    {d.is_delete && (
                      <span className="inline-flex items-center rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-700 dark:bg-ui-muted dark:text-ui-secondary">
                        {zh('已删除', 'Deleted')}
                      </span>
                    )}
                  </div>
                  {!isEditing && (
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-zinc-500 dark:text-ui-faint">
                      <div className="flex items-center">
                        <span>{zh('上次扫描：', 'Last scan:')}</span>
                        <Tooltip
                          arrow
                          describeChild
                          slotProps={{ tooltip: { sx: { maxWidth: 'none' } } }}
                          title={
                            lastScanFinishedAt ? (
                              <div className="whitespace-nowrap py-1 text-xs">
                                {zh('结束时间：', 'Finished at: ')}
                                <span className="tabular-nums">{lastScanFinishedAt}</span>
                                <span className="mx-2" aria-hidden="true">
                                  ·
                                </span>
                                {zh('耗时：', 'Duration: ')}
                                {formatScanDuration(d.last_scan_summary)}
                              </div>
                            ) : (
                              zh('暂无扫描记录', 'No scan record')
                            )
                          }
                        >
                          <IconButton
                            type="button"
                            size="small"
                            aria-label={zh('上次扫描详情', 'Last scan details')}
                            className="!-ml-1.5 !h-6 !w-6 !p-0.5 !text-zinc-500 hover:!bg-zinc-100 hover:!text-zinc-900 dark:!text-ui-faint dark:hover:!bg-ui-hover dark:hover:!text-ui-secondary"
                          >
                            <InfoOutlinedIcon sx={{ fontSize: 15 }} />
                          </IconButton>
                        </Tooltip>
                      </div>
                      <div className="flex min-w-0 items-center gap-1">
                        <span>{scanModeDisplay}</span>
                        <Tooltip title={zh('编辑扫描设置', 'Edit scan settings')} arrow>
                          <span className="inline-flex">
                            <IconButton
                              type="button"
                              size="small"
                              onClick={() => openScanSettings(d)}
                              disabled={d.is_delete || savingScanSettingsId === d.id}
                              aria-label={zh('编辑扫描设置', 'Edit scan settings')}
                              className="!h-6 !w-6 !p-0.5 !text-zinc-500 hover:!bg-zinc-100 hover:!text-zinc-900 disabled:!opacity-60 dark:!text-ui-faint dark:hover:!bg-ui-hover dark:hover:!text-ui-secondary"
                            >
                              {savingScanSettingsId === d.id ? (
                                <CircularProgress size={13} color="inherit" />
                              ) : (
                                <SettingsRoundedIcon sx={{ fontSize: 15 }} />
                              )}
                            </IconButton>
                          </span>
                        </Tooltip>
                        <button
                          type="button"
                          className="ml-2 shrink-0 text-xs font-medium text-ui-primary-hover hover:underline dark:text-blue-300"
                          onClick={() => setScrapeDirectory(d)}
                        >
                          {zh('刮削任务', 'Scrape tasks')}
                        </button>
                      </div>
                    </div>
                  )}
                  {rowErrorId === d.id && rowErrorMsg && (
                    <div className="text-xs text-red-600 dark:text-red-300">{rowErrorMsg}</div>
                  )}
                </div>
                <div className="contents md:flex md:flex-col md:items-end md:gap-2">
                  <label
                    className="absolute right-2 top-2 flex items-center gap-1 text-xs text-zinc-600 dark:text-ui-secondary md:static"
                    title={zh(
                      '是否显示此目录里的内容',
                      'Whether to show content from this directory'
                    )}
                  >
                    <span>{zh('启用', 'Enabled')}</span>
                    <Switch
                      size="small"
                      checked={d.enabled !== false}
                      onChange={(event) => handleEnabledChange(d, event.target.checked)}
                      disabled={d.is_delete || savingEnabledId === d.id}
                      inputProps={{
                        'aria-label': zh(
                          '是否显示此目录里的内容',
                          'Whether to show content from this directory'
                        ),
                      }}
                    />
                  </label>
                  <div className="mt-2 flex w-full flex-nowrap items-center justify-end gap-2 overflow-x-auto whitespace-nowrap pb-1 md:w-auto md:overflow-visible [&>button]:shrink-0 [&>span]:shrink-0">
                    {!isEditing ? (
                      <>
                        {scanActive ? (
                          <DirectoryRowIconButton
                            label={
                              status === 'stopping'
                                ? zh('正在停止…', 'Stopping...')
                                : zh('停止扫描', 'Stop scan')
                            }
                            onClick={() => handleStopScan(d)}
                            disabled={d.is_delete || status === 'stopping' || !onStopScan}
                          >
                            <StopRoundedIcon fontSize="small" />
                          </DirectoryRowIconButton>
                        ) : (
                          scanningId !== d.id && (
                            <DirectoryRowIconButton
                              label={zh(
                                '开始扫描（点击立刻进行一次目录扫描和 JAV 刮削）',
                                'Start scan (click to immediately scan the directory and scrape JAV metadata)'
                              )}
                              onClick={() => openScanPrompt(d)}
                              disabled={d.is_delete || working || checkingFFmpeg}
                            >
                              <PlayArrowRoundedIcon fontSize="small" />
                            </DirectoryRowIconButton>
                          )
                        )}
                        <DirectoryRowIconButton
                          label={zh('工具', 'Tools')}
                          onClick={() => {
                            setToolDirectory(d)
                            setToolMode(DIRECTORY_PROCESS_SIDECAR)
                            setToolTargetFolder('JAV')
                            setToolLayout(DIRECTORY_PROCESS_LAYOUT_PREFIX)
                            setToolConfiguring(false)
                            setToolMoveAttachments(true)
                            setToolOverwriteNFO(false)
                            setToolExportFanart(false)
                            setRowErrorId(null)
                            setRowErrorMsg('')
                          }}
                          disabled={d.is_delete || working}
                        >
                          {processingId === d.id ? (
                            <CircularProgress size={16} color="inherit" />
                          ) : (
                            <BuildRoundedIcon fontSize="small" />
                          )}
                        </DirectoryRowIconButton>
                        <DirectoryRowIconButton
                          label={zh('编辑', 'Edit')}
                          onClick={() => startEdit(d)}
                          disabled={d.is_delete || working}
                        >
                          <EditRoundedIcon fontSize="small" />
                        </DirectoryRowIconButton>
                        <DirectoryRowIconButton
                          label={
                            deletingId === d.id
                              ? zh('删除中…', 'Deleting...')
                              : zh('删除', 'Delete')
                          }
                          aria-haspopup="dialog"
                          onClick={() => setDeletePrompt({ id: d.id })}
                          disabled={d.is_delete || working || !onDelete}
                        >
                          {deletingId === d.id ? (
                            <CircularProgress size={16} color="inherit" />
                          ) : (
                            <DeleteOutlineRoundedIcon fontSize="small" />
                          )}
                        </DirectoryRowIconButton>
                      </>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={handleEditSubmit}
                          disabled={working}
                          className="rounded bg-ui-primary px-3 py-1.5 text-xs text-white disabled:opacity-60"
                        >
                          {savingId === d.id ? zh('保存中…', 'Saving...') : zh('保存', 'Save')}
                        </button>
                        <button
                          type="button"
                          onClick={cancelEdit}
                          disabled={working}
                          className="rounded border px-3 py-1.5 text-xs text-gray-700 hover:bg-gray-50 disabled:opacity-60 dark:text-ui-secondary dark:hover:bg-ui-hover"
                        >
                          {zh('取消', 'Cancel')}
                        </button>
                      </>
                    )}
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
      {adding && (
        <form
          onSubmit={handleSubmit}
          className="flex flex-col gap-2 rounded border bg-gray-50 p-3 dark:bg-ui-canvas"
        >
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <input
              id="dir-path-input"
              value={path}
              onChange={(e) => setPath(e.target.value)}
              placeholder={pathPlaceholder}
              className="form-field flex-1 rounded border px-3 py-2"
            />
            <button
              type="button"
              onClick={() => {
                setError('')
                setPickerTarget('add')
              }}
              disabled={picking || submitting}
              className="rounded border px-3 py-2 text-sm hover:bg-gray-100 disabled:opacity-60 dark:hover:bg-ui-hover"
            >
              {picking ? zh('选择中…', 'Picking...') : zh('选择目录', 'Choose directory')}
            </button>
          </div>
          <div className="text-xs text-ui-primary-hover dark:text-blue-300">{pathHelperText}</div>
          {error && <div className="text-sm text-red-600 dark:text-red-300">{error}</div>}
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => {
                setAdding(false)
                setPath('')
                setError('')
              }}
              className="rounded border px-3 py-1.5 text-sm hover:bg-gray-50 dark:hover:bg-ui-hover"
            >
              {zh('取消', 'Cancel')}
            </button>
            <button
              type="submit"
              disabled={submitting || picking}
              className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white disabled:opacity-60"
            >
              {submitting ? zh('创建中…', 'Creating...') : zh('保存', 'Save')}
            </button>
          </div>
        </form>
      )}
      {!adding && error && (
        <p role="alert" className="text-sm text-red-600 dark:text-red-300">
          {error}
        </p>
      )}
      {!adding && (
        <div className="flex justify-end">
          <button
            type="button"
            disabled={checkingFFmpeg}
            onClick={handleAddDirectory}
            className="rounded border px-3 py-1.5 text-sm hover:bg-gray-50 dark:hover:bg-ui-hover"
          >
            {zh('添加目录', 'Add Directory')}
          </button>
        </div>
      )}
      {open && deleteTarget && (
        <AppModal
          ariaLabelledby="directory-delete-title"
          contentProps={{
            'aria-describedby': 'directory-delete-path directory-delete-description',
          }}
          className="p-4"
          contentClassName="max-h-[90dvh] w-full max-w-md overflow-y-auto rounded-2xl bg-white p-5 shadow-xl dark:bg-ui-surface"
          onClose={() => setDeletePrompt(null)}
          closeDisabled={deletePrompt.pending}
          zIndex={1400}
        >
          <h3
            id="directory-delete-title"
            className="flex items-center gap-2 font-semibold text-zinc-900 dark:text-ui-text"
          >
            <DeleteOutlineRoundedIcon fontSize="small" className="text-red-600 dark:text-red-400" />
            {zh('确认删除目录？', 'Delete directory?')}
          </h3>
          <p
            id="directory-delete-path"
            className="mt-4 max-h-[25dvh] overflow-y-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-100 px-3 py-2 text-sm font-medium text-zinc-900 dark:bg-ui-muted dark:text-ui-text"
          >
            {displayPath(deleteTarget.path)}
          </p>
          <p
            id="directory-delete-description"
            className="mt-3 text-sm leading-6 text-zinc-600 dark:text-ui-secondary"
          >
            {zh(
              '此操作只会清除部分 JavBoss 的运行数据，不会移除您的任何目录文件。',
              'This only clears some temporary JavBoss data. It does not remove any of your folders or files.'
            )}
            <strong className="mt-2 block font-semibold text-zinc-800 dark:text-ui-text">
              {zh(
                '视频的相关数据不会丢失，以后再次被扫描到时会自动恢复。',
                'JavBoss keeps each video’s data and automatically restores it the next time it scans that video.'
              )}
            </strong>
          </p>
          {(deleteBlocked || deletePrompt.error) && (
            <p role="alert" className="mt-3 text-sm text-red-600 dark:text-red-300">
              {deleteBlocked
                ? zh('目录正在处理任务，请稍后再试。', 'This directory is busy. Try again later.')
                : deletePrompt.error}
            </p>
          )}
          <div className="mt-5 flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setDeletePrompt(null)}
              disabled={deletePrompt.pending}
              className="rounded border px-3 py-1.5 text-sm text-zinc-700 hover:bg-zinc-50 disabled:opacity-60 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
            >
              {zh('取消', 'Cancel')}
            </button>
            <button
              type="button"
              onClick={handleDelete}
              disabled={deleteBlocked || deletePrompt.pending}
              className="rounded bg-red-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-60"
            >
              {deletePrompt.pending ? zh('删除中…', 'Deleting...') : zh('确认删除', 'Delete')}
            </button>
          </div>
        </AppModal>
      )}
      {open && scrapeDirectory && (
        <DirectoryScrapeTasksModal
          directory={scrapeDirectory}
          onClose={() => setScrapeDirectory(null)}
        />
      )}
      {ffmpegPrompt && (
        <AppModal
          ariaLabelledby="directory-ffmpeg-title"
          contentProps={{ 'aria-describedby': 'directory-ffmpeg-description' }}
          className="p-4"
          contentClassName="w-full max-w-sm rounded-2xl bg-white p-5 shadow-xl dark:bg-ui-surface"
          onClose={() => setFFmpegPrompt(null)}
          zIndex={1400}
        >
          <h3 id="directory-ffmpeg-title" className="font-semibold text-zinc-900 dark:text-ui-text">
            {ffmpegPrompt.downloading
              ? zh('正在下载 FFmpeg', 'Downloading FFmpeg')
              : zh('尚未安装 FFmpeg', 'FFmpeg is not installed')}
          </h3>
          <p
            id="directory-ffmpeg-description"
            className="mt-2 text-sm text-zinc-600 dark:text-ui-secondary"
          >
            {ffmpegPrompt.downloading
              ? zh('请等待安装完成后再继续。', 'Wait for installation to finish before continuing.')
              : zh(
                  'macOS 需要 FFmpeg 生成视频缩略图。请先到「工具」下载并安装。',
                  'FFmpeg is needed to generate video thumbnails on macOS. Download and install it in Tools.'
                )}
          </p>
          <div className="mt-5 flex justify-end gap-2">
            <button
              type="button"
              className="rounded border px-3 py-1.5 text-sm"
              onClick={() => setFFmpegPrompt(null)}
            >
              {zh('取消', 'Cancel')}
            </button>
            <button
              type="button"
              className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white"
              onClick={() => {
                setFFmpegPrompt(null)
                onOpenFFmpegTools()
              }}
            >
              {ffmpegPrompt.downloading
                ? zh('查看下载进度', 'View progress')
                : zh('前往下载安装', 'Go to download')}
            </button>
          </div>
        </AppModal>
      )}
      {(toolDirectory || cleanupDirectory || duplicatesDirectory) && (
        <AppModal
          ariaLabelledby={
            duplicatesDirectory
              ? 'directory-duplicates-title'
              : cleanupDirectory
                ? 'directory-cleanup-title'
                : 'directory-tools-title'
          }
          className="p-4"
          closeDisabled={
            duplicatesDirectory
              ? duplicatesBusy
              : cleanupDirectory
                ? Boolean(cleanupBusy)
                : toolDirectoryWorking
          }
          contentClassName={`flex max-h-[calc(100dvh-2rem)] w-full ${duplicatesDirectory ? 'max-w-3xl' : cleanupDirectory ? 'max-w-2xl' : 'max-w-lg'} flex-col overflow-hidden rounded-2xl bg-white dark:bg-ui-surface shadow-xl`}
          onClose={() => {
            setToolDirectory(null)
            setCleanupDirectory(null)
            setDuplicatesDirectory(null)
          }}
          zIndex={1400}
        >
          {duplicatesDirectory ? (
            <DirectoryDuplicatesPanel
              directory={duplicatesDirectory}
              displayPath={displayPath}
              busy={duplicatesBusy}
              setBusy={setDuplicatesBusy}
              onBack={() => {
                setToolDirectory(duplicatesDirectory)
                setToolMode(DIRECTORY_PROCESS_DUPLICATES)
                setToolConfiguring(false)
                setDuplicatesDirectory(null)
              }}
              onClose={() => setDuplicatesDirectory(null)}
            />
          ) : cleanupDirectory ? (
            <DirectoryCleanupPanel
              directory={cleanupDirectory}
              busy={cleanupBusy}
              setBusy={setCleanupBusy}
              displayPath={displayPath(cleanupDirectory.path)}
              onBack={() => {
                setToolDirectory(cleanupDirectory)
                setToolMode(DIRECTORY_PROCESS_CLEANUP)
                setToolConfiguring(false)
                setCleanupDirectory(null)
              }}
              onClose={() => setCleanupDirectory(null)}
            />
          ) : (
            <>
              <header className="flex shrink-0 items-start justify-between gap-3 px-5 pb-3 pt-5">
                <div className="min-w-0">
                  <div
                    id="directory-tools-title"
                    className="text-base font-semibold text-zinc-900 dark:text-ui-text"
                  >
                    {toolConfiguring
                      ? directoryProcessOptions().find((option) => option.mode === selectedTool)
                          ?.title
                      : zh('目录工具', 'Directory Tools')}
                  </div>
                  <div className="mt-1 truncate text-xs text-zinc-500 dark:text-ui-faint">
                    {displayPath(toolDirectory.path)}
                  </div>
                </div>
                <IconButton
                  type="button"
                  aria-label={zh('关闭目录工具', 'Close directory tools')}
                  onClick={() => setToolDirectory(null)}
                  size="small"
                  disabled={toolDirectoryWorking}
                  className="!shrink-0"
                >
                  <CloseRoundedIcon fontSize="small" />
                </IconButton>
              </header>
              <form
                id="directory-process-options"
                className="min-h-0 overflow-y-auto px-5 pb-4"
                onSubmit={(event) => {
                  event.preventDefault()
                  if (toolConfiguring) handleProcess(toolDirectory, toolMode, toolLayout)
                }}
              >
                {!toolConfiguring && (
                  <div className="space-y-2">
                    {directoryProcessOptions().map((option) => (
                      <label
                        key={option.mode}
                        htmlFor={`directory-process-${option.mode}`}
                        aria-label={option.title}
                        className={`flex cursor-pointer gap-3 rounded-xl border p-3 transition ${
                          selectedTool === option.mode
                            ? 'border-blue-400 bg-blue-50 dark:border-ui-blue-border dark:bg-ui-blue-surface'
                            : 'border-zinc-200 hover:bg-zinc-50 dark:border-ui-border dark:hover:bg-ui-hover'
                        }`}
                      >
                        <input
                          id={`directory-process-${option.mode}`}
                          type="radio"
                          name="directory-process-mode"
                          value={option.mode}
                          checked={selectedTool === option.mode}
                          onChange={() => {
                            setToolMode(option.mode)
                            setToolMoveAttachments(true)
                            setToolOverwriteNFO(false)
                            setToolExportFanart(false)
                          }}
                          className="mt-0.5"
                        />
                        <span>
                          <span className="block text-sm font-medium text-zinc-900 dark:text-ui-text">
                            {option.title}
                          </span>
                          <span className="mt-0.5 block text-xs leading-5 text-zinc-600 dark:text-ui-secondary">
                            {option.description}
                          </span>
                        </span>
                      </label>
                    ))}
                  </div>
                )}
                {toolConfiguring && selectedTool === DIRECTORY_PROCESS_ORGANIZE && (
                  <div>
                    <div className="mb-4 flex items-center justify-between gap-6">
                      <div className="min-w-0">
                        <label
                          htmlFor="directory-process-target-folder"
                          className="block text-sm font-medium text-zinc-900 dark:text-ui-text"
                        >
                          {zh('目标文件夹', 'Target folder')}
                        </label>
                        <p className="mt-1 text-xs text-zinc-500 dark:text-ui-faint">
                          {zh(
                            '位于所选目录下，留空时使用 JAV。',
                            'Inside the selected directory. Leave blank to use JAV.'
                          )}
                        </p>
                      </div>
                      <input
                        id="directory-process-target-folder"
                        type="text"
                        value={toolTargetFolder}
                        onChange={(event) => setToolTargetFolder(event.target.value)}
                        placeholder="JAV"
                        pattern={String.raw`[^<>:"\/\\\|?*\x00-\x1F]*`}
                        title={zh(
                          '请填写文件夹名称，不包含路径分隔符或特殊字符',
                          'Enter a folder name without path separators or special characters'
                        )}
                        className="form-field w-40 min-w-0 max-w-[50%] shrink-0 rounded-lg border border-zinc-300 px-3 py-2 text-sm outline-none focus:border-blue-500 focus:ring-1 focus:ring-inset focus:ring-blue-500"
                      />
                    </div>
                    <div className="text-sm font-medium text-zinc-900 dark:text-ui-text">
                      {zh('整理方式', 'Organization layout')}
                    </div>
                    <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-3">
                      {directoryProcessLayoutOptions(targetFolder).map((option) => (
                        <label
                          key={option.layout}
                          htmlFor={`directory-process-layout-${option.layout}`}
                          className={`min-w-0 cursor-pointer rounded-xl border p-3 transition ${
                            toolLayout === option.layout
                              ? 'border-blue-400 bg-blue-50 dark:border-ui-blue-border dark:bg-ui-blue-surface'
                              : 'border-zinc-200 hover:bg-zinc-50 dark:border-ui-border dark:hover:bg-ui-hover'
                          }`}
                        >
                          <span className="flex items-center gap-2">
                            <input
                              id={`directory-process-layout-${option.layout}`}
                              type="radio"
                              name="directory-process-layout"
                              value={option.layout}
                              checked={toolLayout === option.layout}
                              onChange={() => setToolLayout(option.layout)}
                            />
                            <span className="text-sm font-medium text-zinc-900 dark:text-ui-text">
                              {option.title}
                            </span>
                          </span>
                          <span className="mt-1 block break-all text-[10px] text-zinc-500 dark:text-ui-faint">
                            {option.example}
                          </span>
                        </label>
                      ))}
                    </div>
                    {toolLayout === DIRECTORY_PROCESS_LAYOUT_IDOL && (
                      <div className="mt-2 text-xs leading-5 text-zinc-500 dark:text-ui-faint">
                        {zh(
                          '最多拼接 3 位女优名；超过 3 位时统一归入“多女优”，没有女优信息时归入“未知女优”。',
                          'Up to 3 sorted idol names are joined with "，". Works with more than 3 idols go under "多女优", and works without idol metadata go under "未知女优".'
                        )}
                      </div>
                    )}
                    <label className="mt-4 flex items-start gap-2 text-sm font-medium text-zinc-900 dark:text-ui-text">
                      <input
                        id="directory-process-move-attachments"
                        type="checkbox"
                        checked={toolMoveAttachments}
                        onChange={(event) => setToolMoveAttachments(event.target.checked)}
                        className="mt-1"
                      />
                      {zh(
                        '同时移动字幕、封面、NFO 等同名附属文件',
                        'Move matching subtitles, covers, NFO files and other companion files'
                      )}
                    </label>
                    {!toolMoveAttachments && (
                      <p className="mt-2 text-xs leading-5 text-zinc-500 dark:text-ui-faint">
                        {generateAfterOrganizing
                          ? zh(
                              '已有附属文件会留在原处，仍会在目标文件夹生成 NFO 和封面。',
                              'Existing files stay in place. NFO files and covers will still be generated in the destination folder.'
                            )
                          : zh(
                              '只移动视频，附属文件留在原处。',
                              'Only videos will move. Companion files stay in place.'
                            )}
                      </p>
                    )}
                    <label className="mt-4 flex items-start gap-2 text-sm font-medium text-zinc-900 dark:text-ui-text">
                      <input
                        id="directory-process-generate-sidecar"
                        type="checkbox"
                        checked={generateAfterOrganizing}
                        onChange={(event) => {
                          setToolMode(
                            event.target.checked
                              ? DIRECTORY_PROCESS_ORGANIZE_WITH_SIDECAR
                              : DIRECTORY_PROCESS_ORGANIZE
                          )
                          setToolOverwriteNFO(false)
                          setToolExportFanart(false)
                        }}
                        className="mt-1"
                      />
                      {zh(
                        '整理后生成 NFO 和封面',
                        'Generate NFO files and covers after organizing'
                      )}
                    </label>
                  </div>
                )}
                {toolConfiguring && showSidecarOptions && (
                  <div
                    className={
                      generateAfterOrganizing
                        ? 'ml-1.5 mt-3 border-l border-zinc-200 pl-4 dark:border-ui-border'
                        : ''
                    }
                  >
                    <label className="flex items-start gap-2 text-sm font-medium text-zinc-900 dark:text-ui-text">
                      <input
                        type="checkbox"
                        id="directory-process-overwrite-nfo"
                        checked={toolOverwriteNFO}
                        onChange={(event) => setToolOverwriteNFO(event.target.checked)}
                        className="mt-1"
                      />
                      {zh(
                        '覆盖非 JavBoss 生成的 NFO',
                        'Overwrite NFO files not generated by JavBoss'
                      )}
                    </label>
                    <p className="mt-2 text-xs leading-5 text-zinc-500 dark:text-ui-faint">
                      {zh(
                        '默认保留其他工具生成的 NFO，勾选后强行覆盖。',
                        'NFO files from other tools are kept by default. Enabling this option overwrites any custom metadata in those files.'
                      )}
                    </p>
                    <label className="mt-4 flex items-start gap-2 text-sm font-medium text-zinc-900 dark:text-ui-text">
                      <input
                        id="directory-process-export-fanart"
                        type="checkbox"
                        checked={toolExportFanart}
                        onChange={(event) => setToolExportFanart(event.target.checked)}
                        className="mt-1"
                      />
                      {zh('导出横版背景图（fanart）', 'Export landscape backdrop (fanart)')}
                    </label>
                    <p className="mt-2 text-xs leading-5 text-zinc-500 dark:text-ui-faint">
                      {zh(
                        '默认生成竖版海报；勾选后额外导出原始横版封面。',
                        'A portrait poster is generated by default. Enable to also export the original landscape cover.'
                      )}
                    </p>
                  </div>
                )}
                {toolConfiguring && selectedTool === DIRECTORY_PROCESS_ORGANIZE && (
                  <div className="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-xs leading-5 text-amber-800 dark:bg-amber-950 dark:text-amber-300">
                    <h3 className="font-semibold">{zh('注意事项', 'Important notes')}</h3>
                    <ol className="mt-1 list-decimal space-y-1 break-words pl-4">
                      <li>
                        {zh(
                          '为了保证整理结果的准确性，将自动扫描目录后再进行整理。',
                          'JavBoss will automatically scan the folder before organizing files to ensure accurate results.'
                        )}
                      </li>
                      <li>
                        {zh(
                          `整理后的文件统一位于 “所选目录/${targetFolder}” 中。任务完成后，会生成 “所选目录/JavBoss-整理报告.txt”，可查看未整理文件及失败原因。`,
                          `Organized files are stored in “selected directory/${targetFolder}”. When the task finishes, “selected directory/JavBoss-整理报告.txt” is generated so you can review files that were not organized and the reasons.`
                        )}
                      </li>
                    </ol>
                  </div>
                )}
              </form>
              <footer className="flex shrink-0 justify-end gap-2 border-t border-zinc-100 px-5 py-4 dark:border-ui-border">
                <button
                  type="button"
                  onClick={() =>
                    toolConfiguring ? setToolConfiguring(false) : setToolDirectory(null)
                  }
                  className="rounded border px-3 py-1.5 text-sm text-zinc-700 hover:bg-zinc-50 dark:text-ui-secondary dark:hover:bg-ui-hover"
                >
                  {toolConfiguring ? zh('上一步', 'Back') : zh('取消', 'Cancel')}
                </button>
                <button
                  type={toolConfiguring ? 'submit' : 'button'}
                  form="directory-process-options"
                  onClick={(event) => {
                    if (toolConfiguring) return
                    event.preventDefault()
                    if (
                      toolMode === DIRECTORY_PROCESS_CLEANUP ||
                      toolMode === DIRECTORY_PROCESS_DUPLICATES
                    ) {
                      handleProcess(toolDirectory, toolMode, toolLayout)
                    } else {
                      setToolConfiguring(true)
                    }
                  }}
                  disabled={toolDirectoryWorking}
                  className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white hover:bg-ui-primary-hover disabled:opacity-60"
                >
                  {toolConfiguring ? zh('执行', 'Run') : zh('下一步', 'Next')}
                </button>
              </footer>
            </>
          )}
        </AppModal>
      )}
      {open && scanTarget && (
        <AppModal
          ariaLabelledby="directory-manual-scan-title"
          className="p-4"
          contentClassName="max-h-full w-full max-w-sm overflow-y-auto rounded-2xl bg-white p-5 shadow-xl dark:bg-ui-surface"
          contentComponent="form"
          contentProps={{ onSubmit: handleScan }}
          onClose={() => setScanPrompt(null)}
          zIndex={1410}
        >
          <h3
            id="directory-manual-scan-title"
            className="text-base font-semibold text-zinc-900 dark:text-ui-text"
          >
            {zh('扫描目录', 'Scan directory')}
          </h3>
          <p className="mt-2 break-all rounded-lg bg-zinc-50 px-3 py-2 text-xs text-zinc-600 dark:bg-ui-canvas dark:text-ui-secondary">
            {displayPath(scanTarget.path)}
          </p>
          <label className="mt-4 flex cursor-pointer items-start gap-2 text-sm font-medium text-zinc-900 dark:text-ui-text">
            <input
              type="checkbox"
              name="skip_existing_enrichment"
              defaultChecked
              aria-describedby="directory-skip-help"
              className="mt-0.5 h-4 w-4 shrink-0 accent-ui-primary"
            />
            {zh('不重复补全影片资料', 'Skip previous enrichment attempts')}
          </label>
          <p
            id="directory-skip-help"
            className="mt-1 pl-6 text-xs leading-5 text-zinc-500 dark:text-ui-secondary"
          >
            {zh(
              '可加快本次扫描。之前尝试过补全资料的影片都会跳过，包括补全失败的影片。可在「刮削任务」中点击「全部重试」。',
              'Applies to this scan only. Skipping previous enrichment attempts can significantly speed up scanning. Click “Retry all” in the Scrape tasks dialog to retry all failed and partially successful tasks.'
            )}
          </p>
          <div className="mt-5 flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setScanPrompt(null)}
              className="rounded border px-3 py-1.5 text-sm hover:bg-zinc-100 dark:border-ui-border dark:text-ui-text dark:hover:bg-ui-hover"
            >
              {zh('取消', 'Cancel')}
            </button>
            <button
              type="submit"
              disabled={directoryWorkStatus(scanTarget) !== 'idle' || scanningId === scanTarget.id}
              className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white hover:bg-ui-primary-hover disabled:opacity-60"
            >
              {zh('开始扫描', 'Start scan')}
            </button>
          </div>
        </AppModal>
      )}
      {scanSettingsDirectory && (
        <AppModal
          ariaLabelledby="directory-scan-settings-title"
          className="p-4"
          closeDisabled={scanSettingsSaving}
          contentClassName="max-h-full w-full max-w-sm overflow-y-auto rounded-2xl bg-white dark:bg-ui-surface p-5 shadow-xl"
          contentComponent="form"
          contentProps={{ onSubmit: handleScanSettingsSubmit }}
          onClose={() => {
            setScanSettingsDirectory(null)
            setScanSettingsError('')
          }}
          zIndex={1410}
        >
          <div
            id="directory-scan-settings-title"
            className="text-base font-semibold text-zinc-900 dark:text-ui-text"
          >
            {zh('扫描设置', 'Scan Settings')}
          </div>
          <div
            title={displayPath(currentScanSettingsDirectory.path)}
            className="mt-2 truncate rounded-lg bg-zinc-50 px-3 py-2 text-xs text-zinc-500 dark:bg-ui-canvas dark:text-ui-faint"
          >
            {displayPath(currentScanSettingsDirectory.path)}
          </div>
          {!scanSettingsDirectory.id && (
            <p className="mt-2 text-xs text-zinc-500 dark:text-ui-faint">
              {zh(
                '确认设置后添加目录并开始首次扫描。',
                'Confirm these settings to add the directory and start its first scan.'
              )}
            </p>
          )}
          <div className="mt-4 rounded-xl border border-zinc-200 dark:border-ui-border">
            <ScanSettingSwitch
              id="directory-cloud-scan"
              name="cloud_scan_mode"
              label={zh('网盘模式', 'Cloud drive mode')}
              description={zh(
                '网盘挂载目录建议勾选，扫描过程中会降低文件探测频率，避免触发网盘风控。',
                'Recommended for mounted cloud drive directories. Reduces file probing frequency during scans to avoid triggering cloud drive restrictions.'
              )}
              checked={scanSettingsCloudMode}
              onChange={setScanSettingsCloudMode}
              disabled={scanSettingsSaving}
            />
          </div>
          {scanSettingsRunning && (
            <div className="mt-3 flex items-center gap-2 text-xs text-ui-primary-hover dark:text-blue-300">
              <span className="h-1.5 w-1.5 shrink-0 animate-pulse rounded-full bg-blue-500" />
              <span>
                {zh(
                  '修改设置不会中断当前目录扫描，后续扫描将使用新的设置。',
                  'Changing settings will not interrupt the current directory scan. Subsequent scans will use the new settings.'
                )}
              </span>
            </div>
          )}
          {scanSettingsError && (
            <div role="alert" className="mt-3 text-sm text-red-600 dark:text-red-300">
              {scanSettingsError}
            </div>
          )}
          <div className="mt-5 flex justify-end gap-2">
            <button
              type="button"
              onClick={() => {
                setScanSettingsDirectory(null)
                setScanSettingsError('')
              }}
              disabled={scanSettingsSaving}
              className="rounded border px-3 py-1.5 text-sm text-zinc-700 hover:bg-zinc-50 disabled:opacity-60 dark:text-ui-secondary dark:hover:bg-ui-hover"
            >
              {zh('取消', 'Cancel')}
            </button>
            <button
              type="submit"
              disabled={scanSettingsSaving}
              className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white hover:bg-ui-primary-hover disabled:opacity-60"
            >
              {scanSettingsSaving
                ? zh('保存中…', 'Saving...')
                : scanSettingsDirectory.id
                  ? zh('保存', 'Save')
                  : zh('保存并扫描', 'Save and scan')}
            </button>
          </div>
        </AppModal>
      )}
      {open && pickerTarget && (
        <DirectoryPickerModal
          initialPath={pickerTarget === 'edit' ? editPath : path}
          onClose={() => setPickerTarget(null)}
          onSelect={(selectedPath) => {
            if (pickerTarget === 'edit') setEditPath(displayPath(selectedPath))
            else {
              setPath(displayPath(selectedPath))
              openScanSettings({ path: selectedPath })
            }
            setPickerTarget(null)
          }}
        />
      )}
    </div>
  )
}
