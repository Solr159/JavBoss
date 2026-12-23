import ExpandMoreIcon from '@mui/icons-material/ExpandMore'
import ReplayOutlinedIcon from '@mui/icons-material/ReplayOutlined'
import { Pagination, useMediaQuery } from '@mui/material'
import {
  createContext,
  memo,
  startTransition,
  useCallback,
  useContext,
  useEffect,
  useState,
  useRef,
} from 'react'
import {
  activeScrapeStatuses,
  scrapeQueueLabels,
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

const TaskPagination = memo(function TaskPagination({ total, offset, onChange }) {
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
})

const names = {
  '': ['全部', 'All'],
  processing: ['处理中', 'In progress'],
  processed: ['已处理', 'Processed'],
  pending: ['等待中', 'Pending'],
  unprocessed: ['未处理', 'Unprocessed'],
  ...scrapeQueueLabels,
  running: ['执行中', 'Running'],
  failed: ['失败', 'Failed'],
  partial: ['部分成功', 'Partial'],
  success: ['成功', 'Success'],
  unmatched: ['未匹配', 'Unmatched'],
  skipped: ['跳过', 'Skipped'],
  canceled: ['已取消', 'Canceled'],
  not_found: ['未找到', 'Not found'],
  manual: ['手动扫描', 'Manual scan'],
  scan: ['目录扫描', 'Scan'],
  retry: ['重试', 'Retry'],
}
const label = (k) => (Object.hasOwn(names, k) ? zh(...names[k]) : k)
const resultFilters = ['success', 'partial', 'failed', 'unmatched', 'skipped']
const filterFrame = 'rounded-lg border-zinc-200 bg-zinc-50 dark:border-ui-border dark:bg-ui-muted'
const button =
  'rounded-md border px-2 py-0.5 text-xs font-medium hover:bg-zinc-100 disabled:opacity-40 dark:border-ui-border dark:hover:bg-ui-hover'
const toolbarField =
  'min-w-0 h-8 rounded-lg border bg-transparent px-2 text-xs dark:border-ui-border dark:bg-ui-surface'
const tone = (s) =>
  ({
    failed: 'text-red-600 dark:text-red-400',
    success: 'text-emerald-700 dark:text-emerald-400',
    processing: 'text-blue-600 dark:text-blue-300',
    running: 'text-blue-600 dark:text-blue-300',
    partial: 'text-amber-700 dark:text-amber-400',
  })[s] || 'text-zinc-500 dark:text-ui-secondary'
const Clock = createContext(0)

// SSE only reports changes. One clock keeps active durations moving between events.
function TaskClock({ active, children }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!active) return
    setNow(Date.now())
    const timer = window.setInterval(() => startTransition(() => setNow(Date.now())), 1000)
    return () => window.clearInterval(timer)
  }, [active])
  return <Clock.Provider value={now}>{children}</Clock.Provider>
}

function LiveDuration({ started }) {
  const now = useContext(Clock)
  return formatDuration(started, now)
}

function formatDuration(started, finished) {
  const seconds = Math.floor(Math.max(0, finished - started) / 1000)
  return [Math.floor(seconds / 60), seconds % 60]
    .map((part) => String(part).padStart(2, '0'))
    .join(':')
}

function Duration({ started, finished }) {
  if (!started) return '—'
  return finished ? formatDuration(started, finished) : <LiveDuration started={started} />
}

const lastScrapeTitle = zh('上次刮削', 'Last scrape')
const finishedAtFormat = new Intl.DateTimeFormat(zh('zh-CN', 'en-US'), {
  dateStyle: 'medium',
  timeStyle: 'medium',
  hourCycle: 'h23',
})

function FinishedAt({ finished }) {
  if (!(finished > 0)) return null
  const date = new Date(finished)
  if (Number.isNaN(date.getTime())) return null
  return (
    <time
      dateTime={date.toISOString()}
      className="text-xs tabular-nums text-zinc-500 dark:text-ui-secondary"
    >
      {zh('结束于', 'Finished at')} {finishedAtFormat.format(date)}
    </time>
  )
}

