import { memo, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  Button,
  Divider,
  IconButton,
  InputAdornment,
  Menu,
  MenuItem,
  SvgIcon,
  TextField,
} from '@mui/material'
import CheckBoxOutlinedIcon from '@mui/icons-material/CheckBoxOutlined'
import CheckBoxOutlineBlankRoundedIcon from '@mui/icons-material/CheckBoxOutlineBlankRounded'
import CheckRoundedIcon from '@mui/icons-material/CheckRounded'
import ChevronLeftRoundedIcon from '@mui/icons-material/ChevronLeftRounded'
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import FolderSpecialRoundedIcon from '@mui/icons-material/FolderSpecialRounded'
import FolderSpecialOutlinedIcon from '@mui/icons-material/FolderSpecialOutlined'
import PeopleAltOutlinedIcon from '@mui/icons-material/PeopleAltOutlined'
import SearchRoundedIcon from '@mui/icons-material/SearchRounded'
import { fetchJavIdolSidebar } from '@/features/jav/api'
import useIdolSidebarPreference from '@/features/jav/hooks/useIdolSidebarPreference'
import useVirtualIdolList from '@/features/jav/hooks/useVirtualIdolList'
import { useLibraryRevision } from '@/query/libraryInvalidation'
import { useStore } from '@/store'
import { configFlag } from '@/utils/config'
import { getErrorMessage } from '@/utils/errors'
import { getIdolDisplayName } from '@/utils/javIdol'
import { zh } from '@/utils/i18n'

// Keep native button activation from triggering page-wide shortcuts.
function handleButtonKeyDown(event) {
  if (event.key === ' ' || event.key === 'Enter') event.stopPropagation()
}

function IdolSidebarAvatar({ id, name }) {
  const [status, setStatus] = useState('loading')
  const revision = useLibraryRevision((state) => state.revision)
  useEffect(() => {
    setStatus((current) => (current === 'error' ? 'loading' : current))
  }, [revision])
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
    <a
      href={buildJavUrl({ idolIds: [item.id] })}
      aria-current={active ? 'true' : undefined}
      title={name}
      onClick={(event) => {
        if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
          return
        event.preventDefault()
        onSelect(item)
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
  )
})

function normalizeIdolSearch(value) {
  return value.normalize('NFKC').toLowerCase().replace(/\s+/g, '')
}

function indexIdol({ search_terms: terms = [], ...item }) {
  // Keep name boundaries so a substring cannot match across two aliases.
  const searchText = [item.name, item.chinese_name, ...terms]
    .filter(Boolean)
    .map(normalizeIdolSearch)
    .join('\n')
  return { ...item, searchText }
}

