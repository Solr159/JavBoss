import { memo, useCallback, useEffect, useId, useState } from 'react'
import { Button, IconButton, InputAdornment, TextField } from '@mui/material'
import ChevronLeftRoundedIcon from '@mui/icons-material/ChevronLeftRounded'
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded'
import SearchRoundedIcon from '@mui/icons-material/SearchRounded'
import { fetchJavIdolOptions } from '@/features/jav/api'
import useIdolSidebarPreference from '@/features/jav/hooks/useIdolSidebarPreference'
import Tooltip from '@/shared/ui/Tooltip'
import { directoryScopeKey } from '@/query/listQueries'
import { buildJavQueryLink } from '@/navigation/queryLinks'
import { useStore } from '@/store'
import { configFlag } from '@/utils/config'
import { getErrorMessage } from '@/utils/errors'
import { getIdolDisplayName } from '@/utils/javIdol'
import { zh } from '@/utils/i18n'

const PAGE_SIZE = 200

function IdolSidebarAvatar({ id, name }) {
  const [status, setStatus] = useState('loading')
  return (
    <span
      aria-hidden="true"
      className="jav-idol-sidebar-avatar relative flex h-7 w-7 shrink-0 items-center justify-center overflow-hidden rounded-full bg-gray-400 text-xs font-normal text-white dark:bg-gray-600"
    >
      {status !== 'loaded' && Array.from(name)[0]}
      {status !== 'error' && (
        // MUI Avatar preloads src independently, bypassing native lazy loading.
        <img
          src={`/jav/idols/${id}/avatar?thumbnail=1`}
          alt=""
          width={28}
          height={28}
          loading="lazy"
          decoding="async"
          className={`absolute inset-0 h-full w-full object-cover ${status === 'loaded' ? 'opacity-100' : 'opacity-0'}`}
          onLoad={() => setStatus('loaded')}
          onError={() => setStatus('error')}
        />
      )}
    </span>
  )
}

// linkContext invalidates memoized rows when the live URL builder's other filters change.
const IdolSidebarItem = memo(function IdolSidebarItem({
  item,
  active,
  buildJavUrl,
  onSelect,
  preferChineseName,
}) {
  const name = getIdolDisplayName(item, preferChineseName)
  const workCount = Number(item.work_count) || 0
  return (
    <li>
      <a
        href={buildJavUrl({ idolIds: [item.id], page: 1, random: false, tempSort: '' })}
        aria-current={active ? 'true' : undefined}
        title={name}
        onClick={(event) => {
          if (
            event.button !== 0 ||
            event.metaKey ||
            event.ctrlKey ||
            event.shiftKey ||
            event.altKey
          )
            return
          event.preventDefault()
          onSelect([item.id])
        }}
        className={`jav-idol-sidebar-item grid min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-1 rounded-lg p-1.5 text-xs focus-visible:ring-2 focus-visible:ring-blue-500 ${
          active
            ? 'bg-blue-50 font-semibold text-ui-primary-hover dark:bg-ui-blue-surface dark:text-blue-300'
            : 'text-gray-700 hover:bg-gray-100 dark:text-ui-secondary dark:hover:bg-ui-hover'
        }`}
      >
        <IdolSidebarAvatar id={item.id} name={name} />
        <span className="min-w-0 truncate">{name}</span>
        <span
          className="jav-idol-sidebar-count whitespace-nowrap text-[11px] font-normal tabular-nums text-gray-500 dark:text-ui-faint"
          title={zh(`${workCount} 部作品`, `${workCount} works`)}
        >
          {workCount}
          <span className="sr-only">{zh(' 部作品', ' works')}</span>
        </span>
      </a>
    </li>
  )
})

const IdolList = memo(function IdolList({
  search,
  buildJavUrl,
  linkContext,
  selectedIds,
  onSelect,
  preferChineseName,
}) {
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    const loadAll = async () => {
      const idols = new Map()
      let offset = 0
      // The options API is paginated; collect every page before sorting the complete list.
      for (;;) {
        const data = await fetchJavIdolOptions({
          search,
          offset,
          limit: PAGE_SIZE,
          signal: controller.signal,
        })
        if (controller.signal.aborted) return
        const batch = data.items || []
        for (const item of batch) idols.set(item.id, item)
        offset += batch.length
        if (offset >= (data.total || 0)) break
        if (!batch.length) {
          throw new Error(
            zh('女优列表加载不完整，请重试', 'The idol list is incomplete. Please retry.')
          )
        }
      }
      setItems(
        [...idols.values()].sort(
          (a, b) =>
            (Number(b.work_count) || 0) - (Number(a.work_count) || 0) ||
            String(a.name || '').localeCompare(String(b.name || '')) ||
            Number(a.id) - Number(b.id)
        )
      )
    }
    loadAll()
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [search, retry])

  // Contain absolutely positioned screen-reader text within the list's own scroll area.
  return (
    <div
      className="relative min-h-0 flex-1 overflow-y-auto overscroll-contain p-1"
      aria-busy={loading}
    >
      <ul className="space-y-1">
        {items.map((item) => (
          <IdolSidebarItem
            key={item.id}
            item={item}
            active={selectedIds.includes(Number(item.id))}
            buildJavUrl={buildJavUrl}
            linkContext={linkContext}
            onSelect={onSelect}
            preferChineseName={preferChineseName}
          />
        ))}
      </ul>
      {loading && (
        <p role="status" className="p-3 text-center text-xs text-gray-500">
          {zh('加载中…', 'Loading...')}
        </p>
      )}
      {error && (
        <div className="p-2 text-center text-xs">
          <p role="alert" className="text-red-600 dark:text-red-300">
            {error}
          </p>
          <Button size="small" onClick={() => setRetry((value) => value + 1)}>
            {zh('重试', 'Retry')}
          </Button>
        </div>
      )}
      {!loading && !error && !items.length && (
        <p className="p-3 text-center text-xs text-gray-500">
          {zh('暂无女优数据', 'No idol data')}
        </p>
      )}
    </div>
  )
})