const lookupRules = {
  censored: [
    zh('有码规则', 'Censored rule'),
    'bg-blue-100 text-blue-800 dark:bg-blue-500/20 dark:text-blue-200',
  ],
  uncensored: [
    zh('无码规则', 'Uncensored rule'),
    'bg-violet-100 text-violet-800 dark:bg-violet-500/20 dark:text-violet-200',
  ],
  fc2: [
    zh('FC2 规则', 'FC2 rule'),
    'bg-amber-100 text-amber-800 dark:bg-amber-500/20 dark:text-amber-200',
  ],
}

function LookupRule({ group }) {
  if (!Object.hasOwn(lookupRules, group)) return null
  const [name, color] = lookupRules[group]
  return <span className={`shrink-0 rounded px-1 text-[11px] font-medium ${color}`}>{name}</span>
}

function StepDescription({ step, attempts }) {
  const codes = step.name === 'identify' && step.status === 'success' && step.data?.codes_by_group
  const groups =
    codes &&
    Object.keys(lookupRules).filter((group) => Array.isArray(codes[group]) && codes[group].length)
  if (!groups?.length) {
    return <p className="text-zinc-600 dark:text-ui-secondary">{describeStep(step, attempts)}</p>
  }
  return (
    <ul aria-label={zh('候选番号', 'Candidate codes')} className="space-y-1">
      {groups.map((group) => (
        <li key={group} className="flex items-baseline gap-1.5">
          <LookupRule group={group} />
          <span className="min-w-0 text-zinc-600 dark:text-ui-secondary">
            {codes[group].join(zh('、', ', '))}
          </span>
        </li>
      ))}
    </ul>
  )
}

