import { isJavEditDraft, javEditDraft } from '@/utils/javEdit'
import { getIdolDisplayName } from '@/utils/javIdol'
import { getJavTagDisplayName } from '@/utils/javTag'
import { zh } from '@/utils/i18n'
import { useRef } from 'react'
import { useCloseOnOutsidePointer } from '@/shared/hooks/useCloseOnOutsidePointer'
import CloseOutlinedIcon from '@mui/icons-material/CloseOutlined'

export function formatDateInputFromUnix(value) {
  const unix = Number(value)
  if (!Number.isFinite(unix) || unix <= 0) return ''
  return new Date(unix * 1000).toISOString().slice(0, 10)
}

export const JAV_EDIT_FETCH_LIMIT = 500

export async function fetchAllJavEditOptions(fetcher) {
  const all = []
  let offset = 0
  let total = null
  while (total == null || offset < total) {
    const resp = await fetcher({
      limit: JAV_EDIT_FETCH_LIMIT,
      offset,
      search: '',
    })
    const items = Array.isArray(resp?.items) ? resp.items : []
    all.push(...items)
    total = Number.isFinite(Number(resp?.total)) ? Number(resp.total) : all.length
    if (items.length === 0) break
    offset += items.length
  }
  return all
}

export function mergeOptionsById(options, selectedOptions) {
  const map = new Map()
  for (const option of [...(selectedOptions || []), ...(options || [])]) {
    if (isJavEditDraft(option?.id)) {
      map.set(option.id, option)
      continue
    }
    const id = Number(option?.id)
    if (Number.isFinite(id) && id > 0) {
      map.set(id, option)
    }
  }
  return Array.from(map.values())
}

export function filterOptionsByName(options, search, getSearchText = (option) => option?.name) {
  const q = String(search || '')
    .trim()
    .toLowerCase()
  if (!q) return options
  return (options || []).filter((option) =>
    String(getSearchText(option) || '')
      .toLowerCase()
      .includes(q)
  )
}

export function buildIdolSearchText(idol, preferChineseName) {
  const aliases = Array.isArray(idol?.aliases) ? idol.aliases : []
  return [
    getIdolDisplayName(idol, preferChineseName),
    idol?.name,
    idol?.roman_name,
    idol?.chinese_name,
    ...aliases,
  ]
    .filter(Boolean)
    .join(' ')
}

export function javEditIdolNames(idol, preferChineseName) {
  return [
    getIdolDisplayName(idol, preferChineseName),
    idol?.name,
    idol?.roman_name,
    idol?.chinese_name,
    ...(Array.isArray(idol?.aliases) ? idol.aliases : []),
  ]
}

export function javEditScrapedTagNames(tag, showSimplifiedTags) {
  return [
    tag?.original_name,
    tag?.name,
    tag?.simplified_name,
    getJavTagDisplayName(tag, showSimplifiedTags),
  ]
}

export function javEditWorkCountLabel(value) {
  const count = Math.max(0, Number(value) || 0)
  return zh(`${count} 部作品`, `${count} works`)
}

export function buildStudioSearchText(studio) {
  const aliases = Array.isArray(studio?.aliases) ? studio.aliases : []
  return [studio?.name, ...aliases].filter(Boolean).join(' ')
}

export function includeSelectedOptions(options, allOptions, selectedIds) {
  const selectedSet = new Set((selectedIds || []).map((id) => String(id)))
  if (selectedSet.size === 0) return options
  const map = new Map((options || []).map((option) => [String(option?.id), option]))
  for (const option of allOptions || []) {
    const id = String(option?.id)
    if (selectedSet.has(id) && !map.has(id)) {
      map.set(id, option)
    }
  }
  return Array.from(map.values())
}

export function optionById(options, id) {
  const key = String(id || '')
  if (!key) return null
  return (options || []).find((option) => String(option?.id) === key) || null
}

export function optionsByIds(options, ids) {
  const lookup = new Map((options || []).map((option) => [String(option?.id), option]))
  return (ids || []).map((id) => lookup.get(String(id))).filter(Boolean)
}

export function JavEditOptionStatus({ id }) {
  const draft = isJavEditDraft(id)
  return (
    <span
      className={`shrink-0 rounded px-1 py-0.5 text-[10px] font-medium leading-none ${
        draft
          ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200'
          : 'bg-gray-200 text-gray-600 dark:bg-ui-surface dark:text-ui-secondary'
      }`}
    >
      {draft ? zh('新增', 'New') : zh('已有', 'Existing')}
    </span>
  )
}