const IdolList = memo(function IdolList({
  search,
  soloOnly,
  favoriteGroup,
  visible,
  buildJavUrl,
  selectedIds,
  onSelect,
  preferChineseName,
}) {
  const [allItems, setAllItems] = useState([])
  const items = useMemo(
    () => (search ? allItems.filter((item) => item.searchText.includes(search)) : allItems),
    [allItems, search]
  )
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const revision = useLibraryRevision((state) => state.revision)
  const { scrollRef, virtualizer, ...listEvents } = useVirtualIdolList(
    items,
    search ? null : selectedIds[0],
    visible
  )

  useLayoutEffect(() => {
    scrollRef.current.scrollTop = 0
  }, [search, scrollRef])

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    fetchJavIdolSidebar({ soloOnly, favoriteGroupId: favoriteGroup?.id, signal: controller.signal })
      .then((data) => {
        if (!controller.signal.aborted) {
          setAllItems((data.items || []).filter((item) => item.work_count > 0).map(indexIdol))
        }
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [favoriteGroup, retry, revision, soloOnly])

  // Contain absolutely positioned screen-reader text within the list's own scroll area.
  return (
    <div
      ref={scrollRef}
      {...listEvents}
      className="relative min-h-0 flex-1 overflow-y-auto overscroll-contain p-1"
      aria-busy={loading}
    >
      <ul className="relative" style={{ height: virtualizer.getTotalSize() }}>
        {virtualizer.getVirtualItems().map((row) => {
          const item = items[row.index]
          return (
            <li
              key={row.key}
              ref={virtualizer.measureElement}
              data-index={row.index}
              aria-posinset={row.index + 1}
              aria-setsize={items.length}
              className="absolute left-0 top-0 w-full"
              style={{ transform: `translateY(${row.start}px)` }}
            >
              <IdolSidebarItem
                item={item}
                active={selectedIds.includes(Number(item.id))}
                buildJavUrl={buildJavUrl}
                onSelect={onSelect}
                preferChineseName={preferChineseName}
              />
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
          {search
            ? zh('没有匹配的女优', 'No matching idols')
            : favoriteGroup
              ? zh('该收藏夹暂无女优', 'No idols in this favorite')
              : zh('暂无女优数据', 'No idol data')}
        </p>
      )}
    </div>
  )
})

function IdolFavoriteMenu({ groups, favoriteGroup, onSelect }) {
  const [anchorEl, setAnchorEl] = useState(null)
  const loadGroups = useStore((state) => state.loadJavFavoriteGroups)
  const loading = useStore((state) => state.favoriteGroupsLoadingByType.idol)
  const error = useStore((state) => state.favoriteGroupsErrorByType.idol)
  const label = zh('女优收藏夹', 'Idol favorites')
  const choose = (id) => {
    setAnchorEl(null)
    onSelect(id)
  }

  return (
    <>
      <Button
        size="small"
        sx={{
          minWidth: 0,
          minHeight: 0,
          height: 26,
          px: 0.5,
          gap: 0.5,
          textTransform: 'none',
          borderRadius: favoriteGroup ? 1 : '50%',
          '@media (641px <= width <= 900px)': { px: 0.25, gap: 0.25 },
        }}
        color={favoriteGroup ? 'primary' : 'inherit'}
        title={favoriteGroup?.name || label}
        aria-label={favoriteGroup ? `${label} · ${favoriteGroup.name}` : label}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onKeyDown={handleButtonKeyDown}
        onClick={(event) => {
          setAnchorEl(event.currentTarget)
          loadGroups('idol')
        }}
      >
        {favoriteGroup ? (
          <>
            <FolderSpecialRoundedIcon sx={{ fontSize: 17 }} />
            <span className="truncate text-xs">{favoriteGroup.name}</span>
          </>
        ) : (
          <FolderSpecialOutlinedIcon sx={{ fontSize: 17, color: 'action.active' }} />
        )}
      </Button>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        slotProps={{
          list: {
            dense: true,
            'aria-label': label,
            sx: {
              p: 0.75,
              '& .MuiMenuItem-root': {
                minHeight: 36,
                px: 1.25,
                py: 0.5,
                gap: 1,
                borderRadius: 2,
                fontSize: 13,
                '&.Mui-selected': { color: 'var(--theme-blue-text, #1d4ed8)', fontWeight: 600 },
                '&:not(.Mui-selected) svg': { color: 'text.secondary' },
              },
            },
          },
          paper: {
            sx: {
              mt: 0.5,
              minWidth: 188,
              maxWidth: 'min(300px, 100vw - 32px)',
              maxHeight: 'min(360px, 100dvh - 32px)',
              borderRadius: 3,
              border: 1,
              borderColor: 'divider',
              boxShadow: '0 8px 24px rgb(0 0 0 / 12%), 0 2px 6px rgb(0 0 0 / 6%)',
            },
          },
        }}
      >
        <MenuItem
          role="menuitemradio"
          aria-checked={!favoriteGroup}
          selected={!favoriteGroup}
          onClick={() => choose(null)}
        >
          <PeopleAltOutlinedIcon sx={{ fontSize: 18 }} />
          <span className="flex-1">{zh('全部女优', 'All idols')}</span>
          {!favoriteGroup && <CheckRoundedIcon sx={{ fontSize: 18 }} />}
        </MenuItem>
        <Divider component="li" sx={{ mx: 1 }} />
        {groups.map((group) => (
          <MenuItem
            key={group.id}
            role="menuitemradio"
            aria-checked={group.id === favoriteGroup?.id}
            selected={group.id === favoriteGroup?.id}
            onClick={() => choose(group.id)}
          >
            <FolderSpecialOutlinedIcon sx={{ fontSize: 18 }} />
            <span className="flex-1 truncate" title={group.name}>
              {group.name}
            </span>
            {group.id === favoriteGroup?.id && <CheckRoundedIcon sx={{ fontSize: 18 }} />}
          </MenuItem>
        ))}
        {error ? (
          <MenuItem title={error} onClick={() => loadGroups('idol', { force: true })}>
            {zh('加载失败，点击重试', 'Load failed. Retry')}
          </MenuItem>
        ) : (
          !groups.length && (
            <MenuItem disabled>
              {loading ? zh('加载中…', 'Loading...') : zh('暂无收藏夹', 'No favorites')}
            </MenuItem>
          )
        )}
      </Menu>
    </>
  )
}

function IdolSidebarSettings({ soloOnly, onToggle }) {
  const [anchorEl, setAnchorEl] = useState(null)
  const label = zh('女优侧边栏设置', 'Idol sidebar settings')
  const CheckIcon = soloOnly ? CheckBoxOutlinedIcon : CheckBoxOutlineBlankRoundedIcon
  return (
    <>
      <IconButton
        size="small"
        sx={{ p: '5px', '@media (641px <= width <= 900px)': { p: '3px' } }}
        title={label}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onKeyDown={handleButtonKeyDown}
        onClick={(event) => setAnchorEl(event.currentTarget)}
      >
        <SvgIcon sx={{ fontSize: 15 }}>
          <g fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round">
            <path d="M12 2C13.9 2 13.8 3.7 15.2 4.3S17.7 3.6 19.1 4.9 19.1 7.4 19.7 8.8 22 10.1 22 12 20.3 13.8 19.7 15.2 20.4 17.7 19.1 19.1 16.6 19.1 15.2 19.7 13.9 22 12 22 10.2 20.3 8.8 19.7 6.3 20.4 4.9 19.1 4.9 16.6 4.3 15.2 2 13.9 2 12 3.7 10.2 4.3 8.8 3.6 6.3 4.9 4.9 7.4 4.9 8.8 4.3 10.1 2 12 2Z" />
            <circle cx="12" cy="12" r="3.5" />
          </g>
        </SvgIcon>
      </IconButton>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        slotProps={{
          list: { dense: true, 'aria-label': label, sx: { p: 0.75 } },
          paper: { sx: { mt: 0.5, borderRadius: 3, border: 1, borderColor: 'divider' } },
        }}
      >
        <MenuItem
          role="menuitemcheckbox"
          aria-checked={soloOnly}
          sx={{ minHeight: 36, px: 1.25, gap: 1, borderRadius: 2, fontSize: 13 }}
          onClick={() => {
            onToggle()
            setAnchorEl(null)
          }}
        >
          <CheckIcon color={soloOnly ? 'primary' : 'action'} sx={{ fontSize: 18 }} />
          {zh('仅显示有单体作品的女优', 'Only idols with solo works')}
        </MenuItem>
      </Menu>
    </>
  )
}

export default function JavIdolSidebar({ buildJavUrl }) {
  const [collapsed, toggleCollapsed] = useIdolSidebarPreference(
    'javboss.jav.idolSidebarCollapsed',
    false
  )
  const [soloOnly, toggleSoloOnly] = useIdolSidebarPreference(
    'javboss.jav.idolSidebarSoloOnly',
    true
  )
  const panelId = useId()
  const toggleLabel = collapsed
    ? zh('展开女优侧边栏', 'Expand idol sidebar')
    : zh('收起女优侧边栏', 'Collapse idol sidebar')
  const selectedIds = useStore((state) => state.javIdolIds)
  const preferChineseName = useStore((state) =>
    configFlag(state.config?.jav_idol_prefer_chinese_name)
  )
  const searchRef = useRef(null)
  const [search, setSearch] = useState('')
  const [groupId, setGroupId] = useState(null)
  const groups = useStore((state) => state.favoriteGroupsByType.idol)
  // A refreshed group also refreshes its members. Deleted groups fall back to all idols.
  const favoriteGroup = groups.find((group) => group.id === groupId)

  const select = useStore((state) => state.selectJavSidebarIdol)

  return (
    <aside
      className="jav-idol-sidebar bg-white dark:bg-ui-surface"
      aria-label={zh('女优筛选', 'Idol filter')}
      data-collapsed={collapsed}
    >
      <div className="flex items-center justify-between p-1">
        {!collapsed && (
          <div className="flex min-w-0 items-center">
            <h2 className="shrink-0 px-1 text-sm font-semibold min-[641px]:max-[901px]:px-0 min-[641px]:max-[901px]:text-xs">
              {zh('女优', 'Idols')}
            </h2>
            <IdolFavoriteMenu groups={groups} favoriteGroup={favoriteGroup} onSelect={setGroupId} />
            <IdolSidebarSettings soloOnly={soloOnly} onToggle={toggleSoloOnly} />
          </div>
        )}
        <IconButton
          size="small"
          sx={{ fontSize: 20, '@media (641px <= width <= 900px)': { p: 0.25 } }}
          title={toggleLabel}
          aria-label={toggleLabel}
          aria-expanded={!collapsed}
          aria-controls={panelId}
          onClick={toggleCollapsed}
          onKeyDown={handleButtonKeyDown}
        >
          {collapsed ? (
            <ChevronRightRoundedIcon fontSize="inherit" />
          ) : (
            <ChevronLeftRoundedIcon fontSize="inherit" />
          )}
        </IconButton>
      </div>
      <div
        id={panelId}
        hidden={collapsed}
        className={collapsed ? 'hidden' : 'flex min-h-0 flex-1 flex-col'}
      >
        <div className="border-b border-gray-200 px-2 pb-2 dark:border-ui-border">
          <TextField
            fullWidth
            size="small"
            type="search"
            inputRef={searchRef}
            placeholder={zh('搜索女优', 'Search idols')}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            slotProps={{
              htmlInput: { 'aria-label': zh('搜索女优', 'Search idols') },
              input: {
                sx: {
                  height: 30,
                  fontSize: 12,
                  pr: 0.5,
                  '& input': { px: 1, py: 0.5, lineHeight: '20px' },
                  '& input::-webkit-search-cancel-button': { display: 'none' },
                },
                endAdornment: (
                  <InputAdornment position="end" disablePointerEvents={!search} sx={{ ml: 0 }}>
                    {search ? (
                      <IconButton
                        size="small"
                        aria-label={zh('清空搜索', 'Clear search')}
                        onKeyDown={handleButtonKeyDown}
                        onClick={() => {
                          setSearch('')
                          searchRef.current?.focus()
                        }}
                        sx={{
                          p: 0.5,
                          '&:hover': { bgcolor: 'action.selected', color: 'text.primary' },
                        }}
                      >
                        <CloseRoundedIcon sx={{ fontSize: 16 }} />
                      </IconButton>
                    ) : (
                      <SearchRoundedIcon sx={{ fontSize: 18 }} />
                    )}
                  </InputAdornment>
                ),
              },
            }}
          />
        </div>
        <IdolList
          key={`${favoriteGroup?.id ?? 'all'}:${soloOnly}`}
          soloOnly={soloOnly}
          search={normalizeIdolSearch(search)}
          favoriteGroup={favoriteGroup}
          visible={!collapsed}
          buildJavUrl={buildJavUrl}
          selectedIds={selectedIds}
          onSelect={select}
          preferChineseName={preferChineseName}
        />
      </div>
    </aside>
  )
}
