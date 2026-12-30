import JavTagFilter from '@/features/jav/components/JavTagFilter'
import FavoriteRatingFilter from '@/features/favorites/components/FavoriteRatingFilter'
import VideoDirectoryFilter from '@/features/video/components/VideoDirectoryFilter'
import { useEffect, useMemo, useRef, useState } from 'react'
import LibraryAddCheckOutlinedIcon from '@mui/icons-material/LibraryAddCheckOutlined'
import RemoveDoneRoundedIcon from '@mui/icons-material/RemoveDoneRounded'
import DoneAllRoundedIcon from '@mui/icons-material/DoneAllRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import PushPinRoundedIcon from '@mui/icons-material/PushPinRounded'
import EditRoundedIcon from '@mui/icons-material/EditRounded'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import FolderOutlinedIcon from '@mui/icons-material/FolderOutlined'
import FolderRoundedIcon from '@mui/icons-material/FolderRounded'
import SearchIcon from '@mui/icons-material/Search'
import LocalOfferOutlinedIcon from '@mui/icons-material/LocalOfferOutlined'
import SettingsOutlinedIcon from '@mui/icons-material/SettingsOutlined'
import ShuffleOutlinedIcon from '@mui/icons-material/ShuffleOutlined'
import { Button, Divider, IconButton, Menu, MenuItem, Popper, Slider } from '@mui/material'
import {
  formatIdolProfileFilterRange,
  IDOL_PROFILE_FILTER_DEFINITIONS,
  normalizeIdolProfileFilters,
} from '@/constants/jav'
import { zh } from '@/utils/i18n'

