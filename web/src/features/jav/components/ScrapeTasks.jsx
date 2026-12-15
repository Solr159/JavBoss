import { useEffect, useState, useRef } from 'react'
import {
  describeStep,
  elapsed,
  failureMessage,
  readAttempts,
  stepTitle,
} from '@/features/jav/scrapePresentation'
import { scrapeRequest } from '@/features/jav/api'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

const names = {
  pending: ['等待中', 'Pending'],
  running: ['执行中', 'Running'],
  failed: ['失败', 'Failed'],
  partial: ['部分成功', 'Partial'],
  success: ['成功', 'Success'],
  unmatched: ['未匹配', 'Unmatched'],
  skipped: ['跳过', 'Skipped'],
  canceled: ['已取消', 'Canceled'],
  not_found: ['未找到', 'Not found'],
  manual: ['手动扫描', 'Manual scan'],
  automatic: ['自动扫描', 'Automatic scan'],
  scan: ['目录扫描', 'Scan'],
  retry: ['重试', 'Retry'],
  library: ['全库补全', 'Library'],
  rebuild: ['重建片商', 'Rebuild studios'],
}
const label = (k) => (Object.hasOwn(names, k) ? zh(...names[k]) : k)
const taskLabel = (task) =>
  task.status === 'pending' && task.jav_id > 0
    ? zh('等待影片补全', 'Waiting for movie enrichment')
    : label(task.status)
const filters = [
  '',
  'running',
  'pending',
  'success',
  'partial',
  'unmatched',
  'failed',
  'skipped',
  'canceled',
]
const button =
  'rounded-lg border px-2.5 py-1.5 text-xs font-medium hover:bg-zinc-100 disabled:opacity-40 dark:border-ui-border dark:hover:bg-ui-hover'
const field =
  'min-w-0 rounded-lg border bg-transparent px-2 py-2 text-sm dark:border-ui-border dark:bg-ui-surface'
const tone = (s) =>
  ({
    failed: 'text-red-600 dark:text-red-400',
    success: 'text-emerald-700 dark:text-emerald-400',
    running: 'text-blue-600 dark:text-blue-300',
    partial: 'text-amber-700 dark:text-amber-400',
  })[s] || 'text-zinc-500 dark:text-ui-secondary'
const duration = (row) =>
  row.started
    ? (Math.max(0, (row.finished || Date.now()) - row.started) / 1000).toFixed(2) + 's'
    : '—'

function SourceLookups({ attempts }) {
  if (!attempts.length) return null
  const results = {
    success: zh('查到影片', 'Movie found'),
    failed: zh('查询失败', 'Lookup failed'),
    running: zh('查询中', 'Looking up'),
    not_found: zh('未匹配', 'No match'),
    canceled: zh('已取消', 'Canceled'),
  }
  return (
    <ul
      aria-label={zh('数据源查询记录', 'Source lookups')}
      className="mt-1.5 flex flex-wrap gap-1.5"
    >
      {attempts.map((a, i) => (
        <li
          key={i}
          className="flex max-w-full flex-wrap items-center gap-x-1.5 rounded-md border border-zinc-200 bg-white px-2 py-1 dark:border-ui-border dark:bg-ui-surface"
        >
          <span className="font-medium">{a.provider}</span>
          {a.code && (
            <span className="break-all text-zinc-500 dark:text-ui-secondary">{a.code}</span>
          )}
          <span className={tone(a.status)}>{results[a.status] || label(a.status)}</span>
          {a.status !== 'running' && (
            <span className="tabular-nums text-zinc-500 dark:text-ui-secondary">
              {elapsed(a.duration_ms)}
            </span>
          )}
        </li>
      ))}
    </ul>
  )
}

function ErrorDetails({ error }) {
  return error ? (
    <details className="mt-1 text-zinc-600 dark:text-ui-secondary">
      <summary className="cursor-pointer hover:underline">
        {zh('查看错误详情', 'View error details')}
      </summary>
      <p className="mt-1 whitespace-pre-wrap break-all font-mono">{error}</p>
    </details>
  ) : null
}

