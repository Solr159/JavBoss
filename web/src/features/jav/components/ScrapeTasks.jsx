import { Pagination, useMediaQuery } from '@mui/material'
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

const pageSize = 50

function TaskPagination({ total, offset, onChange }) {
  const wide = useMediaQuery('(min-width: 900px)')
  const start = total ? offset + 1 : 0
  const end = Math.min(offset + pageSize, total)
  return (
    <div className="ml-auto flex w-full max-w-full flex-wrap items-center justify-between gap-x-2 gap-y-1 text-xs tabular-nums sm:w-auto sm:justify-end">
      <span className="whitespace-nowrap text-zinc-500 dark:text-ui-secondary">
        {zh(`${start}–${end} / ${total} 项`, `${start}–${end} of ${total}`)}
      </span>
      <Pagination
        aria-label={zh('刮削任务分页', 'Scrape task pages')}
        size="small"
        shape="rounded"
        color="primary"
        count={Math.max(1, Math.ceil(total / pageSize))}
        page={Math.floor(offset / pageSize) + 1}
        siblingCount={wide ? 1 : 0}
        showFirstButton={wide}
        showLastButton={wide}
        onChange={(_, page) => onChange((page - 1) * pageSize)}
        getItemAriaLabel={(type, n, selected) => {
          if (type === 'page')
            return selected
              ? zh(`第 ${n} 页，当前页`, `Page ${n}, current page`)
              : zh(`前往第 ${n} 页`, `Go to page ${n}`)
          return {
            first: zh('首页', 'First page'),
            last: zh('末页', 'Last page'),
            previous: zh('上一页', 'Previous page'),
            next: zh('下一页', 'Next page'),
          }[type]
        }}
      />
    </div>
  )
}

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
const toolbarField = field + ' h-8 !py-1'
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
      className="mt-0.5 flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] leading-4"
    >
      {attempts.map((a, i) => (
        <li
          key={i}
          className="flex max-w-full flex-wrap items-center gap-x-1 border-l-2 border-zinc-300 pl-1.5 dark:border-ui-border"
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
    <div className="mb-1.5 rounded-md bg-zinc-50 px-2 py-1 text-xs leading-4 [container-type:inline-size] dark:bg-ui-muted sm:px-3">
      <div className="flex min-h-7 flex-wrap items-center gap-x-2 gap-y-1">
        <strong className="font-semibold">{zh('刮削详情', 'Scrape details')}</strong>
        <span className={tone(task.status)}>{taskLabel(task)}</span>
        <span className="text-zinc-500 dark:text-ui-secondary">
          {zh(
            '共 ' + steps.length + ' 个步骤',
            steps.length === 1 ? '1 step' : steps.length + ' steps'
          )}
        </span>
        <p
          className="order-last min-w-0 basis-full truncate text-zinc-500 dark:text-ui-secondary [@container(min-width:28rem)]:order-none [@container(min-width:28rem)]:flex-1"
          title={task.filename}
        >
          {task.filename}
        </p>
        <div className="ml-auto">
          {task.file_status === 'running' && (
            <button
              type="button"
              className={button + ' !py-1'}
              disabled={busy}
              onClick={() => action('tasks/' + task.id + '/cancel')}
            >
              {zh('取消任务', 'Cancel task')}
            </button>
          )}
          {task.finished > 0 && task.status !== 'running' && (
            <button
              type="button"
              className={button + ' !py-1'}
              disabled={busy}
              onClick={() => action('tasks/' + task.id + '/retry')}
            >
              {zh('重试任务', 'Retry task')}
            </button>
          )}
        </div>
      </div>
      {shared && (
        <p className="mt-0.5 text-blue-700 dark:text-blue-300">
          {zh(
            '这部影片有多个视频文件。标有“共享”的步骤只需执行一次，结果会同步到每个文件的任务中。',
            'This movie has multiple files. Steps marked “Shared” run once, and each file’s task shows the latest result.'
          )}
        </p>
      )}
      {!!failed.length && (
        <p className="mt-0.5 text-amber-800 dark:text-amber-300">
          {zh(incomplete + '尚未完成。', 'Incomplete steps include ' + incomplete + '.')}
        </p>
      )}
      {hasTaskError && (
        <div className="mt-0.5 text-red-600 dark:text-red-300">
          {failureMessage(task.error)}
          <ErrorDetails error={task.error} />
        </div>
      )}
      {task.status === 'unmatched' && !steps.some((s) => s.status === 'not_found') && (
        <p>
          {zh('请检查文件名或手动指定番号。', 'Check the filename or specify a code manually.')}
        </p>
      )}
      <ol className="mt-1 divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-ui-border dark:border-ui-border">
        {steps.map((s, i) => {
          const isShared = shared && i >= task.file_step_count
          const localMiss = s.name === 'local' && s.status === 'not_found'
          return (
            <li
              key={s.name + '-' + i}
              className="grid grid-cols-[1.25rem_minmax(0,1fr)_auto_auto] items-baseline gap-x-1.5 gap-y-0.5 py-1.5 [@container(min-width:36rem)]:grid-cols-[1.25rem_9rem_minmax(0,1fr)_6rem_4.5rem]"
            >
              <span className="text-right tabular-nums text-zinc-400 dark:text-ui-faint">
                {i + 1}
              </span>
              <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 font-medium">
                <span>{stepTitle(s.name)}</span>
                {isShared && (
                  <span className="rounded bg-blue-100 px-1 text-[11px] text-blue-700 dark:bg-blue-500/20 dark:text-blue-200">
                    {zh('共享', 'Shared')}
                  </span>
                )}
              </div>
              <div className="col-span-3 col-start-2 row-start-2 min-w-0 [overflow-wrap:anywhere] [@container(min-width:36rem)]:col-span-1 [@container(min-width:36rem)]:col-start-3 [@container(min-width:36rem)]:row-start-1">
                <p className="text-zinc-600 dark:text-ui-secondary">{describeStep(s)}</p>
                <SourceLookups attempts={readAttempts(s.attempts)} />
                {s.status === 'failed' && <ErrorDetails error={s.detail} />}
              </div>
              <span className={'text-right font-medium ' + tone(s.status)}>
                {localMiss ? zh('本地无记录', 'No local match') : label(s.status)}
              </span>
              <span className="text-right tabular-nums text-zinc-500 dark:text-ui-secondary">
                {s.started ? elapsed(Math.max(0, (s.finished || Date.now()) - s.started)) : null}
              </span>
            </li>
          )
        })}
      </ol>
      <details className="pt-1 text-zinc-500 dark:text-ui-secondary">
        <summary className="cursor-pointer hover:underline">
          {zh('执行时间与任务编号', 'Run times and task IDs')}
        </summary>
        <p className="mt-1 break-all">{task.filename}</p>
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
        <div className="mt-1 flex flex-wrap gap-x-3">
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
        const last = Math.max(0, Math.ceil(page.total / pageSize) - 1) * pageSize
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
    <div className="flex h-full min-h-0 flex-col gap-2 overflow-hidden text-sm text-zinc-800 dark:text-ui-text">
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
              className={toolbarField + ' max-w-[42%] lg:hidden [@media(max-height:550px)]:block'}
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
              className={toolbarField + ' w-48 max-w-full flex-1 sm:flex-none lg:w-56'}
              aria-label={zh('文件名或番号', 'Filename or code')}
              placeholder={zh('搜索文件名或番号', 'Search filename or code')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value)
                setOffset(0)
                setExpanded(0)
              }}
            />
            <TaskPagination
              total={page.total}
              offset={offset}
              onChange={(next) => {
                setOffset(next)
                setExpanded(0)
              }}
            />
          </div>
          <div
            key={listKey}
            role="region"
            aria-label={zh('任务列表', 'Task list')}
            className="min-h-0 flex-1 divide-y overflow-y-auto overscroll-contain rounded-xl border px-1.5 [scrollbar-gutter:stable] dark:divide-ui-border dark:border-ui-border sm:px-2"
          >
            {page.tasks?.map((t, index) => (
              <div key={t.id}>
                <button
                  type="button"
                  aria-expanded={expanded === t.id}
                  onClick={() => {
                    setExpanded(expanded === t.id ? 0 : t.id)
                  }}
                  className="flex h-11 w-full items-center gap-1.5 rounded-md px-1 text-left text-xs hover:bg-zinc-50 aria-expanded:bg-blue-50 aria-expanded:text-blue-700 dark:hover:bg-ui-hover dark:aria-expanded:bg-blue-500/10 dark:aria-expanded:text-blue-300 sm:h-9 sm:gap-3 sm:px-2"
                >
                  <span className="w-8 shrink-0 text-right tabular-nums text-zinc-500 dark:text-ui-secondary sm:w-10">
                    {dir ? t.sequence : snapshot.pageOffset + index + 1}
                  </span>
                  <span className="min-w-0 flex-1 sm:flex sm:items-center sm:gap-2">
                    <span
                      className="block min-w-0 flex-1 truncate text-[13px] font-medium leading-5"
                      title={t.filename}
                    >
                      {t.filename}
                    </span>
                    {(t.code || t.shared) && (
                      <span className="flex min-w-0 items-center gap-1.5 text-zinc-500 dark:text-ui-secondary sm:max-w-[38%]">
                        {t.code && (
                          <span className="truncate font-mono" title={t.code}>
                            {t.code}
                          </span>
                        )}
                        {t.shared && (
                          <span
                            className="shrink-0 rounded bg-blue-50 px-1 text-[11px] text-blue-700 dark:bg-blue-500/15 dark:text-blue-300"
                            title={zh('共享影片信息', 'Shared movie data')}
                          >
                            {zh('共享', 'Shared')}
                          </span>
                        )}
                      </span>
                    )}
                  </span>
                  <span
                    className={'max-w-[32%] truncate text-right sm:w-36 ' + tone(t.status)}
                    title={t.current ? stepTitle(t.current) : taskLabel(t)}
                  >
                    {t.current ? stepTitle(t.current) : taskLabel(t)}
                  </span>
                  <span className="w-14 shrink-0 text-right tabular-nums text-zinc-500 dark:text-ui-secondary sm:w-16">
                    {duration(t)}
                  </span>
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