function isModifiedClick(event) {
  return Boolean(
    event &&
      (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
  )
}

function FilterChip({ label, onRemove, pinned, onTogglePin }) {
  return (
    <span className={`filter-chip ${pinned ? 'filter-chip--pinned' : ''}`}>
      {onTogglePin ? (
        <button
          type="button"
          className="filter-chip__toggle"
          title={pinned ? zh('点击取消固定', 'Click to unpin') : zh('点击固定', 'Click to pin')}
          onClick={onTogglePin}
          onKeyDown={(event) => {
            // Keep native button activation from triggering page-wide shortcuts.
            if (event.key === ' ' || event.key === 'Enter') event.stopPropagation()
          }}
          aria-label={zh(`固定筛选条件 ${label}`, `Pin filter ${label}`)}
          aria-pressed={Boolean(pinned)}
        >
          <span className="filter-chip__label">{label}</span>
          {pinned ? <PushPinRoundedIcon sx={{ fontSize: 16, flexShrink: 0 }} /> : null}
        </button>
      ) : (
        <span className="filter-chip__label filter-chip__static">{label}</span>
      )}
      {onRemove ? (
        <button
          type="button"
          onClick={onRemove}
          className="filter-chip__remove"
          aria-label={zh(`删除筛选条件 ${label}`, `Remove filter ${label}`)}
        >
          <CloseRoundedIcon fontSize="inherit" />
        </button>
      ) : null}
    </span>
  )
}

function IdolProfileFilter({ definition, value, onChange }) {
  const anchorRef = useRef(null)
  const closeTimerRef = useRef(null)
  const draggingRef = useRef(false)
  const pointerInsideRef = useRef(false)
  const [open, setOpen] = useState(false)
  const [draftEnabled, setDraftEnabled] = useState(value.enabled)
  const [draftRange, setDraftRange] = useState([value.min, value.max])
  const label = zh(definition.label[0], definition.label[1])
  const rangeLabel = formatIdolProfileFilterRange(
    definition,
    { enabled: draftEnabled, min: draftRange[0], max: draftRange[1] },
    zh
  )

  const cancelClose = () => {
    if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current)
    closeTimerRef.current = null
    setOpen(true)
  }
  const scheduleClose = () => {
    if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current)
    closeTimerRef.current = window.setTimeout(() => {
      closeTimerRef.current = null
      if (draggingRef.current || pointerInsideRef.current) return
      setOpen(false)
    }, 0)
  }
  const handleMouseEnter = () => {
    pointerInsideRef.current = true
    cancelClose()
  }
  const handleMouseLeave = () => {
    pointerInsideRef.current = false
    scheduleClose()
  }

  useEffect(
    () => () => {
      if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current)
    },
    []
  )

  useEffect(() => {
    if (draggingRef.current) return
    setDraftEnabled(value.enabled)
    setDraftRange([value.min, value.max])
  }, [value.enabled, value.max, value.min])

  useEffect(() => {
    if (!open) return undefined
    const handleKeyDown = (event) => {
      if (event.key === 'Escape' && !draggingRef.current) setOpen(false)
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [open])

  return (
    <div
      className="idol-profile-filter"
      onMouseEnter={handleMouseEnter}
      onMouseLeave={handleMouseLeave}
      onFocusCapture={cancelClose}
      onBlurCapture={scheduleClose}
    >
      <button
        ref={anchorRef}
        type="button"
        className={`filter-action-button ${draftEnabled ? 'filter-action-button--active' : ''}`}
        onClick={cancelClose}
        aria-haspopup="dialog"
        aria-expanded={open}
      >
        <span className="idol-profile-filter__label">{label}</span>
        {draftEnabled ? <span className="idol-profile-filter__range">{rangeLabel}</span> : null}
      </button>
      <Popper
        open={open}
        anchorEl={anchorRef.current}
        placement="bottom-start"
        modifiers={[{ name: 'offset', options: { offset: [0, 0] } }]}
        sx={{ zIndex: 60 }}
      >
        <div
          className="idol-profile-filter__popover-hitbox"
          onMouseEnter={handleMouseEnter}
          onMouseLeave={handleMouseLeave}
          onFocusCapture={cancelClose}
          onBlurCapture={scheduleClose}
        >
          <div
            className="idol-profile-filter__popover"
            role="dialog"
            aria-label={zh(`${label}筛选`, `${label} filter`)}
          >
            <div className="idol-profile-filter__popover-header">
              <span>{rangeLabel}</span>
              {draftEnabled ? (
                <button
                  type="button"
                  className="idol-profile-filter__clear"
                  onClick={() => {
                    draggingRef.current = false
                    setDraftEnabled(false)
                    setDraftRange([definition.min, definition.max])
                    setOpen(false)
                    onChange?.(definition.key, {
                      enabled: false,
                      min: definition.min,
                      max: definition.max,
                    })
                  }}
                >
                  {zh('清除', 'Clear')}
                </button>
              ) : null}
            </div>
            <Slider
              value={draftRange}
              onPointerDown={() => {
                draggingRef.current = true
                setDraftEnabled(true)
              }}
              onChange={(_, range) => {
                if (Array.isArray(range)) {
                  setDraftEnabled(true)
                  setDraftRange(range)
                }
              }}
              onChangeCommitted={(_, range) => {
                const wasDragging = draggingRef.current
                draggingRef.current = false
                if (Array.isArray(range)) {
                  setDraftEnabled(true)
                  setDraftRange(range)
                  onChange?.(definition.key, {
                    enabled: true,
                    min: range[0],
                    max: range[1],
                  })
                }
                if (wasDragging && !pointerInsideRef.current) scheduleClose()
              }}
              min={definition.min}
              max={definition.max}
              step={definition.step}
              disableSwap
              getAriaLabel={(index) =>
                index === 0
                  ? zh(`最低${label}`, `Minimum ${label}`)
                  : zh(`最高${label}`, `Maximum ${label}`)
              }
              sx={{
                width: '100%',
                color: draftEnabled ? 'primary.main' : '#94a3b8',
                p: 0,
                height: 4,
                '& .MuiSlider-rail, & .MuiSlider-track': { height: 4 },
                '& .MuiSlider-thumb': { width: 12, height: 12 },
                '& .MuiSlider-thumb::after': { width: 20, height: 20 },
              }}
            />
          </div>
        </div>
      </Popper>
    </div>
  )
}

function IdolProfileFilters({ filters, onChange, showClear, onClear }) {
  const normalized = useMemo(() => normalizeIdolProfileFilters(filters), [filters])

  return (
    <div className="idol-profile-filters" aria-label={zh('女优资料筛选', 'Idol profile filters')}>
      {IDOL_PROFILE_FILTER_DEFINITIONS.map((definition) => (
        <IdolProfileFilter
          key={definition.key}
          definition={definition}
          value={normalized[definition.key]}
          onChange={onChange}
        />
      ))}
      {showClear ? (
        <button
          type="button"
          className="filter-clear-button idol-profile-filters__clear"
          onClick={onClear}
        >
          {zh('清空', 'Clear')}
        </button>
      ) : null}
    </div>
  )
}

function SelectionMenu({
  count,
  groupRef,
  onSelectPage,
  onDeselectPage,
  onSelectAll,
  onDeselectAll,
  pageAvailable,
  allAvailable,
  busy,
}) {
  const [anchorEl, setAnchorEl] = useState(null)
  const label = zh('多选菜单', 'Selection menu')
  const renderAction = (text, action, available, select = false) => {
    const Icon = select ? DoneAllRoundedIcon : RemoveDoneRoundedIcon
    return (
      <MenuItem
        sx={{ gap: 1.25, px: 1.25, py: 0.875, borderRadius: '8px', fontSize: 13, fontWeight: 500 }}
        disabled={busy || !available}
        onClick={() => {
          setAnchorEl(null)
          action?.()
        }}
      >
        <Icon sx={{ fontSize: 18, color: select ? 'primary.main' : 'text.secondary' }} />
        {text}
      </MenuItem>
    )
  }
  return (
    <>
      <Button
        variant="outlined"
        size="small"
        className="topbar-selection-action"
        onClick={() => setAnchorEl(groupRef.current)}
        disabled={busy}
        aria-label={label}
        aria-description={zh(`已选 ${count} 项`, `${count} selected`)}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        startIcon={<LibraryAddCheckOutlinedIcon />}
        endIcon={<ExpandMoreRoundedIcon />}
        sx={{
          bgcolor: anchorEl ? 'action.selected' : 'background.paper',
          borderRadius: '8px',
          fontWeight: 600,
          whiteSpace: 'nowrap',
          '& .MuiButton-startIcon': { mr: 0.5 },
          '& .MuiButton-endIcon': {
            ml: 0.5,
            transition: 'transform 150ms',
            transform: anchorEl ? 'rotate(180deg)' : 'none',
          },
        }}
      >
        {zh(`已选 ${count} 项`, `${count} selected`)}
      </Button>
      <Menu
        open={Boolean(anchorEl)}
        anchorEl={anchorEl}
        onClose={() => setAnchorEl(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        transformOrigin={{ vertical: 'top', horizontal: 'left' }}
        slotProps={{
          paper: {
            sx: {
              mt: 0.75,
              minWidth: 176,
              borderRadius: '12px',
              border: '1px solid',
              borderColor: 'divider',
              boxShadow: '0 8px 28px rgb(0 0 0 / 14%)',
            },
          },
          list: { dense: true, 'aria-label': label, sx: { p: 0.625 } },
        }}
      >
        {renderAction(zh('选中本页面', 'Select this page'), onSelectPage, pageAvailable, true)}
        {renderAction(zh('取消本页面', 'Deselect this page'), onDeselectPage, pageAvailable)}
        <Divider component="li" sx={{ mx: 1 }} />
        {renderAction(zh('选中全部页面', 'Select all pages'), onSelectAll, allAvailable, true)}
        {renderAction(zh('取消全部页面', 'Deselect all pages'), onDeselectAll, allAvailable)}
      </Menu>
    </>
  )
}

export default function TopBar({
  favoriteEntityType = 'idol',
  favoriteGroups = [],
  favoriteGroupsError = null,
  favoriteGroupsLoading = false,
  favoriteManagerOpen = false,
  favoriteRatings = [],
  idolSoloOnly = true,
  onIdolSoloOnlyChange,
  idolProfileFilters = {},
  studioMovieType = '',
  onStudioMovieTypeChange,
  buildFavoriteGroupUrl,
  filterItems = [],
  hasActiveControlFilter = false,
  isJavMode,
  javSearchHref,
  javSearchInput,
  javTab,
  onClearFilters,
  onFavoriteGroupSelect,
  onFavoriteRatingsChange,
  onIdolProfileFilterChange,
  onHome,
  onRandomClick,
  onOpenFavoriteGroups,
  onOpenFilterEditor,
  filterPresets,
  onOpenVideoTags,
  onApplyJavTags,
  onOpenFavoriteManager,
  onSearchInputChange,
  onSubmitSearch,
  onOpenSelectionOps,
  onClearSelection,
  onSelectPage,
  onDeselectPage,
  onSelectAll,
  onDeselectAll,
  selectionPageAvailable = false,
  selectionAllAvailable = false,
  selectionBusy = false,
  searchHref,
  searchInput,
  selectedCount = 0,
  selectedFavoriteGroupId = null,
}) {
  const headerRef = useRef(null)
  const favoriteMenuRef = useRef(null)
  const selectionRef = useRef(null)
  const [favoriteMenuOpen, setFavoriteMenuOpen] = useState(false)

  const selectedFavoriteGroup = useMemo(() => {
    const selectedId = Number(selectedFavoriteGroupId)
    if (!Number.isFinite(selectedId) || selectedId <= 0) return null
    return favoriteGroups.find((group) => Number(group?.id) === selectedId) || null
  }, [favoriteGroups, selectedFavoriteGroupId])

  const favoriteLabel = useMemo(() => {
    switch (favoriteEntityType) {
      case 'jav':
        return zh('作品收藏夹', 'Work favorites')
      case 'studio':
        return zh('片商收藏夹', 'Studio favorites')
      case 'series':
        return zh('系列收藏夹', 'Series favorites')
      default:
        return zh('女优收藏夹', 'Idol favorites')
    }
  }, [favoriteEntityType])

  useEffect(() => {
    const updateHeight = () => {
      const height = headerRef.current?.getBoundingClientRect().height || 0
      // Keep sticky elements aligned with the header at fractional display scales.
      document.documentElement.style.setProperty('--topbar-height', `${height}px`)
    }
    updateHeight()
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(updateHeight) : null
    if (headerRef.current) observer?.observe(headerRef.current)
    window.addEventListener('resize', updateHeight)
    return () => {
      observer?.disconnect()
      window.removeEventListener('resize', updateHeight)
    }
  }, [])

  useEffect(() => {
    if (!favoriteMenuOpen || favoriteManagerOpen) return undefined
    const handlePointerDown = (event) => {
      if (favoriteMenuRef.current?.contains(event.target)) return
      setFavoriteMenuOpen(false)
    }
    const handleKeyDown = (event) => {
      if (event.key !== 'Escape') return
      setFavoriteMenuOpen(false)
    }
    document.addEventListener('mousedown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [favoriteManagerOpen, favoriteMenuOpen])

  const orderedFilterItems = useMemo(
    () => [
      ...filterItems.filter((item) => item.pinned),
      ...filterItems.filter((item) => !item.pinned),
    ],
    [filterItems]
  )
  const activeSearchInput = isJavMode ? javSearchInput : searchInput
  const activeSearchHref = isJavMode ? javSearchHref : searchHref
  const isJavDownload = isJavMode && javTab === 'download'
  const activeSelectedCount = Number(selectedCount)
  const hasSelection =
    (!isJavMode || javTab === 'list') &&
    Number.isFinite(activeSelectedCount) &&
    activeSelectedCount > 0
  const placeholder = isJavMode
    ? javTab === 'idol'
      ? zh('搜索女优名称', 'Search idol name')
      : javTab === 'studio'
        ? zh('搜索片商名称', 'Search studio name')
        : javTab === 'series'
          ? zh('搜索系列名称', 'Search series name')
          : zh('搜索番号或标题', 'Search code or title')
    : zh('搜索文件名', 'Search filename')
  const showFilterCluster =
    !isJavDownload &&
    (filterItems.length > 0 ||
      Boolean(onOpenFilterEditor) ||
      ((!isJavMode || javTab !== 'idol') && hasActiveControlFilter))

  return (
    <header
      ref={headerRef}
      className={`filter-topbar ${favoriteMenuOpen ? 'filter-topbar--menu-open' : ''}`}
    >
      <div className="filter-topbar__body">
        <button
          type="button"
          onClick={onHome}
          className="filter-topbar__brand"
          aria-label={zh('返回当前页面首页', 'Return to current section home')}
        >
          JavBoss
        </button>
        <div
          className={`filter-topbar__controls ${isJavMode && (javTab === 'studio' || javTab === 'list') ? 'flex-wrap' : isJavMode && javTab === 'idol' ? 'max-md:flex-wrap' : ''}`}
        >
          {!isJavMode ? (
            <div className="relative -ml-1 mr-4 shrink-0 border-r border-slate-200 pr-4 dark:border-ui-border">
              <VideoDirectoryFilter />
            </div>
          ) : null}
          {isJavMode && !isJavDownload ? (
            <div
              ref={favoriteMenuRef}
              className="relative -ml-1 mr-4 shrink-0 border-r border-slate-200 pr-4 dark:border-ui-border"
            >
              <button
                type="button"
                className={`filter-action-button favorite-menu-trigger ${selectedFavoriteGroup ? 'favorite-menu-trigger--selected' : ''}`}
                onClick={() => {
                  setFavoriteMenuOpen((open) => !open)
                  if (!favoriteMenuOpen) onOpenFavoriteGroups?.()
                }}
                aria-label={favoriteLabel}
                aria-haspopup="dialog"
                aria-expanded={favoriteMenuOpen}
                title={selectedFavoriteGroup?.name || favoriteLabel}
              >
                <FolderOutlinedIcon fontSize="small" />
                {selectedFavoriteGroup ? (
                  <span className="max-w-28 truncate">{selectedFavoriteGroup.name}</span>
                ) : null}
                <ExpandMoreRoundedIcon
                  fontSize="small"
                  className="favorite-menu-trigger__chevron"
                />
              </button>
              {favoriteMenuOpen ? (
                <FavoriteGroupMenu
                  title={favoriteLabel}
                  groups={favoriteGroups}
                  selectedGroupId={selectedFavoriteGroupId}
                  loading={favoriteGroupsLoading}
                  error={favoriteGroupsError}
                  buildGroupUrl={buildFavoriteGroupUrl}
                  onSelect={(groupId) => {
                    onFavoriteGroupSelect?.(groupId)
                    setFavoriteMenuOpen(false)
                  }}
                  onOpenManager={(group) => onOpenFavoriteManager?.(group)}
                />
              ) : null}
            </div>
          ) : null}
          {!isJavDownload ? (
            <form onSubmit={onSubmitSearch} className="filter-search form-field-group">
              <input
                className="form-field-input"
                value={activeSearchInput}
                readOnly={filterItems.some(
                  (item) => item.pinned && item.key === (isJavMode ? 'jav-search' : 'video-search')
                )}
                onChange={(event) => onSearchInputChange?.(event.target.value)}
                placeholder={placeholder}
                aria-label={placeholder}
              />
              <Button
                component="a"
                href={activeSearchHref}
                type="submit"
                variant="contained"
                size="small"
                onClick={(event) => {
                  if (isModifiedClick(event)) return
                  event.preventDefault()
                  onSubmitSearch?.(event)
                }}
                sx={{ minWidth: 34, width: 34, height: 30, p: 0, borderRadius: '8px' }}
                aria-label={zh('应用搜索', 'Apply search')}
              >
                <SearchIcon sx={{ fontSize: 17 }} />
              </Button>
            </form>
          ) : null}

          {!isJavMode ? (
            <button
              type="button"
              className="filter-action-button"
              onClick={onOpenVideoTags}
              aria-label={zh('标签', 'Tags')}
            >
              <LocalOfferOutlinedIcon fontSize="small" />
              <span>{zh('标签', 'Tags')}</span>
            </button>
          ) : null}

          {isJavMode && javTab === 'list' ? (
            <FavoriteRatingFilter
              disabled={filterItems.some(
                (item) => item.key === 'jav-favorite-rating' && item.pinned
              )}
              ratings={favoriteRatings}
              onChange={onFavoriteRatingsChange}
            />
          ) : null}

          {isJavMode && javTab === 'list' ? <JavTagFilter onApply={onApplyJavTags} /> : null}

          {isJavMode && javTab === 'studio' ? (
            <div
              role="group"
              aria-label={zh('片商作品类型', 'Studio movie type')}
              className="inline-flex h-[34px] shrink-0 divide-x overflow-hidden rounded-lg border border-gray-200 bg-white text-xs dark:divide-ui-border dark:border-ui-border dark:bg-ui-surface"
            >
              {[
                ['', zh('全部', 'All')],
                ['censored', zh('有码', 'Censored')],
                ['uncensored', zh('无码', 'Uncensored')],
              ].map(([value, label]) => (
                <button
                  key={value}
                  type="button"
                  aria-pressed={studioMovieType === value}
                  onClick={() => onStudioMovieTypeChange(value)}
                  className="px-2 font-medium text-gray-600 hover:bg-gray-50 focus-visible:outline-offset-[-2px] aria-pressed:bg-blue-50 aria-pressed:text-ui-primary-hover dark:text-ui-secondary dark:hover:bg-ui-hover dark:aria-pressed:bg-ui-blue-surface dark:aria-pressed:text-blue-300 sm:px-3"
                >
                  {label}
                </button>
              ))}
            </div>
          ) : null}

          {isJavMode && javTab === 'idol' ? (
            <IdolProfileFilters
              filters={idolProfileFilters}
              onChange={onIdolProfileFilterChange}
              showClear={hasActiveControlFilter}
              onClear={onClearFilters}
            />
          ) : null}

          {onRandomClick ? (
            <button type="button" className="filter-action-button" onClick={onRandomClick}>
              <ShuffleOutlinedIcon fontSize="small" />
              <span>{zh('随机', 'Random')}</span>
            </button>
          ) : null}

          {showFilterCluster ? (
            <div
              className={`filter-topbar__filter-cluster ${filterPresets ? 'filter-topbar__filter-cluster--works' : ''}`}
            >
              {filterPresets}
              {filterItems.length > 0 ? (
                <div
                  className="filter-topbar__conditions"
                  aria-label={zh('当前筛选条件', 'Active filters')}
                >
                  {orderedFilterItems.map((item) => (
                    <FilterChip
                      key={item.key}
                      label={item.label}
                      onRemove={item.onRemove}
                      pinned={item.pinned}
                      onTogglePin={item.onTogglePin}
                    />
                  ))}
                </div>
              ) : null}

              {onOpenFilterEditor ? (
                <button
                  type="button"
                  className="filter-clear-button filter-edit-button"
                  onClick={onOpenFilterEditor}
                  title={zh('编辑筛选条件', 'Edit filters')}
                  aria-label={zh('编辑筛选条件', 'Edit filters')}
                >
                  {zh('编辑', 'Edit')}
                </button>
              ) : null}

              {hasActiveControlFilter || filterItems.length > 0 ? (
                <button type="button" className="filter-clear-button" onClick={onClearFilters}>
                  {zh('清空', 'Clear')}
                </button>
              ) : null}
            </div>
          ) : null}

          <div className="filter-topbar__actions">
            {isJavMode && javTab === 'idol' ? (
              <label className="mr-4 inline-flex h-[34px] shrink-0 cursor-pointer select-none items-center gap-1.5 whitespace-nowrap text-xs font-medium text-gray-700 dark:text-ui-secondary">
                <input
                  type="checkbox"
                  className="h-4 w-4 cursor-pointer accent-ui-primary"
                  name="idolSoloOnly"
                  checked={idolSoloOnly}
                  onChange={(event) => onIdolSoloOnlyChange(event.target.checked)}
                />
                {zh('仅显示有单体作品的女优', 'Only idols with solo works')}
              </label>
            ) : null}
            {hasSelection ? (
              <div
                ref={selectionRef}
                role="group"
                aria-label={zh('多选', 'Multiple selection')}
                className="-my-1 flex flex-col items-center gap-1"
              >
                <div className="flex items-center gap-1.5">
                  <SelectionMenu
                    count={activeSelectedCount}
                    groupRef={selectionRef}
                    onSelectPage={onSelectPage}
                    onDeselectPage={onDeselectPage}
                    onSelectAll={onSelectAll}
                    onDeselectAll={onDeselectAll}
                    pageAvailable={selectionPageAvailable}
                    allAvailable={selectionAllAvailable}
                    busy={selectionBusy}
                  />
                  <Button
                    variant="contained"
                    disableElevation
                    size="small"
                    onClick={onOpenSelectionOps}
                    aria-label={zh('多选操作', 'Selection actions')}
                    className="topbar-selection-action"
                  >
                    {zh('操作', 'Actions')}
                  </Button>
                  <Button
                    variant="text"
                    size="small"
                    onClick={onClearSelection}
                    className="topbar-selection-action"
                  >
                    {zh('清空', 'Clear')}
                  </Button>
                </div>
                <span className="inline-flex items-center gap-1 whitespace-nowrap text-[11px] leading-[14px] text-slate-500 dark:text-ui-secondary">
                  <kbd className="rounded border border-slate-300 bg-slate-50 px-1 font-sans text-[10px] font-semibold leading-3 dark:border-ui-border dark:bg-ui-muted">
                    {/Mac/.test(navigator.platform) ? '⌘' : 'Ctrl'}
                  </kbd>
                  {isJavMode
                    ? zh('+ 点击封面可选中或取消', '+ click cover to toggle selection')
                    : zh('+ 点击卡片可选中或取消', '+ click card to toggle selection')}
                </span>
              </div>
            ) : null}
          </div>
        </div>
      </div>
    </header>
  )
}

function FavoriteGroupMenu({
  title,
  groups,
  selectedGroupId,
  loading,
  error,
  buildGroupUrl,
  onSelect,
  onOpenManager,
}) {
  const list = Array.isArray(groups) ? groups : []
  const selected = Number(selectedGroupId) || null

  return (
    <div
      role="dialog"
      aria-label={title || zh('女优收藏夹', 'Idol favorites')}
      className="absolute left-0 top-full z-50 mt-2.5 flex max-h-[70vh] w-[34rem] max-w-[calc(100vw-8rem)] flex-col overflow-visible rounded border border-gray-200 bg-white text-left shadow-xl dark:border-ui-border dark:bg-ui-surface"
    >
      <span
        className="absolute left-4 top-0 h-0 w-0 -translate-y-full border-x-[10px] border-b-[10px] border-x-transparent border-b-gray-200 dark:border-b-ui-border"
        aria-hidden="true"
      />
      <span
        className="absolute left-[17px] top-px h-0 w-0 -translate-y-full border-x-[9px] border-b-[9px] border-x-transparent border-b-white dark:border-b-ui-surface"
        aria-hidden="true"
      />
      <div className="flex items-center justify-between gap-2 border-b bg-white px-3 py-2 dark:bg-ui-surface">
        <div className="min-w-0">
          <div className="flex min-h-[21px] items-center gap-1 text-xs leading-4">
            <span className="font-semibold text-gray-700 dark:text-ui-secondary">
              {title || zh('女优收藏夹', 'Idol favorites')}
            </span>
            {selected ? (
              <button
                type="button"
                onClick={() => onSelect?.(null)}
                className="relative top-px shrink-0 rounded px-1.5 font-medium text-ui-primary hover:bg-blue-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ui-primary dark:text-blue-300 dark:hover:bg-ui-blue-hover"
              >
                {zh('取消筛选', 'Clear filter')}
              </button>
            ) : null}
          </div>
          <div className="truncate text-xs text-gray-500 dark:text-ui-faint">
            {loading
              ? zh('加载中…', 'Loading...')
              : zh(`${list.length} 个收藏夹`, `${list.length} favorites`)}
          </div>
        </div>
        <IconButton
          type="button"
          size="small"
          onClick={() => onOpenManager?.()}
          title={zh('管理收藏夹', 'Manage favorites')}
          aria-label={zh('管理收藏夹', 'Manage favorites')}
          sx={{ width: 30, height: 30 }}
        >
          <SettingsOutlinedIcon sx={{ fontSize: 18 }} />
        </IconButton>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto bg-white p-2 dark:bg-ui-surface">
        {error ? (
          <div className="mb-2 rounded border border-red-200 bg-red-50 px-2 py-1.5 text-xs text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
            {String(error)}
          </div>
        ) : null}
        <div className="grid grid-cols-[repeat(auto-fill,minmax(5.75rem,1fr))] gap-2">
          {list.map((group) => {
            const id = Number(group?.id)
            if (!Number.isFinite(id) || id <= 0) return null
            const count = Number(group?.count)
            return (
              <FavoriteGroupTile
                key={id}
                active={selected === id}
                href={buildGroupUrl?.(id)}
                group={group}
                label={group?.name || zh('未命名收藏夹', 'Untitled favorite group')}
                count={Number.isFinite(count) ? count : 0}
                onClick={() => onSelect?.(id)}
                onEdit={() => onOpenManager?.(group)}
              />
            )
          })}
        </div>
        {!loading && !error && list.length === 0 ? (
          <div className="px-3 py-4 text-center text-sm text-gray-500 dark:text-ui-faint">
            {zh('暂无收藏夹', 'No favorites')}
          </div>
        ) : null}
      </div>
    </div>
  )
}

function FavoriteGroupTile({ active, href, group = null, label, count, onClick, onEdit }) {
  return (
    <div
      className={`group relative block aspect-square overflow-hidden rounded-lg border focus:outline-none ${
        active
          ? 'border-blue-300 bg-blue-50 shadow-md dark:border-blue-500 dark:bg-ui-hover'
          : 'border-transparent bg-transparent'
      }`}
    >
      <a
        href={href || '#'}
        onClick={(event) => {
          if (isModifiedClick(event)) return
          event.preventDefault()
          onClick?.()
        }}
        className="relative block h-full focus:outline-none"
      >
        <span
          className="absolute left-2 top-1.5 h-3 w-10 rounded-t-md border border-b-0 border-blue-300 bg-gradient-to-b from-blue-200 to-blue-300 dark:border-blue-500 dark:bg-blue-500 dark:bg-none"
          aria-hidden="true"
        />
        <span
          className="absolute inset-x-1.5 bottom-1.5 top-3.5 rounded-md border border-blue-300 bg-gradient-to-br from-blue-100 via-blue-200 to-blue-300 shadow-[inset_0_1px_0_rgba(255,255,255,0.8),0_6px_10px_rgba(15,23,42,0.11)] dark:border-blue-500 dark:bg-blue-500 dark:bg-none dark:shadow-none"
          aria-hidden="true"
        />
        <span
          className="absolute inset-x-2 bottom-0.5 h-1.5 rounded-b-md bg-blue-300/45 dark:hidden"
          aria-hidden="true"
        />
        <span className="relative flex h-full px-2 pt-5">
          <span className="flex items-start gap-1">
            <FolderRoundedIcon
              sx={{ fontSize: 14 }}
              className="shrink-0 text-ui-primary-hover dark:text-blue-300"
            />
            <span className="min-w-0 flex-1 truncate text-[11px] font-semibold leading-4 text-blue-950 dark:text-ui-text">
              {label}
            </span>
          </span>
        </span>
      </a>
      {Number.isFinite(count) ? (
        <span className="absolute right-1.5 top-1.5 rounded-full border border-blue-200 bg-white/80 px-1.5 text-[10px] leading-4 text-ui-primary-hover shadow-sm dark:border-ui-blue-border dark:bg-ui-surface dark:text-blue-300">
          {count}
        </span>
      ) : null}
      {group ? (
        <button
          type="button"
          onClick={(event) => {
            event.preventDefault()
            event.stopPropagation()
            onEdit?.()
          }}
          className="absolute bottom-1.5 right-1.5 inline-flex h-5 w-5 items-center justify-center rounded border border-blue-200 bg-white/85 text-ui-primary-hover shadow-sm backdrop-blur-sm transition-colors hover:bg-blue-50 dark:border-ui-blue-border dark:bg-ui-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
          aria-label={zh(`编辑收藏夹 ${label}`, `Edit favorite ${label}`)}
        >
          <EditRoundedIcon sx={{ fontSize: 14 }} />
        </button>
      ) : null}
    </div>
  )
}
