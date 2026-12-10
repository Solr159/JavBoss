import { useEffect, useState } from 'react'
import { Avatar, Button, IconButton, InputAdornment, TextField } from '@mui/material'
import SearchRoundedIcon from '@mui/icons-material/SearchRounded'
import { fetchJavIdolOptions } from '@/features/jav/api'
import { directoryScopeKey } from '@/query/listQueries'
import { useStore } from '@/store'
import { configFlag } from '@/utils/config'
import { getErrorMessage } from '@/utils/errors'
import { getIdolDisplayName } from '@/utils/javIdol'
import { zh } from '@/utils/i18n'

const PAGE_SIZE = 60

function IdolList({ search, buildJavUrl, selectedIds, onSelect, preferChineseName }) {
  const [items, setItems] = useState([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    fetchJavIdolOptions({ search, offset, limit: PAGE_SIZE, signal: controller.signal })
      .then((data) => {
        if (controller.signal.aborted) return
        setItems((current) => {
          const merged = new Map((offset ? current : []).map((item) => [item.id, item]))
          for (const item of data.items || []) merged.set(item.id, item)
          return [...merged.values()]
        })
        setTotal(data.total || 0)
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [search, offset, retry])

  return (
    <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-1" aria-busy={loading}>
      <ul className="space-y-1">
        {items.map((item) => {
          const name = getIdolDisplayName(item, preferChineseName)
          const active = selectedIds.includes(Number(item.id))
          const workCount = Number(item.work_count) || 0
          return (
            <li key={item.id}>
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
                <Avatar
                  src={`/jav/idols/${item.id}/avatar`}
                  alt=""
                  slotProps={{ img: { loading: 'lazy', decoding: 'async' } }}
                  sx={{ width: 28, height: 28, flexShrink: 0, fontSize: 12 }}
                >
                  <span aria-hidden="true">{Array.from(name)[0]}</span>
                </Avatar>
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
        })}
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
      {!loading && !error && offset + PAGE_SIZE < total && (
        <Button fullWidth size="small" onClick={() => setOffset((value) => value + PAGE_SIZE)}>
          {zh('加载更多', 'Load more')}
        </Button>
      )}
    </div>
  )
}

export default function JavIdolSidebar({ buildJavUrl }) {
  const selectedIds = useStore((state) => state.javIdolIds)
  const scopeKey = useStore(directoryScopeKey)
  const preferChineseName = useStore((state) =>
    configFlag(state.config?.jav_idol_prefer_chinese_name)
  )
  const [draft, setDraft] = useState('')
  const [search, setSearch] = useState('')
  const select = (ids) =>
    useStore.getState().updateQuery({
      javIdolIds: ids,
      javPage: 1,
      javRandomMode: false,
      javTempSort: '',
    })

  return (
    <aside
      className="jav-idol-sidebar bg-white dark:bg-ui-surface"
      aria-label={zh('女优筛选', 'Idol filter')}
    >
      <div className="border-b border-gray-200 p-2 dark:border-ui-border">
        <div className="flex flex-wrap items-center justify-between gap-1">
          <h2 className="px-1 text-sm font-semibold">{zh('女优', 'Idols')}</h2>
          <Button size="small" disabled={!selectedIds.length} onClick={() => select([])}>
            {zh('清除', 'Clear')}
          </Button>
        </div>
        <form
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
                endAdornment: (
                  <InputAdornment position="end">
                    <IconButton
                      size="small"
                      type="submit"
                      aria-label={zh('搜索女优', 'Search idols')}
                    >
                      <SearchRoundedIcon fontSize="small" />
                    </IconButton>
                  </InputAdornment>
                ),
              },
            }}
          />
        </form>
      </div>
      <IdolList
        key={JSON.stringify([search, scopeKey])}
        search={search}
        buildJavUrl={buildJavUrl}
        selectedIds={selectedIds}
        onSelect={select}
        preferChineseName={preferChineseName}
      />
    </aside>
  )
}
