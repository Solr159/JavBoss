import { batchLibraryMutations } from '@/query/libraryInvalidation'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Checkbox, CircularProgress, IconButton, Pagination } from '@mui/material'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import { fetchDirectoryDuplicates } from '@/features/directories/api'
import { deleteVideoLocation } from '@/features/video/api'
import { useStore } from '@/store'
import { formatBytes } from '@/utils/display'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

const GROUPS_PER_PAGE = 100

export default function DirectoryDuplicatesPanel({
  directory,
  displayPath,
  busy,
  setBusy,
  onBack,
  onClose,
}) {
  const [allGroups, setGroups] = useState([])
  const [currentDirectoryOnly, setCurrentDirectoryOnly] = useState(true)
  const [page, setPage] = useState(1)
  const [sort, setSort] = useState('default')
  const listRef = useRef(null)
  const [selected, setSelected] = useState(new Set())
  const [retainedLocations, setRetainedLocations] = useState(new Map())
  const [loading, setLoading] = useState(true)
  const [revision, setRevision] = useState(0)
  const [error, setError] = useState('')
  const [result, setResult] = useState(null)
  const [completed, setCompleted] = useState(0)
  const [deleteTotal, setDeleteTotal] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setGroups([])
    setPage(1)
    setSelected(new Set())
    setRetainedLocations(new Map())
    setError('')
    setResult(null)
    fetchDirectoryDuplicates(directory.id, { signal: controller.signal })
      .then((data) => {
        if (!controller.signal.aborted) setGroups(data.groups)
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [directory.id, revision])

  const groups = useMemo(() => {
    if (!currentDirectoryOnly) return allGroups
    return allGroups
      .map((group) => ({
        ...group,
        locations: group.locations.filter((loc) => loc.directory_id === directory.id),
      }))
      .filter((group) => group.locations.length > 1)
  }, [allGroups, directory.id, currentDirectoryOnly])

  const sortLabels = {
    default: zh('默认排序', 'Default order'),
    duration: zh('时长（从短到长）', 'Duration (shortest first)'),
    count: zh('重复数量（从多到少）', 'Copies (most first)'),
  }
  const sortedGroups = useMemo(() => {
    if (sort === 'default') return groups
    return [...groups].sort((a, b) => {
      const difference =
        sort === 'duration'
          ? a.duration_sec - b.duration_sec
          : b.locations.length - a.locations.length
      return difference || a.video_id - b.video_id
    })
  }, [groups, sort])

  const pageCount = Math.max(1, Math.ceil(groups.length / GROUPS_PER_PAGE))
  const currentPage = Math.min(page, pageCount)
  const pageStart = (currentPage - 1) * GROUPS_PER_PAGE
  const visibleGroups = sortedGroups.slice(pageStart, pageStart + GROUPS_PER_PAGE)

  useEffect(() => {
    // The modal body scrolls independently; each new page starts at its top.
    listRef.current?.scrollTo({ top: 0 })
  }, [currentPage, sort, currentDirectoryOnly])

  const targets = groups.flatMap((group) =>
    group.locations
      .filter((loc) => !loc.missing)
      .map((loc) => ({ ...loc, videoId: group.video_id, size: group.size }))
  )
  const chosen = targets.filter((loc) => selected.has(loc.id))
  const toggle = (id) =>
    setSelected((current) => {
      const next = new Set(current)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  const selectExtras = () => {
    const next = new Set()
    const retained = new Map()
    for (const group of groups) {
      const available = group.locations.filter((loc) => !loc.missing)
      // Compare file names, excluding parent paths; ties keep the first location.
      let keep = null
      let shortestLength = Infinity
      for (const loc of available) {
        const filename = loc.filename || loc.path.split(/[\\/]/).pop() || ''
        const length = Array.from(filename).length
        if (length < shortestLength) {
          keep = loc
          shortestLength = length
        }
      }
      if (keep) retained.set(group.video_id, keep.id)
      for (const loc of available) if (loc.id !== keep?.id) next.add(loc.id)
    }
    setSelected(next)
    setRetainedLocations(retained)
  }
  const remove = async () => {
    if (busy || !chosen.length) return
    const allCopies = groups.filter((group) =>
      group.locations.every((loc) => selected.has(loc.id))
    ).length
    const message =
      zh(
        `确定删除所选 ${chosen.length} 个视频文件（${formatBytes(chosen.reduce((sum, loc) => sum + loc.size, 0))}）吗？`,
        `Delete ${chosen.length} selected video files (${formatBytes(chosen.reduce((sum, loc) => sum + loc.size, 0))})?`
      ) +
      (allCopies
        ? zh(
            `\n其中 ${allCopies} 组将删除当前范围内的全部位置。`,
            `\nAll locations in the current scope of ${allCopies} groups will be deleted.`
          )
        : '')
    if (!window.confirm(message)) return
    setBusy(true)
    setCompleted(0)
    setDeleteTotal(chosen.length)
    setError('')
    setResult(null)
    const deleted = new Set()
    const failed = []
    const blockedGroups = new Map()
    try {
      await batchLibraryMutations(async () => {
        for (const loc of chosen) {
          const retainedId = retainedLocations.get(loc.videoId)
          // Explicitly selecting the keeper switches that group to manual deletion.
          const retainLocationId = retainedId && !selected.has(retainedId) ? retainedId : undefined
          try {
            if (blockedGroups.has(loc.videoId)) throw blockedGroups.get(loc.videoId)
            await deleteVideoLocation(loc.videoId, loc.id, { retainLocationId })
            deleted.add(loc.id)
          } catch (err) {
            if (retainLocationId) blockedGroups.set(loc.videoId, err)
            failed.push({ path: loc.path, message: getErrorMessage(err) })
          }
          setCompleted((count) => count + 1)
        }
      })
      setGroups((current) =>
        current
          .map((group) => ({
            ...group,
            locations: group.locations.filter((loc) => !deleted.has(loc.id)),
          }))
          .filter((group) => group.locations.length > 1)
      )
      setSelected(new Set())
      setRetainedLocations(new Map())
      setResult({ deleted: deleted.size, failed })
      if (deleted.size) {
        // Reconcile video/JAV lists using the same location keys as normal deletion.
        await useStore.getState().removeVideoLocations([...deleted].map((id) => `loc:${id}`))
      }
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <header className="flex shrink-0 items-start justify-between gap-2 px-5 pb-2 pt-3">
        <div className="min-w-0">
          <h2
            id="directory-duplicates-title"
            className="text-sm font-semibold text-zinc-900 dark:text-ui-text"
          >
            {zh('查找重复视频', 'Find duplicate videos')}
          </h2>
          <p className="mt-0.5 break-all text-[11px] leading-4 text-zinc-500 dark:text-ui-faint">
            {displayPath(directory.path)}
          </p>
        </div>
        <IconButton
          aria-label={zh('关闭', 'Close')}
          onClick={onClose}
          disabled={busy}
          size="small"
          sx={{ p: 0.5 }}
        >
          <CloseRoundedIcon fontSize="small" />
        </IconButton>
      </header>
      <div className="shrink-0 space-y-1.5 px-5 pb-2">
        {loading && (
          <div className="flex items-center gap-1.5 py-3 text-xs">
            <CircularProgress size={14} aria-label={zh('正在查找', 'Searching')} />
            {zh('正在查找…', 'Searching…')}
          </div>
        )}
        {error && (
          <p role="alert" className="text-xs text-red-600 dark:text-red-300">
            {error}
          </p>
        )}
        {result && (
          <div role="status" className="space-y-1 text-xs">
            <p>
              {zh(
                `已删除 ${result.deleted} 个文件，失败 ${result.failed.length} 个。`,
                `Deleted ${result.deleted} files; ${result.failed.length} failed.`
              )}
            </p>
          </div>
        )}
        {!loading && !error && (
          <p role="status" className="text-xs">
            {groups.length
              ? zh(
                  `找到 ${groups.length} 组重复视频，共 ${groups.reduce((sum, group) => sum + group.locations.length, 0)} 个位置`,
                  `Found ${groups.length} duplicate groups, ${groups.reduce((sum, group) => sum + group.locations.length, 0)} locations`
                )
              : zh('未发现重复视频', 'No duplicate videos found')}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
          <label className="flex items-center" htmlFor="duplicate-current-only">
            <Checkbox
              id="duplicate-current-only"
              size="small"
              sx={{ p: 0.5 }}
              checked={currentDirectoryOnly}
              disabled={busy || loading}
              onChange={(event) => {
                setCurrentDirectoryOnly(event.target.checked)
                setSelected(new Set())
                setRetainedLocations(new Map())
                setPage(1)
                setResult(null)
              }}
            />
            {zh('只看当前目录', 'Current directory only')}
          </label>
          <label className="flex items-center" htmlFor="duplicate-select-all">
            <Checkbox
              id="duplicate-select-all"
              size="small"
              sx={{ p: 0.5 }}
              checked={targets.length > 0 && chosen.length === targets.length}
              indeterminate={chosen.length > 0 && chosen.length < targets.length}
              disabled={busy || !targets.length}
              onChange={(event) =>
                setSelected(new Set(event.target.checked ? targets.map((loc) => loc.id) : []))
              }
            />
            {zh('全选可删除位置', 'Select all available locations')}
          </label>
          <button
            type="button"
            className="min-h-7 rounded border px-2 py-1 disabled:opacity-50"
            disabled={busy || !targets.length}
            onClick={selectExtras}
          >
            {zh('每组保留一个', 'Keep one per group')}
          </button>
          <div className="flex items-center gap-1.5 sm:ml-auto">
            <label htmlFor="duplicate-sort">{zh('排序', 'Sort')}</label>
            <select
              id="duplicate-sort"
              value={sort}
              disabled={busy || loading || groups.length === 0}
              onChange={(event) => {
                setSort(event.target.value)
                setPage(1)
              }}
              className="min-h-7 rounded border bg-white px-1.5 py-1 text-xs disabled:opacity-50 dark:border-ui-border dark:bg-ui-surface"
            >
              {Object.entries(sortLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </div>
        </div>
      </div>
      <p role="status" className="sr-only">
        {zh(`当前排序：${sortLabels[sort]}`, `Sorted by: ${sortLabels[sort]}`)}
      </p>
      <div ref={listRef} className="min-h-0 space-y-2 overflow-y-auto px-5 pb-4">
        {result?.failed.map((item) => (
          <p key={item.path} className="break-all text-sm text-red-600 dark:text-red-300">
            {displayPath(item.path)}：{item.message}
          </p>
        ))}
        {visibleGroups.map((group, index) => {
          const available = group.locations.filter((loc) => !loc.missing)
          const minutes = Math.floor(group.duration_sec / 60)
          const seconds = group.duration_sec % 60
          const allSelected = available.length > 0 && available.every((loc) => selected.has(loc.id))
          const selectLabel = allSelected
            ? zh('取消全选', 'Deselect all')
            : zh('全选', 'Select all')
          return (
            <fieldset
              key={group.video_id}
              aria-labelledby={`duplicate-group-title-${group.video_id}`}
              disabled={busy}
              className="min-w-0 rounded-lg border border-zinc-200 p-1 dark:border-ui-border"
            >
              <div className="min-w-0 px-2 py-1 text-xs font-medium">
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span id={`duplicate-group-title-${group.video_id}`} className="shrink-0">
                    {zh(`第 ${pageStart + index + 1} 组`, `Group ${pageStart + index + 1}`)}
                  </span>
                  <span className="ml-auto flex flex-wrap items-center justify-end gap-x-2 gap-y-1">
                    <span className="text-right">
                      {formatBytes(group.size)} ·{' '}
                      {zh(
                        minutes > 0 ? `${minutes} 分 ${seconds} 秒` : `${seconds} 秒`,
                        minutes > 0 ? `${minutes}m ${seconds}s` : `${seconds}s`
                      )}{' '}
                      ·{' '}
                      {zh(
                        `${group.locations.length} 个位置`,
                        `${group.locations.length} locations`
                      )}
                    </span>
                    <button
                      id={`duplicate-group-select-${group.video_id}`}
                      type="button"
                      disabled={busy || available.length === 0}
                      aria-label={zh(
                        `第 ${pageStart + index + 1} 组：${selectLabel}`,
                        `Group ${pageStart + index + 1}: ${selectLabel}`
                      )}
                      onClick={() =>
                        setSelected((current) => {
                          const next = new Set(current)
                          const selectAll = available.some((loc) => !current.has(loc.id))
                          for (const loc of available) {
                            if (selectAll) next.add(loc.id)
                            else next.delete(loc.id)
                          }
                          return next
                        })
                      }
                      className="min-h-6 rounded border px-1.5 py-0.5 font-normal hover:bg-zinc-50 disabled:opacity-50 dark:border-ui-border dark:hover:bg-ui-hover"
                    >
                      {selectLabel}
                    </button>
                  </span>
                </span>
              </div>
              {/* Each row is at least 2.5rem tall; cap the group at ten rows. */}
              <div className="max-h-[25rem] overflow-y-auto">
                {group.locations.map((loc) => (
                  <label
                    key={loc.id}
                    htmlFor={`duplicate-location-${loc.id}`}
                    className="flex min-h-10 min-w-0 items-start gap-1 rounded p-0.5 hover:bg-zinc-50 dark:hover:bg-ui-hover"
                  >
                    <Checkbox
                      id={`duplicate-location-${loc.id}`}
                      size="small"
                      sx={{ p: 0.5, mt: 0.25 }}
                      checked={selected.has(loc.id)}
                      disabled={busy || loc.missing}
                      onChange={() => toggle(loc.id)}
                    />
                    <span className="min-w-0 py-0.5 text-xs leading-4">
                      <span className="block break-all">{displayPath(loc.path)}</span>
                      <span className="block break-all text-[11px] leading-4 text-zinc-500 dark:text-ui-faint">
                        {loc.directory_id === directory.id
                          ? zh('当前目录', 'Current directory')
                          : zh(
                              `其他目录：${displayPath(loc.directory_path)}`,
                              `Other directory: ${displayPath(loc.directory_path)}`
                            )}
                        {loc.missing ? zh(' · 目录不可用', ' · Directory unavailable') : ''}
                      </span>
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          )
        })}
      </div>
      {groups.length > 0 && (
        <div className="flex shrink-0 flex-col items-center gap-2 border-t px-5 py-3 dark:border-ui-border">
          <p role="status" className="text-xs text-zinc-500 dark:text-ui-faint">
            {zh(
              `第 ${pageStart + 1}–${pageStart + visibleGroups.length} 组，共 ${groups.length} 组`,
              `Groups ${pageStart + 1}–${pageStart + visibleGroups.length} of ${groups.length}`
            )}
          </p>
          <Pagination
            page={currentPage}
            count={pageCount}
            onChange={(_, nextPage) => setPage(nextPage)}
            disabled={busy || loading}
            size="small"
            color="primary"
            showFirstButton
            showLastButton
            siblingCount={0}
            aria-label={zh('重复视频分页', 'Duplicate video pages')}
            getItemAriaLabel={(type, itemPage, isSelected) => {
              if (type === 'page')
                return isSelected
                  ? zh(`第 ${itemPage} 页，当前页`, `Page ${itemPage}, current page`)
                  : zh(`前往第 ${itemPage} 页`, `Go to page ${itemPage}`)
              return {
                first: zh('首页', 'First page'),
                last: zh('末页', 'Last page'),
                previous: zh('上一页', 'Previous page'),
                next: zh('下一页', 'Next page'),
              }[type]
            }}
          />
        </div>
      )}
      <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t px-5 py-4 text-sm dark:border-ui-border">
        <button
          type="button"
          disabled={busy}
          onClick={onBack}
          className="rounded border px-3 py-1.5 disabled:opacity-50"
        >
          {zh('上一步', 'Back')}
        </button>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            disabled={busy || loading}
            onClick={() => setRevision((value) => value + 1)}
            className="rounded border px-3 py-1.5 disabled:opacity-50"
          >
            {zh('重新查找', 'Refresh')}
          </button>
          <button
            type="button"
            disabled={busy || !chosen.length}
            onClick={remove}
            className="rounded bg-red-600 px-3 py-1.5 text-white disabled:opacity-50"
          >
            {busy
              ? zh(`删除中 ${completed}/${deleteTotal}`, `Deleting ${completed}/${deleteTotal}`)
              : zh(`删除所选（${chosen.length}）`, `Delete selected (${chosen.length})`)}
          </button>
        </div>
      </footer>
    </>
  )
}