function Details({ task, action, busy }) {
  const steps = task.steps || []
  const failed = steps.filter((s) => s.status === 'failed')
  const hasTaskError =
    task.status === 'failed' && task.error && !failed.some((s) => s.detail === task.error)
  const incomplete = failed.map((s) => stepTitle(s.name)).join(zh('、', ', '))
  const shared = task.shared && task.job_started > 0
  return (
    <div className="mb-3 rounded-xl bg-zinc-50 px-3 py-2 text-xs dark:bg-ui-muted sm:px-4">
      <div className="flex flex-wrap items-center gap-2 py-1">
        <strong className="text-sm">{zh('刮削详情', 'Scrape details')}</strong>
        <span className={tone(task.status)}>{taskLabel(task)}</span>
        <span className="text-zinc-500 dark:text-ui-secondary">
          {zh(
            '共 ' + steps.length + ' 个步骤',
            steps.length === 1 ? '1 step' : steps.length + ' steps'
          )}
        </span>
        <div className="ml-auto">
          {task.file_status === 'running' && (
            <button
              type="button"
              className={button}
              disabled={busy}
              onClick={() => action('tasks/' + task.id + '/cancel')}
            >
              {zh('取消任务', 'Cancel task')}
            </button>
          )}
          {task.finished > 0 && task.status !== 'running' && (
            <button
              type="button"
              className={button}
              disabled={busy}
              onClick={() => action('tasks/' + task.id + '/retry')}
            >
              {zh('重试任务', 'Retry task')}
            </button>
          )}
        </div>
      </div>
      <p className="break-all text-zinc-600 dark:text-ui-secondary">{task.filename}</p>
      <div className="mt-1 flex flex-wrap gap-x-4 text-zinc-500 dark:text-ui-secondary">
        {!!task.started && (
          <span>
            {zh('文件执行时间', 'File run')} {new Date(task.started).toLocaleString()}
          </span>
        )}
        {!!task.job_started && (
          <span>
            {zh('影片补全时间', 'Movie run')} {new Date(task.job_started).toLocaleString()}
          </span>
        )}
      </div>
      {shared && (
        <p className="mt-2 text-blue-700 dark:text-blue-300">
          {zh(
            '标有“共享”的步骤与同一影片的其他文件共用结果，无需重复查询。',
            'Steps marked “Shared” use the same result for other files of this movie.'
          )}
        </p>
      )}
      {!!failed.length && (
        <p className="mt-2 text-amber-800 dark:text-amber-300">
          {zh(incomplete + '尚未完成。', 'Incomplete steps include ' + incomplete + '.')}
        </p>
      )}
      {hasTaskError && (
        <div className="mt-2 text-red-600 dark:text-red-300">
          {failureMessage(task.error)}
          <ErrorDetails error={task.error} />
        </div>
      )}
      {task.status === 'unmatched' && !steps.some((s) => s.status === 'not_found') && (
        <p>
          {zh('请检查文件名或手动指定番号。', 'Check the filename or specify a code manually.')}
        </p>
      )}
      <ol className="mt-2 divide-y divide-zinc-200 dark:divide-ui-border">
        {steps.map((s, i) => {
          const isShared = shared && i >= task.file_step_count
          const localMiss = s.name === 'local' && s.status === 'not_found'
          return (
            <li key={s.name + '-' + i} className="flex items-start gap-2.5 py-3">
              <span
                className={
                  'flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-white font-medium tabular-nums ring-1 ring-zinc-200 dark:bg-ui-surface dark:ring-ui-border ' +
                  tone(s.status)
                }
              >
                {i + 1}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex min-h-6 flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-sm font-medium">{stepTitle(s.name)}</span>
                  {isShared && (
                    <span className="rounded bg-blue-100 px-1.5 py-0.5 text-blue-700 dark:bg-blue-500/20 dark:text-blue-200">
                      {zh('共享', 'Shared')}
                    </span>
                  )}
                  <span className={'ml-auto font-medium ' + tone(s.status)}>
                    {localMiss ? zh('本地无记录', 'No local match') : label(s.status)}
                  </span>
                  <span className="tabular-nums text-zinc-500 dark:text-ui-secondary">
                    {s.started
                      ? elapsed(Math.max(0, (s.finished || Date.now()) - s.started))
                      : null}
                  </span>
                </div>
                <p className="mt-0.5 break-words leading-5 text-zinc-600 dark:text-ui-secondary">
                  {describeStep(s)}
                </p>
                <SourceLookups attempts={readAttempts(s.attempts)} />
                {s.status === 'failed' && <ErrorDetails error={s.detail} />}
              </div>
            </li>
          )
        })}
      </ol>
      <details className="py-1 text-zinc-500 dark:text-ui-secondary">
        <summary className="cursor-pointer hover:underline">
          {zh('查看任务编号', 'View task IDs')}
        </summary>
        <div className="mt-1 flex flex-wrap gap-3">
          <span>
            {zh('文件任务', 'Task')} #{task.id}
          </span>
          {!!task.jav_id && (
            <span>
              {zh('影片补全', 'Movie enrichment')} #{task.jav_id}
            </span>
          )}
        </div>
      </details>
    </div>
  )
}