function SourceLookups({ attempts, ordered }) {
  const List = ordered ? 'ol' : 'ul'
  if (!attempts.length) return null
  const results = {
    success: zh('查到影片', 'Movie found'),
    failed: zh('查询失败', 'Lookup failed'),
    running: zh('查询中', 'Looking up'),
    not_found: zh('未匹配', 'No match'),
    type_mismatch: zh('返回无码影片，已跳过', 'Skipped uncensored result'),
    canceled: zh('已取消', 'Canceled'),
  }
  return (
    <List
      aria-label={zh('数据源查询记录', 'Source lookups')}
      className={`mt-1 flex text-[11px] leading-4 ${ordered ? 'flex-col gap-1' : 'flex-wrap gap-x-3 gap-y-0.5'}`}
    >
      {attempts.map((a, i) => (
        <li
          key={i}
          className="flex max-w-full flex-wrap items-center gap-x-1 border-l-2 border-zinc-300 pl-1.5 dark:border-ui-border"
        >
          {ordered && (
            <span className="min-w-4 rounded bg-zinc-100 px-1 text-center font-medium tabular-nums text-zinc-600 dark:bg-white/10 dark:text-ui-secondary">
              {i + 1}
            </span>
          )}
          <LookupRule group={a.code_group} />
          <span className="font-medium">{a.provider}</span>
          {a.code && (
            <span className="break-all text-zinc-500 dark:text-ui-secondary">{a.code}</span>
          )}
          <span className={tone(a.status)}>{results[a.status] || label(a.status)}</span>
          {a.cached && (
            <span className="text-zinc-500 dark:text-ui-secondary">{zh('来自缓存', 'Cached')}</span>
          )}
          {a.status !== 'running' && (
            <span className="tabular-nums text-zinc-500 dark:text-ui-secondary">
              {elapsed(a.duration_ms)}
            </span>
          )}
        </li>
      ))}
    </List>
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

export function VideoScrapeDetails({ task, expanded, onToggle, current }) {
  return (
    <div className="min-w-0 rounded-lg border border-gray-200 px-3 py-2 text-xs leading-4 [container-type:inline-size] dark:border-ui-border">
      <button
        type="button"
        className="flex w-full items-center gap-2 rounded py-1 text-left hover:text-blue-600 dark:hover:text-blue-300"
        aria-expanded={expanded}
        onClick={onToggle}
      >
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
          <strong className="text-sm font-semibold">
            {current ? zh('本次刮削', 'Current scrape') : lastScrapeTitle}
          </strong>
          <span className={tone(task.status)}>{label(task.status)}</span>
          {!current && <FinishedAt finished={task.finished} />}
        </span>
        <span className="ml-auto shrink-0 tabular-nums text-zinc-500 dark:text-ui-secondary">
          <TaskClock active={!!task.started && !task.finished}>
            <Duration started={task.started} finished={task.finished} />
          </TaskClock>
        </span>
        <ExpandMoreIcon fontSize="small" className={expanded ? 'rotate-180' : ''} />
      </button>
      <TaskResult task={task} showSteps={expanded} />
    </div>
  )
}

function Details({ task, action, busy }) {
  const steps = task.steps || []
  const retry = !activeScrapeStatuses.includes(task.status) && (
    <button
      type="button"
      className={button + ' ml-auto shrink-0 !py-1'}
      disabled={busy || task.can_retry === false}
      onClick={() => action('tasks/' + task.id + '/retry')}
    >
      {task.status === 'unprocessed' ? zh('开始刮削', 'Scrape now') : zh('重试任务', 'Retry task')}
    </button>
  )
  return (
    <div className="mb-1.5 rounded-md bg-zinc-50 px-2 py-1 text-xs leading-4 [container-type:inline-size] dark:bg-ui-muted sm:px-3">
      <div className="flex min-h-7 flex-wrap items-center gap-x-2 gap-y-1">
        <strong className="font-semibold">{zh('刮削详情', 'Scrape details')}</strong>
        <span className={tone(task.status)}>{label(task.status)}</span>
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
        {retry}
      </div>
      <TaskResult task={task} showSteps />
    </div>
  )
}

function TaskResult({ task, showSteps }) {
  const steps = task.steps || []
  const failed = steps.filter((s) => s.status === 'failed')
  const hasTaskError =
    task.status === 'failed' && task.error && !failed.some((s) => s.error === task.error)
  const incomplete = failed.map((s) => stepTitle(s.name)).join(zh('、', ', '))
  const shared = task.shared && task.job_started > 0
  return (
    <>
      {!!failed.length && (
        <p className="mt-0.5 text-amber-800 dark:text-amber-300">
          {zh(incomplete + '尚未完成。', 'Incomplete steps include ' + incomplete + '.')}
        </p>
      )}
      {hasTaskError && (
        <div className="mt-0.5 text-red-600 dark:text-red-300">
          {failureMessage(task.error)}
          {showSteps && <ErrorDetails error={task.error} />}
        </div>
      )}
      {task.status === 'unmatched' && !steps.some((s) => s.status === 'not_found') && (
        <p>
          {zh('请检查文件名或手动指定番号。', 'Check the filename or specify a code manually.')}
        </p>
      )}
      {showSteps && <TaskSteps task={task} steps={steps} shared={shared} />}
    </>
  )
}

function TaskSteps({ task, steps, shared }) {
  return (
    <>
      {shared && (
        <p className="mt-0.5 text-blue-700 dark:text-blue-300">
          {zh(
            '这部影片有多个视频文件。标有“共享”的步骤只需执行一次，结果会同步到每个文件的任务中。',
            'This movie has multiple files. Steps marked “Shared” run once, and each file’s task shows the latest result.'
          )}
        </p>
      )}
      <ol className="mt-1 divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-ui-border dark:border-ui-border">
        {steps.map((s, i) => {
          const isShared = shared && i >= task.file_step_count
          const attempts = readAttempts(s.attempts)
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
                {s.reused && (
                  <span className="text-[11px] text-zinc-500 dark:text-ui-secondary">
                    {zh('上次结果', 'Previous result')}
                  </span>
                )}
                {isShared && (
                  <span className="rounded bg-blue-100 px-1 text-[11px] text-blue-700 dark:bg-blue-500/20 dark:text-blue-200">
                    {zh('共享', 'Shared')}
                  </span>
                )}
              </div>
              <div className="col-span-3 col-start-2 row-start-2 min-w-0 [overflow-wrap:anywhere] [@container(min-width:36rem)]:col-span-1 [@container(min-width:36rem)]:col-start-3 [@container(min-width:36rem)]:row-start-1">
                <StepDescription step={s} attempts={attempts} />
                <SourceLookups attempts={attempts} ordered={s.name === 'metadata'} />
                {s.status === 'failed' && <ErrorDetails error={s.error} />}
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
    </>
  )
}

const TaskRow = memo(function TaskRow({
  id,
  sequence,
  filename,
  code,
  shared,
  status,
  current,
  started,
  finished,
  expanded,
  setExpanded,
}) {
  const statusText = current ? stepTitle(current) : label(status)
  const prefix = status === 'running' && current ? label('running') + ' · ' : ''
  return (
    <button
      type="button"
      aria-expanded={expanded}
      onClick={() => {
        setExpanded(expanded ? 0 : id)
      }}
      className="flex h-11 w-full items-center gap-1.5 rounded-md px-1 text-left text-xs hover:bg-zinc-50 aria-expanded:bg-blue-50 aria-expanded:text-blue-700 dark:hover:bg-ui-hover dark:aria-expanded:bg-blue-500/10 dark:aria-expanded:text-blue-300 sm:h-9 sm:gap-3 sm:px-2"
    >
      <span className="w-8 shrink-0 text-right tabular-nums text-zinc-500 dark:text-ui-secondary sm:w-10">
        {sequence}
      </span>
      <span className="min-w-0 flex-1 sm:flex sm:items-center sm:gap-2">
        <span
          className="block min-w-0 flex-1 truncate text-[13px] font-medium leading-5"
          title={filename}
        >
          {filename}
        </span>
        {(code || shared) && (
          <span className="flex min-w-0 items-center gap-1.5 text-zinc-500 dark:text-ui-secondary sm:max-w-[38%]">
            {code && (
              <span className="truncate font-mono" title={code}>
                {code}
              </span>
            )}
            {shared && (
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
        className={'max-w-[42%] shrink-0 truncate text-right sm:w-60 ' + tone(status)}
        title={prefix + statusText}
      >
        {prefix && <span className="hidden sm:inline">{prefix}</span>}
        {statusText}
      </span>
      <span className="w-14 shrink-0 text-right tabular-nums text-zinc-500 dark:text-ui-secondary sm:w-16">
        <Duration started={started} finished={finished} />
      </span>
    </button>
  )
})

export default function ScrapeTasks({ directoryId, directoryMissing }) {
  const wideFilters = useMediaQuery('(min-width: 1024px) and (min-height: 551px)')
  const [status, setStatus] = useState('')
  const [query, setQuery] = useState('')
  const [offset, setOffset] = useState(0)
  const [expanded, setExpanded] = useState(0)
  const [snapshot, setSnapshot] = useState({})
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const reload = useRef(null)
  const [offline, setOffline] = useState(false)
  const { page, detail, listKey } = snapshot
  // Keep the action pending until the first task snapshot after the POST arrives.
  const busy = submitting || (snapshot.refresh !== refresh && !error)
  const filter = useCallback((value) => {
    setStatus(value)
    setOffset(0)
    setExpanded(0)
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    const get = (path) => scrapeRequest(path, { signal })
    // Coalesce notifications while a snapshot is loading, without starving slow clients.
    let loading = false,
      again = false
    async function load(background = false) {
      const publish = (next) => {
        if (background) startTransition(() => setSnapshot(next))
        else setSnapshot(next)
        setError('')
      }
      if (loading) {
        again = true
        return
      }
      loading = true
      try {
        const params = new URLSearchParams({ directory_id: directoryId, status, q: query, offset })
        const page = await get('tasks?' + params)
        if (signal.aborted) return
        if (page.scan?.status === 'running' && status === 'unprocessed') {
          filter('')
          return
        }
        const last = Math.max(0, Math.ceil(page.total / pageSize) - 1) * pageSize
        if (offset > last) {
          // Clear invalid rows in the same render as the offset change, keeping the toolbar mounted.
          setSnapshot({ page: { ...page, tasks: [] }, refresh })
          setError('')
          setExpanded(0)
          setOffset(last)
          return
        }
        const row = page.tasks?.find((t) => t.id === expanded)
        const detail = row ? await get('tasks/' + expanded) : null
        if (!signal.aborted) {
          publish({
            page,
            refresh,
            listKey: JSON.stringify([directoryId, status, query, offset]),
            detail: detail?.scan_id === row?.scan_id ? detail : null,
          })
        }
      } catch (e) {
        if (!signal.aborted) setError(getErrorMessage(e))
      } finally {
        loading = false
        if (again && !signal.aborted) {
          again = false
          load(true)
        }
      }
    }
    load()
    reload.current = () => load(true)
    return () => {
      reload.current = null
      controller.abort()
    }
  }, [directoryId, status, query, offset, expanded, refresh, filter])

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

  const changePage = useCallback((next) => {
    setOffset(next)
    setExpanded(0)
  }, [])
  const action = async (path) => {
    setActionError('')
    setSubmitting(true)
    try {
      await scrapeRequest(path, { method: 'POST' })
      setRefresh((v) => v + 1)
    } catch (e) {
      setActionError(getErrorMessage(e))
    } finally {
      setSubmitting(false)
    }
  }
  const counts = page?.counts || {}
  const total = Object.values(counts).reduce((a, b) => a + b, 0)
  const unfinished = activeScrapeStatuses.reduce((sum, key) => sum + (counts[key] || 0), 0)
  const scan = page?.scan
  const processed = resultFilters.reduce((sum, key) => sum + (counts[key] || 0), 0)
  const filterCounts = { ...counts, '': total, processing: unfinished, processed }
  const active = scan?.status === 'running'
  const processing = active || page?.retrying || busy || unfinished > 0
  const scanError = scan?.status === 'failed' && scan.error
  const showRetry = !active && (counts.failed > 0 || counts.partial > 0)
  const overviewFilters = active ? ['', 'processing'] : ['', 'unprocessed', 'processing']
  const filterLabel = (key) => (active && key === '' ? zh('本轮', 'This scan') : label(key))
  const filterButton = (key) => {
    const count = filterCounts[key] || 0
    return (
      <button
        type="button"
        key={key}
        aria-pressed={status === key}
        className={
          'inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap border text-[11px] font-medium hover:bg-zinc-200 aria-pressed:border-blue-500 aria-pressed:bg-blue-50 aria-pressed:text-blue-700 dark:hover:border-zinc-500 dark:hover:bg-ui-hover dark:aria-pressed:border-blue-400 dark:aria-pressed:bg-ui-blue-hover dark:aria-pressed:text-blue-300 ' +
          (overviewFilters.includes(key)
            ? 'h-7 px-2 ' + filterFrame
            : 'h-[22px] rounded-md border-transparent px-1.5') +
          (key === 'processing' && processing ? ' scrape-processing' : '')
        }
        onClick={() => filter(key)}
      >
        {filterLabel(key)}{' '}
        <span
          className={'font-semibold tabular-nums ' + (status === key ? '' : tone(count ? key : ''))}
        >
          {count}
        </span>
      </button>
    )
  }
  const filterOption = (key) => (
    <option key={key} value={key}>
      {filterLabel(key)} {filterCounts[key] || 0}
    </option>
  )
  const retryControls = showRetry && (
    <div className="ml-auto flex items-center gap-2 text-[11px]">
      <p role="status" className={tone('partial')}>
        {zh(
          `${counts.partial || 0} 个任务部分成功，${counts.failed || 0} 个失败`,
          `${counts.partial || 0} partial, ${counts.failed || 0} failed`
        )}
      </p>
      <button
        type="button"
        className="inline-flex h-[22px] shrink-0 items-center gap-1 rounded-md border border-ui-primary bg-transparent px-2 font-semibold text-ui-primary-hover enabled:hover:bg-blue-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-blue-300 dark:enabled:hover:bg-ui-blue-hover"
        disabled={directoryMissing || processing}
        title={
          directoryMissing ? zh('目录缺失，无法重试', 'Directory missing, cannot retry') : undefined
        }
        onClick={() => action('directories/' + directoryId + '/retry')}
      >
        <ReplayOutlinedIcon sx={{ fontSize: 13 }} />
        {zh('全部重试', 'Retry all')}
      </button>
    </div>
  )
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
  return (
    <div className="flex h-full min-h-0 flex-col gap-2 overflow-hidden text-sm text-zinc-800 dark:text-ui-text">
      {notices}
      {page && (
        <TaskClock active={active || page.tasks?.some((t) => t.started && !t.finished)}>
          <section className="flex shrink-0 flex-col gap-2 text-xs empty:hidden">
            {active && (
              <>
                <div className="flex min-h-[22px] w-full items-center gap-2 sm:gap-3">
                  <strong className={'flex-1 ' + tone('running')}>
                    {zh('正在处理', 'Processing')}
                  </strong>
                  <button
                    type="button"
                    className={button + ' shrink-0'}
                    disabled={busy}
                    onClick={() => action('scans/' + scan.id + '/cancel')}
                  >
                    {zh('停止', 'Stop')}
                  </button>
                  <span className="shrink-0">
                    {zh('进度', 'Progress')} {scan.done} / {scan.total}
                  </span>

                  <span className="ml-auto hidden tabular-nums sm:inline">
                    {zh('用时', 'Elapsed')} <Duration started={scan.started} />
                  </span>
                </div>
                <progress
                  className="block h-1 w-full appearance-none overflow-hidden rounded-full border-0 bg-zinc-200 text-blue-700 dark:bg-zinc-700 dark:text-sky-400 [&::-moz-progress-bar]:bg-current [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:bg-current"
                  value={scan.done}
                  max={scan.total || 1}
                  aria-label={zh('进度', 'Progress')}
                />
              </>
            )}
            {scanError && <p className="w-full break-all text-red-500">{scanError}</p>}
            {wideFilters && (
              <div className="flex flex-wrap items-center gap-2">
                <div className="flex items-center gap-2 overflow-x-auto">
                  {overviewFilters.map(filterButton)}
                  <div
                    role="group"
                    aria-label={label('processed')}
                    className={'inline-flex shrink-0 items-center border p-0.5 ' + filterFrame}
                  >
                    {filterButton('processed')}
                    <div className="ml-1 flex items-center gap-0.5 border-l border-zinc-300 pl-1 dark:border-ui-border">
                      {resultFilters.map(filterButton)}
                    </div>
                  </div>
                </div>
                {retryControls}
              </div>
            )}
          </section>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {!wideFilters && (
              <select
                className={toolbarField + ' max-w-[42%]'}
                aria-label={zh('状态', 'Status')}
                value={status}
                onChange={(e) => filter(e.target.value)}
              >
                {overviewFilters.map(filterOption)}
                <optgroup label={label('processed')}>
                  {filterOption('processed')}
                  {resultFilters.map(filterOption)}
                </optgroup>
              </select>
            )}
            <input
              type="search"
              className={toolbarField + ' w-48 max-w-full flex-1 basis-32 sm:flex-none lg:w-56'}
              aria-label={zh('文件名或番号', 'Filename or code')}
              placeholder={zh('搜索文件名或番号', 'Search filename or code')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value)
                setOffset(0)
                setExpanded(0)
              }}
            />
            {!wideFilters && retryControls}
            <TaskPagination total={page.total} offset={offset} onChange={changePage} />
          </div>
          <div
            key={listKey}
            role="region"
            aria-label={zh('任务列表', 'Task list')}
            className="min-h-0 flex-1 divide-y overflow-y-auto overscroll-contain rounded-xl border px-1.5 [scrollbar-gutter:stable] dark:divide-ui-border dark:border-ui-border sm:px-2"
          >
            {page.tasks?.map((t, index) => (
              <div key={t.id}>
                <TaskRow
                  id={t.id}
                  sequence={offset + index + 1}
                  filename={t.filename}
                  code={t.jav_id > 0 ? t.code : ''}
                  shared={t.jav_id > 0 && t.shared}
                  status={t.status}
                  current={t.current}
                  started={t.started}
                  finished={t.finished}
                  expanded={expanded === t.id}
                  setExpanded={setExpanded}
                />
                {expanded === t.id && detail?.id === t.id && (
                  <Details task={detail} action={action} busy={busy} />
                )}
              </div>
            ))}
            {!page.tasks?.length && !error && (
              <p className="py-4 text-center">
                {page.total ? zh('加载中…', 'Loading…') : zh('暂无匹配文件', 'No matching files')}
              </p>
            )}
          </div>
        </TaskClock>
      )}
    </div>
  )
}