export default function JavIdolSidebar({ buildJavUrl }) {
  const [collapsed, toggleCollapsed] = useIdolSidebarPreference()
  const panelId = useId()
  const toggleLabel = collapsed
    ? zh('展开女优侧边栏', 'Expand idol sidebar')
    : zh('收起女优侧边栏', 'Collapse idol sidebar')
  const selectedIds = useStore((state) => state.javIdolIds)
  const scopeKey = useStore(directoryScopeKey)
  // Ignore fields that every sidebar click replaces; preserve all other filters and pins.
  const linkContext = useStore((state) =>
    buildJavQueryLink(state, { idolIds: [], page: 1, random: false, tempSort: '' })
  )
  const preferChineseName = useStore((state) =>
    configFlag(state.config?.jav_idol_prefer_chinese_name)
  )
  const [draft, setDraft] = useState('')
  const [search, setSearch] = useState('')
  const select = useCallback(
    (ids) =>
      useStore.getState().updateQuery({
        javIdolIds: ids,
        javPage: 1,
        javRandomMode: false,
        javTempSort: '',
      }),
    []
  )

  return (
    <aside
      className="jav-idol-sidebar bg-white dark:bg-ui-surface"
      aria-label={zh('女优筛选', 'Idol filter')}
      data-collapsed={collapsed}
    >
      <div className="flex flex-wrap items-center justify-between gap-1 p-1">
        {!collapsed && <h2 className="px-1 text-sm font-semibold">{zh('女优', 'Idols')}</h2>}
        <Tooltip title={toggleLabel}>
          <IconButton
            size="small"
            aria-label={toggleLabel}
            aria-expanded={!collapsed}
            aria-controls={panelId}
            onClick={toggleCollapsed}
            onKeyDown={(event) => {
              // Keep native activation from triggering page-wide shortcuts.
              if (event.key === ' ' || event.key === 'Enter') event.stopPropagation()
            }}
          >
            {collapsed ? (
              <ChevronRightRoundedIcon fontSize="small" />
            ) : (
              <ChevronLeftRoundedIcon fontSize="small" />
            )}
          </IconButton>
        </Tooltip>
      </div>
      <div
        id={panelId}
        hidden={collapsed}
        className={collapsed ? 'hidden' : 'flex min-h-0 flex-1 flex-col'}
      >
        <form
          className="border-b border-gray-200 px-2 pb-2 dark:border-ui-border"
          onSubmit={(event) => {
            event.preventDefault()
            setSearch(draft.trim())
          }}
        >
          <TextField
            fullWidth
            size="small"
            type="search"
            placeholder={zh('搜索女优', 'Search idols')}
            value={draft}
            onChange={(event) => {
              setDraft(event.target.value)
              if (!event.target.value) setSearch('')
            }}
            slotProps={{
              htmlInput: { 'aria-label': zh('搜索女优', 'Search idols') },
              input: {
                sx: {
                  height: 30,
                  fontSize: 12,
                  pr: 0.5,
                  '& input': { px: 1, py: 0.5 },
                },
                endAdornment: (
                  <InputAdornment position="end" sx={{ ml: 0 }}>
                    <IconButton
                      size="small"
                      type="submit"
                      aria-label={zh('搜索女优', 'Search idols')}
                      sx={{ p: 0.5 }}
                    >
                      <SearchRoundedIcon sx={{ fontSize: 18 }} />
                    </IconButton>
                  </InputAdornment>
                ),
              },
            }}
          />
        </form>
        <IdolList
          key={JSON.stringify([search, scopeKey])}
          search={search}
          buildJavUrl={buildJavUrl}
          linkContext={linkContext}
          selectedIds={selectedIds}
          onSelect={select}
          preferChineseName={preferChineseName}
        />
      </div>
    </aside>
  )
}
