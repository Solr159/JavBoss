import { useEffect, useId, useMemo, useState } from 'react'
import { Button, Popover } from '@mui/material'
import LocalOfferOutlinedIcon from '@mui/icons-material/LocalOfferOutlined'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import { useShallow } from 'zustand/react/shallow'
import { useStore } from '@/store'
import { directoryScopeKey, javQuery } from '@/query/listQueries'
import { fetchJavTagFilterOptions, fetchJavTagCategories } from '@/features/jav/api'
import TagBar from '@/features/tags/components/TagBar'
import {
  withDefaultTagCategory,
  groupTagsByCategory,
  JAV_TAG_CATEGORY_ENGLISH_LABELS,
} from '@/features/tags/tagCategories'
import { isUserJavTag } from '@/constants/jav'
import { configFlag } from '@/utils/config'
import { getJavTagDisplayName } from '@/utils/javTag'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

function TagPicker({ queryKey, scopeKey, showSimplified, onApply, onClose }) {
  const pins = useStore((state) => state.pinnedFilters['jav-list'])
  const pinnedTagIds = useMemo(
    () => Object.values(pins || {}).flatMap((pin) => pin.javTags || []),
    [pins]
  )
  const query = useMemo(() => JSON.parse(queryKey), [queryKey])
  const [selectedIds, setSelectedIds] = useState(query.tagIds)
  const [tags, setTags] = useState([])
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const [loadedSelection, setLoadedSelection] = useState(null)
  const updating = !error && (loading || loadedSelection !== selectedIds)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    Promise.all([
      fetchJavTagFilterOptions({ ...query, tagIds: selectedIds, signal: controller.signal }),
      fetchJavTagCategories({ signal: controller.signal }),
    ])
      .then(([items, tagCategories]) => {
        if (controller.signal.aborted) return
        // Retain the initial order so changing counts do not move click targets.
        setTags((current) => {
          const order = new Map(current.map((tag, index) => [tag.id, index]))
          return [...items].sort(
            (a, b) =>
              (order.get(a.id) ?? current.length) - (order.get(b.id) ?? current.length) ||
              b.count - a.count ||
              a.name.localeCompare(b.name) ||
              a.id - b.id
          )
        })
        setCategories(tagCategories)
        setLoadedSelection(selectedIds)
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => controller.abort()
  }, [query, scopeKey, retry, selectedIds])

  const visibleTags = useMemo(
    () => tags.map((tag) => ({ ...tag, name: getJavTagDisplayName(tag, showSimplified) })),
    [tags, showSimplified]
  )

  const categoryGroups = useMemo(
    () => groupTagsByCategory(visibleTags, withDefaultTagCategory(categories)),
    [visibleTags, categories]
  )

  return (
    <search>
      <form
        aria-label={zh('标签筛选', 'Tag filter')}
        className="flex max-h-[80dvh] w-[60rem] max-w-[calc(100vw-2rem)] flex-col text-sm"
        onSubmit={(event) => {
          event.preventDefault()
          if (updating || error) return
          onApply(selectedIds)
          onClose()
        }}
      >
        <div className="flex flex-wrap items-center gap-3 border-b border-gray-200 px-4 py-3 text-xs text-slate-600 dark:border-ui-border dark:text-ui-secondary">
          <span className="inline-flex items-center gap-1.5">
            <span
              aria-hidden="true"
              className="h-2.5 w-2.5 rounded-full border border-emerald-200 bg-emerald-100 dark:border-emerald-300 dark:bg-emerald-300"
            />
            {zh('自定义标签', 'Custom tags')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span
              aria-hidden="true"
              className="h-2.5 w-2.5 rounded-full border border-orange-200 bg-orange-100 dark:border-orange-300 dark:bg-orange-300"
            />
            {zh('刮削标签', 'Scraped tags')}
          </span>
        </div>
        <div
          className="jav-tag-filter-list min-h-0 flex-1 overflow-y-auto overscroll-contain p-4"
          aria-busy={updating}
        >
          {error ? (
            <div className="p-3">
              <p role="alert" className="text-red-600">
                {error}
              </p>
              <Button type="button" onClick={() => setRetry((value) => value + 1)}>
                {zh('重试', 'Retry')}
              </Button>
            </div>
          ) : null}
          {tags.length > 0 ? (
            <div className="space-y-5">
              {categoryGroups.map((group) => (
                <fieldset key={group.category} className="min-w-0">
                  <legend className="mb-2 text-sm font-semibold text-slate-800 dark:text-ui-text">
                    {group.category
                      ? zh(
                          group.category,
                          JAV_TAG_CATEGORY_ENGLISH_LABELS[group.category] || group.category
                        )
                      : zh('默认分类', 'Default')}
                  </legend>
                  <TagBar
                    tags={group.tags}
                    multiSelect
                    selectedIds={selectedIds}
                    variant="neumorphic"
                    isTagDisabled={(tag) =>
                      pinnedTagIds.includes(tag.id) ||
                      (!selectedIds.includes(tag.id) &&
                        (updating || Boolean(error) || Number(tag.count) <= 0))
                    }
                    tagClassName={(tag) =>
                      isUserJavTag(tag) ? 'skeuo-tag--user' : 'skeuo-tag--scraped'
                    }
                    onSelect={(id) =>
                      setSelectedIds((ids) =>
                        ids.includes(id) ? ids.filter((value) => value !== id) : [...ids, id]
                      )
                    }
                  />
                </fieldset>
              ))}
            </div>
          ) : !error ? (
            <p role="status" className="p-3 text-gray-500">
              {updating ? zh('加载中…', 'Loading…') : zh('暂无标签', 'No tags')}
            </p>
          ) : null}
        </div>
        <div className="flex items-center justify-between gap-2 border-t border-gray-200 p-3 dark:border-ui-border">
          <Button type="button" size="small" onClick={() => setSelectedIds(pinnedTagIds)}>
            {zh('清空选择', 'Clear selection')}
          </Button>
          <span role="status" className="text-xs text-gray-500 dark:text-ui-faint">
            {updating && tags.length > 0 ? zh('更新数量中…', 'Updating counts…') : ''}
          </span>
          <Button
            type="submit"
            variant="contained"
            size="small"
            disabled={updating || Boolean(error)}
          >
            {zh('查找', 'Search')}
            {selectedIds.length ? ` (${selectedIds.length})` : ''}
          </Button>
        </div>
      </form>
    </search>
  )
}

export default function JavTagFilter({ onApply }) {
  const { queryKey, scopeKey, showSimplified } = useStore(
    useShallow((state) => ({
      queryKey: JSON.stringify(javQuery(state)),
      scopeKey: directoryScopeKey(state),
      showSimplified: configFlag(state.config?.jav_tag_show_simplified),
    }))
  )
  const [anchorEl, setAnchorEl] = useState(null)
  const id = useId()
  const selectedCount = JSON.parse(queryKey).tagIds.length
  const close = () => setAnchorEl(null)

  return (
    <>
      <button
        type="button"
        className={`filter-action-button ${selectedCount ? 'filter-action-button--active' : ''}`}
        aria-label={zh('标签', 'Tags')}
        title={zh('标签', 'Tags')}
        aria-haspopup="dialog"
        aria-expanded={Boolean(anchorEl)}
        aria-controls={anchorEl ? id : undefined}
        onClick={(event) => setAnchorEl(event.currentTarget)}
      >
        <LocalOfferOutlinedIcon fontSize="small" />
        {selectedCount ? <span>{selectedCount}</span> : null}
        <ExpandMoreRoundedIcon fontSize="small" />
      </button>
      <Popover
        disableScrollLock
        open={Boolean(anchorEl)}
        anchorEl={anchorEl}
        onClose={close}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        transformOrigin={{ vertical: 'top', horizontal: 120 }}
        slotProps={{
          paper: {
            id,
            role: 'dialog',
            'aria-label': zh('标签筛选', 'Tag filter'),
            sx: {
              mt: 1.5,
              overflow: 'visible',
              border: '1px solid',
              borderColor: 'divider',
              '&::before': {
                content: '""',
                position: 'absolute',
                top: 0,
                left: 144,
                width: 12,
                height: 12,
                bgcolor: 'background.paper',
                borderTop: '1px solid',
                borderLeft: '1px solid',
                borderColor: 'divider',
                transform: 'translateY(-50%) rotate(45deg)',
                pointerEvents: 'none',
              },
            },
          },
        }}
      >
        {anchorEl ? (
          <TagPicker
            key={queryKey}
            queryKey={queryKey}
            scopeKey={scopeKey}
            showSimplified={showSimplified}
            onApply={onApply}
            onClose={close}
          />
        ) : null}
      </Popover>
    </>
  )
}