export function JavEditDropdown({
  label,
  selectedId,
  options,
  getOptionLabel = (option) => option?.name,
  search,
  onSearchChange,
  onSelect,
  onCreate,
  match,
  open,
  onOpenChange,
  emptyLabel,
  searchPlaceholder,
  disabled,
}) {
  const rootRef = useRef(null)
  const triggerRef = useRef(null)
  const selected = optionById(options, selectedId)
  const closePicker = () => {
    onSearchChange('')
    onOpenChange(false)
    triggerRef.current?.focus()
  }
  const handleEscape = (event) => {
    if (!open || event.key !== 'Escape' || event.nativeEvent.isComposing) return
    event.stopPropagation()
    event.preventDefault()
    closePicker()
  }
  const choose = (id) => {
    onSelect(String(id))
    closePicker()
  }
  const submitName = () => {
    if (disabled || !search.trim()) return
    const option = match || javEditDraft(search)
    if (!match) onCreate(option)
    choose(option.id)
  }
  useCloseOnOutsidePointer(open, rootRef, onOpenChange)

  return (
    <div ref={rootRef} role="group" aria-label={label} className="relative">
      <div className="block text-[13px] font-semibold text-black dark:text-ui-text">{label}</div>
      <button
        type="button"
        className="form-field mt-2 flex w-full items-center rounded-md border border-gray-300 bg-white px-3 py-2 text-left text-sm font-medium text-gray-900 outline-none hover:border-gray-400 focus:border-blue-500 focus:ring-2 focus:ring-blue-100 disabled:cursor-not-allowed disabled:bg-gray-50 disabled:text-gray-500 dark:hover:border-ui-faint"
        ref={triggerRef}
        onKeyDown={handleEscape}
        onClick={() => {
          if (!open) onSearchChange('')
          onOpenChange(!open)
        }}
        disabled={disabled}
        aria-haspopup="listbox"
        aria-expanded={open}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          {selected && selected.id !== 0 && <JavEditOptionStatus id={selected.id} />}
          <span className="truncate">{getOptionLabel(selected) || emptyLabel}</span>
        </span>
      </button>
      {open ? (
        <div className="jav-picker-panel absolute inset-x-0 z-20 mt-1 p-1.5">
          <input
            type="search"
            // eslint-disable-next-line jsx-a11y/no-autofocus -- The user explicitly opened this search field.
            autoFocus
            aria-label={searchPlaceholder}
            value={search}
            onChange={(event) => onSearchChange?.(event.target.value)}
            onKeyDown={(event) => {
              handleEscape(event)
              if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
              event.preventDefault()
              submitName()
            }}
            placeholder={searchPlaceholder}
            className="form-field mb-1.5 w-full rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
          />
          {search.trim() && !match && (
            <button
              type="button"
              disabled={disabled}
              onClick={submitName}
              onKeyDown={handleEscape}
              className="jav-picker-option mb-1 block truncate bg-blue-50 text-ui-primary-hover hover:bg-blue-100 dark:bg-ui-blue-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
            >
              {zh(`新建“${search.trim()}”`, `Create “${search.trim()}”`)}
            </button>
          )}
          <div
            className="jav-picker-list max-h-52"
            role="listbox"
            tabIndex={-1}
            onKeyDown={handleEscape}
          >
            <button
              type="button"
              className="jav-picker-option"
              aria-pressed={!selectedId}
              onClick={() => choose('')}
            >
              {emptyLabel}
            </button>
            {options.map((option) => {
              const active = String(option.id) === String(selectedId || '')
              return (
                <button
                  key={option.id}
                  type="button"
                  className="jav-picker-option"
                  onClick={() => choose(option.id)}
                  role="option"
                  aria-selected={active}
                >
                  {isJavEditDraft(option.id) && <JavEditOptionStatus id={option.id} />}
                  {getOptionLabel(option)}
                </button>
              )
            })}
            {options.length === 0 && !search.trim() ? (
              <div className="px-2 py-1.5 text-sm text-gray-500 dark:text-ui-faint">
                {zh('没有匹配结果', 'No matches')}
              </div>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  )
}

export function SelectedChip({ id, label, onRemove, disabled, compact = false }) {
  return (
    <span
      className={`inline-flex min-w-0 items-center rounded-full bg-gray-100 text-gray-800 dark:bg-ui-muted dark:text-ui-text ${
        compact ? 'gap-0.5 px-1.5 py-0.5 text-xs' : 'gap-1 px-2 py-1 text-sm'
      }`}
    >
      {id != null && <JavEditOptionStatus id={id} />}
      <span className="truncate">{label}</span>
      <button
        type="button"
        className={`inline-flex shrink-0 items-center justify-center rounded-full text-gray-500 hover:bg-gray-200 hover:text-gray-900 disabled:cursor-not-allowed disabled:opacity-50 dark:text-ui-faint dark:hover:bg-ui-hover dark:hover:text-ui-text ${
          compact ? 'h-3.5 w-3.5' : 'h-4 w-4'
        }`}
        onClick={onRemove}
        disabled={disabled}
        aria-label={zh(`移除 ${label}`, `Remove ${label}`)}
      >
        <CloseOutlinedIcon sx={{ fontSize: compact ? 11 : 13 }} />
      </button>
    </span>
  )
}

export function editableJavTitle(item) {
  return String(item?.title || '')
}