export default function ScrapeTasks({ directories, directoryId = 0, video }) {
  const [dir, setDir] = useState(directoryId)
  const [location, setLocation] = useState(video?.location_id)
  const scan = useRef()
  const [status, setStatus] = useState('')
  const [query, setQuery] = useState('')
  const [offset, setOffset] = useState(0)
  const [expanded, setExpanded] = useState(0)
  const [snapshot, setSnapshot] = useState({})
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')
  const [busy, setBusy] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const reload = useRef(null)
  const [offline, setOffline] = useState(false)
  const { files, page, detail, listKey } = snapshot

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    const get = (path) => scrapeRequest(path, { signal })
    // Coalesce notifications while a snapshot is loading, without starving slow clients.
    let loading = false,
      again = false
    async function load() {
      if (loading) {
        again = true
        return
      }
      loading = true
      try {
        if (video) {
          const files = await get('videos/' + video.id + '/tasks')
          // A duplicate may already have a task while the current copy is still unvisited.
          if (video.location_id && !files.some((f) => f.location_id === video.location_id)) {
            files.unshift({
              location_id: video.location_id,
              directory_path: video.directory?.path || video.directory_path,
              filename: video.path || video.filename,
            })
          }
          const file = files.find((f) => f.location_id === location) || files[0]
          const detail = file?.id ? await get('tasks/' + file.id) : null
          if (!signal.aborted) {
            if (file && !location) setLocation(file.location_id)
            setSnapshot({ files, detail, empty: !file?.id })
            setError('')
          }
          return
        }
        const params = new URLSearchParams({ directory_id: dir, status, q: query, offset })
        const page = await get('tasks?' + params)
        if (signal.aborted) return
        const id = page.scan?.id
        const changed = scan.current !== undefined && scan.current !== id
        scan.current = id
        if (changed) setExpanded(0)
        const last = Math.max(0, Math.ceil(page.total / 50) - 1) * 50
        if (offset && (changed || offset > last)) {
          setSnapshot({})
          setOffset(changed ? 0 : last)
          return
        }
        const row = !changed && page.tasks?.find((t) => t.id === expanded)
        const detail = row ? await get('tasks/' + expanded) : null
        if (!signal.aborted) {
          setSnapshot({
            page,
            listKey: JSON.stringify([dir, id, status, query, offset]),
            pageOffset: offset,
            detail: detail?.scan_id === row?.scan_id ? detail : null,
          })
          setError('')
        }
      } catch (e) {
        if (!signal.aborted) setError(getErrorMessage(e))
      } finally {
        loading = false
        if (again && !signal.aborted) {
          again = false
          load()
        }
      }
    }
    load()
    reload.current = load
    return () => {
      reload.current = null
      controller.abort()
    }
  }, [dir, video, location, status, query, offset, expanded, refresh])

  useEffect(() => {
    const events = new EventSource('/jav/scrape/events')
    events.onmessage = () => {
      setOffline(false)
      reload.current?.()
    }
    events.onerror = () => {
      setOffline(true)
      reload.current?.()
    }
    return () => events.close()
  }, [])

  const filter = (value) => {
    setStatus(value)
    setOffset(0)
    setExpanded(0)
  }
  const reset = () => {
    scan.current = undefined
    setStatus('')
    setQuery('')
    setOffset(0)
    setExpanded(0)
    setSnapshot({})
  }
  const action = async (path) => {
    setActionError('')
    setBusy(true)
    try {
      await scrapeRequest(path, { method: 'POST' })
      setRefresh((v) => v + 1)
    } catch (e) {
      setActionError(getErrorMessage(e))
    } finally {
      setBusy(false)
    }
  }
  const counts = page?.counts || {}
  const total = Object.values(counts).reduce((a, b) => a + b, 0)
  const done = total - (counts.running || 0) - (counts.pending || 0)
  const active = page?.scan?.status === 'running'
  const notices = (
    <>
      {offline && (
        <p role="status">{zh('正在重新连接实时进度…', 'Reconnecting to live progress…')}</p>
      )}
      {(actionError || error) && (
        <p role="alert" className="text-red-500">
          {actionError || error}
        </p>
      )}
    </>
  )
  if (video)
    return (
      <>
        {notices}
        {files?.length > 1 && (
          <select
            className={field}
            aria-label={zh('文件位置', 'File location')}
            value={detail?.location_id || location}
            onChange={(e) => {
              setLocation(Number(e.target.value))
              setSnapshot({ files })
            }}
          >
            {files.map((f) => (
              <option key={f.location_id} value={f.location_id}>
                {f.directory_path} / {f.filename}
              </option>
            ))}
          </select>
        )}
        <div className="min-h-0 overflow-y-auto overscroll-contain">
          {detail && <Details task={detail} action={action} busy={busy} />}
          {snapshot.empty && (
            <p>{zh('此文件还没有刮削记录', 'No scrape tasks for this file yet')}</p>
          )}
        </div>
      </>
    )
  return (
    <div className="flex h-full min-h-0 flex-col gap-2 overflow-hidden text-sm text-zinc-800 dark:text-ui-text sm:gap-3">
      {!directoryId && (
        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <select
            className={field + ' flex-1'}
            aria-label={zh('目录', 'Directory')}
            value={dir}
            onChange={(e) => {
              setDir(Number(e.target.value))

              reset()
            }}
          >
            <option value={0}>{zh('全部目录', 'All directories')}</option>
            {directories.map((d) => (
              <option key={d.id} value={d.id}>
                {d.path}
              </option>
            ))}
          </select>
          <button
            type="button"
            className={button}
            disabled={
              busy ||
              page?.maintenance?.some((m) => m.trigger === 'library' && m.status === 'running')
            }
            onClick={() => action('library')}
          >
            {zh('补全全库缺失信息', 'Fill missing library data')}
          </button>
        </div>
      )}
      {notices}
      {!directoryId &&
        page?.maintenance?.map((m) => (
          <div key={m.id} className="flex min-h-8 shrink-0 items-center gap-2 text-xs">
            <strong>{label(m.trigger)}</strong>
            <span className={tone(m.status)}>{label(m.status)}</span>
            <span className="tabular-nums">
              {m.done} / {m.total}
            </span>
            {m.status === 'running' && (
              <button
                className={button}
                type="button"
                disabled={busy}
                onClick={() => action('scans/' + m.id + '/cancel')}
              >
                {zh('停止', 'Stop')}
              </button>
            )}
          </div>
        ))}
      {page && (
        <>
          <section className="shrink-0 space-y-2 rounded-xl border p-2 dark:border-ui-border sm:p-3">
            <div className="flex min-h-8 items-center gap-2 text-xs sm:gap-3 sm:text-sm">
              {page.scan?.id > 0 && (
                <strong className="min-w-0 flex-1 truncate">
                  {active ? zh('正在扫描', 'Scanning') : zh('最近扫描', 'Last scan')} ·{' '}
                  {new Date(page.scan.started).toLocaleString()} · {label(page.scan.status)}
                </strong>
              )}
              {active && (
                <button
                  type="button"
                  className={button + ' shrink-0'}
                  disabled={busy}
                  onClick={() => action('scans/' + page.scan.id + '/cancel')}
                >
                  {zh('停止扫描', 'Stop scan')}
                </button>
              )}
              <span className="shrink-0">
                {zh('已完成', 'Finished')} {done} / {total}
              </span>
              <span className="hidden shrink-0 sm:inline">
                {zh('独立影片', 'Movies')} {page.movies}
              </span>
              {page.scan && (
                <span className="ml-auto hidden tabular-nums sm:inline">{duration(page.scan)}</span>
              )}
            </div>
            <progress
              className="block h-2 w-full accent-blue-600"
              value={done}
              max={total || 1}
              aria-label={zh('已完成', 'Finished')}
            />
            {page.scan?.error && <p className="break-all text-red-500">{page.scan?.error}</p>}
            <div className="hidden flex-wrap gap-1.5 lg:flex [@media(max-height:550px)]:hidden">
              {filters.map((k) => (
                <button
                  type="button"
                  key={k}
                  aria-pressed={status === k}
                  className={button + ' aria-pressed:border-blue-500 aria-pressed:text-blue-500'}
                  onClick={() => filter(k)}
                >
                  {label(k) || zh('全部', 'All')} {k ? counts[k] || 0 : total}
                </button>
              ))}
            </div>
          </section>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <select
              className={field + ' lg:hidden [@media(max-height:550px)]:block'}
              aria-label={zh('状态', 'Status')}
              value={status}
              onChange={(e) => filter(e.target.value)}
            >
              {filters.map((k) => (
                <option key={k} value={k}>
                  {label(k) || zh('全部', 'All')} {k ? counts[k] || 0 : total}
                </option>
              ))}
            </select>
            <input
              type="search"
              className={field + ' flex-1 basis-36'}
              aria-label={zh('文件名或番号', 'Filename or code')}
              placeholder={zh('搜索文件名或番号', 'Search filename or code')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value)
                setOffset(0)
                setExpanded(0)
              }}
            />
            <div className="ml-auto flex items-center justify-end gap-2 text-xs tabular-nums">
              {page.total} {zh('项', 'items')} · {Math.floor(offset / 50) + 1}/
              {Math.max(1, Math.ceil(page.total / 50))}
              <button
                type="button"
                className={button}
                disabled={!offset}
                onClick={() => {
                  setOffset(offset - 50)
                  setExpanded(0)
                }}
              >
                {zh('上一页', 'Previous')}
              </button>
              <button
                type="button"
                className={button}
                disabled={offset + 50 >= page.total}
                onClick={() => {
                  setOffset(offset + 50)
                  setExpanded(0)
                }}
              >
                {zh('下一页', 'Next')}
              </button>
            </div>
          </div>
          <div
            key={listKey}
            role="region"
            aria-label={zh('任务列表', 'Task list')}
            className="min-h-0 flex-1 divide-y overflow-y-auto overscroll-contain rounded-xl border px-3 [scrollbar-gutter:stable] dark:divide-ui-border dark:border-ui-border"
          >
            {page.tasks?.map((t, index) => (
              <div key={t.id}>
                <button
                  type="button"
                  aria-expanded={expanded === t.id}
                  onClick={() => {
                    setExpanded(expanded === t.id ? 0 : t.id)
                  }}
                  className="flex w-full items-center gap-3 py-3 text-left text-xs hover:text-blue-500 aria-expanded:text-blue-500"
                >
                  <span className="w-10 shrink-0 text-right tabular-nums text-zinc-500 dark:text-ui-secondary">
                    {dir ? t.sequence : snapshot.pageOffset + index + 1}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium" title={t.filename}>
                      {t.filename}
                    </span>
                    <span className="block h-4 truncate">
                      {t.code} {t.shared ? zh('· 共享影片信息', '· Shared movie data') : ''}
                    </span>
                  </span>
                  <span className={tone(t.status)}>
                    {t.current ? stepTitle(t.current) : taskLabel(t)}
                  </span>
                  <span className="w-16 text-right tabular-nums">{duration(t)}</span>
                </button>
                {expanded === t.id && detail?.id === t.id && (
                  <Details task={detail} action={action} busy={busy} />
                )}
              </div>
            ))}
            {!page.tasks?.length && (
              <p className="py-4 text-center">{zh('暂无匹配文件', 'No matching files')}</p>
            )}
          </div>
        </>
      )}
    </div>
  )
}
