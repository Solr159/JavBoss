import { useId, useState } from 'react'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined'
import SwapVertIcon from '@mui/icons-material/SwapVert'
import AppModal from '@/shared/ui/AppModal'
import ExternalLinkSettingsModal from '@/features/settings/components/ExternalLinkSettingsModal'
import VideoDisplaySettings from '@/features/settings/components/VideoDisplaySettings'
import { VIDEO_SORT_OPTIONS } from '@/constants/video'
import {
  IDOL_SORT_OPTIONS,
  JAV_SORT_OPTIONS,
  JAV_SORT_RULE_FILTERS,
  findSortOption,
  reverseSortValue,
  sortLabel,
  sortLabelParts,
} from '@/constants/jav'
import { zh } from '@/utils/i18n'

function SortText({ option, value }) {
  const parts = sortLabelParts(option, value, zh)

  return (
    <span className="truncate text-xs font-semibold sm:text-sm">
      <span>{parts.label}</span>
      <span className="font-normal text-gray-500 dark:text-ui-faint">{parts.separator}</span>
      <span className="font-normal text-gray-500 dark:text-ui-faint">{parts.direction}</span>
    </span>
  )
}

function SortOptionRow({ option, name, inputValue, onChange }) {
  const active = findSortOption([option], inputValue)
  const displayValue = active ? inputValue : option.defaultValue
  const id = `${name}-${option.base}`

  return (
    <div
      className={`flex items-center gap-2 rounded-lg border bg-white px-3 py-2 transition ${
        active
          ? 'border-blue-500 bg-blue-50/40 ring-1 ring-blue-100 dark:bg-ui-blue-surface dark:ring-ui-blue-border'
          : 'border-slate-200 hover:border-blue-300 dark:border-ui-border dark:bg-ui-surface dark:hover:border-blue-400'
      }`}
    >
      <label htmlFor={id} className="flex min-w-0 flex-1 cursor-pointer items-center gap-3">
        <input
          id={id}
          type="radio"
          name={name}
          value={displayValue}
          checked={Boolean(active)}
          onChange={() => onChange?.(displayValue)}
          className="h-4 w-4 accent-ui-primary"
        />
        <SortText option={option} value={displayValue} />
      </label>
      <button
        type="button"
        onClick={() => onChange?.(reverseSortValue([option], displayValue, option.defaultValue))}
        className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-slate-200 bg-white text-slate-500 transition hover:border-blue-300 hover:bg-blue-50 hover:text-ui-primary-hover dark:border-ui-border dark:bg-ui-surface dark:text-ui-faint dark:hover:border-blue-400 dark:hover:bg-ui-blue-hover dark:hover:text-blue-300"
        title={zh('反转排序', 'Reverse sort')}
        aria-label={zh(`反转${option.label[0]}排序`, `Reverse ${option.label[1]} sort`)}
      >
        <SwapVertIcon fontSize="inherit" />
      </button>
    </div>
  )
}

function SectionTitle({ children }) {
  return (
    <div className="mb-2 flex items-center gap-2 text-sm font-semibold text-slate-800 dark:text-ui-text">
      <span className="h-4 w-1 rounded-full bg-ui-primary" aria-hidden="true" />
      <span>{children}</span>
    </div>
  )
}

function SettingsSection({ title, children }) {
  return (
    <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm shadow-slate-100/70 dark:border-ui-border dark:bg-ui-surface dark:shadow-black/20">
      <SectionTitle>{title}</SectionTitle>
      {children}
    </section>
  )
}

function SettingsRow({ label, hint, children }) {
  return (
    <div className="flex min-h-11 items-center justify-between gap-4 py-1.5 text-sm text-slate-700 dark:text-ui-secondary">
      <span className="font-medium">
        {label}
        {hint && (
          <span className="mt-1 block text-xs font-normal leading-5 text-slate-500 dark:text-ui-faint">
            {hint}
          </span>
        )}
      </span>
      {children}
    </div>
  )
}

function SettingsSwitch({ label, checked, onChange }) {
  return (
    <button
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={Boolean(checked)}
      onClick={() => onChange?.(!checked)}
      className={`relative inline-flex h-6 w-11 shrink-0 rounded-full transition focus:outline-none ${
        checked ? 'bg-ui-primary' : 'bg-slate-200 dark:bg-ui-hover'
      }`}
    >
      <span
        className={`mt-1 h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${
          checked ? 'translate-x-6' : 'translate-x-1'
        }`}
      />
    </button>
  )
}

const javSortChoices = JAV_SORT_OPTIONS.flatMap((option) => [
  { value: option.ascValue, label: sortLabel(option, option.ascValue, zh) },
  { value: option.descValue, label: sortLabel(option, option.descValue, zh) },
])

function nextJavSortRuleID(prefix, rules) {
  const existing = new Set((rules || []).map((rule) => rule.id))
  const base = `${prefix}-${Date.now()}`
  let id = base
  let suffix = 2
  while (existing.has(id)) {
    id = `${base}-${suffix}`
    suffix += 1
  }
  return id
}

function javSortRuleDescription(rule) {
  const filters = (rule.active || [])
    .map((key) => JAV_SORT_RULE_FILTERS.find((item) => item.key === key))
    .filter(Boolean)
  const filterNames = filters.map((filter) => zh(filter.label[0], filter.label[1]))
  const sortName = javSortChoices.find((choice) => choice.value === rule.sort)?.label || rule.sort

  let effect
  if (filterNames.length === 0) {
    effect = zh(
      '还没选择筛选条件，所以这条规则暂时不会生效。',
      'No filter conditions have been selected, so this rule will not take effect yet.'
    )
  } else if (rule.mode === 'all' && filterNames.length > 1) {
    effect = zh(
      `当筛选条件完整包含 ${filterNames.join('、')} 时，作品会按“${sortName}”排列。`,
      `When the filters fully include ${filterNames.join(', ')}, items are sorted by “${sortName}”.`
    )
  } else if (rule.mode === 'any' && filterNames.length > 1) {
    effect = zh(
      `当筛选条件包含 ${filterNames.join('、')} 中的任意一个选项时，作品会按“${sortName}”排列。`,
      `When the filters include any one option from ${filterNames.join(', ')}, items are sorted by “${sortName}”.`
    )
  } else {
    effect = zh(
      `当筛选条件包含 ${filterNames[0]} 时，作品会按“${sortName}”排列。`,
      `When the filters include ${filterNames[0]}, items are sorted by “${sortName}”.`
    )
  }

  return rule.enabled
    ? effect
    : zh(`这条规则现在已停用。启用后，${effect}`, `This rule is disabled. When enabled, ${effect}`)
}

function JavSortRuleEditor({ rule, index, total, onChange, onMove, onRemove }) {
  const update = (changes) => onChange?.({ ...rule, ...changes })
  const toggleFilter = (key) => {
    const current = new Set(rule.active || [])
    if (current.has(key)) current.delete(key)
    else current.add(key)
    const active = JAV_SORT_RULE_FILTERS.map((item) => item.key).filter((item) => current.has(item))
    update({ active })
  }

  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 dark:border-ui-border dark:bg-ui-canvas/70">
      <div className="flex items-center gap-2">
        <span className="min-w-0 text-sm font-semibold text-slate-700 dark:text-ui-secondary">
          {zh(`规则 ${index + 1}`, `Rule ${index + 1}`)}
        </span>
        <span className="group relative">
          <button
            type="button"
            aria-label={zh(`查看规则 ${index + 1} 的当前效果`, `View rule ${index + 1} effect`)}
            className="inline-flex h-7 w-7 items-center justify-center text-amber-500 transition hover:text-amber-600 focus:outline-none dark:hover:text-amber-300"
          >
            <InfoOutlinedIcon sx={{ fontSize: 18 }} />
          </button>
          <span
            role="tooltip"
            className="pointer-events-none invisible absolute left-0 top-full z-30 mt-1 w-72 max-w-[calc(100vw-4rem)] rounded-lg bg-slate-800 px-3 py-2 text-xs font-normal leading-5 text-white opacity-0 shadow-lg transition group-focus-within:visible group-focus-within:opacity-100 group-hover:visible group-hover:opacity-100"
          >
            {javSortRuleDescription(rule)}
          </span>
        </span>
        <span className="ml-auto text-xs text-slate-500 dark:text-ui-faint">
          {zh('启用', 'Enable')}
        </span>
        <SettingsSwitch
          label={zh(`启用排序规则 ${index + 1}`, `Enable sort rule ${index + 1}`)}
          checked={rule.enabled}
          onChange={(enabled) => update({ enabled })}
        />
        <button
          type="button"
          disabled={index === 0}
          onClick={() => onMove?.(-1)}
          className="h-8 w-8 rounded-md border border-slate-200 bg-white text-slate-600 disabled:opacity-30 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary"
          aria-label={zh('上移规则', 'Move rule up')}
        >
          ↑
        </button>
        <button
          type="button"
          disabled={index >= total - 1}
          onClick={() => onMove?.(1)}
          className="h-8 w-8 rounded-md border border-slate-200 bg-white text-slate-600 disabled:opacity-30 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary"
          aria-label={zh('下移规则', 'Move rule down')}
        >
          ↓
        </button>
        <button
          type="button"
          onClick={onRemove}
          className="h-8 rounded-md border border-red-200 bg-white px-2 text-xs text-red-600 hover:bg-red-50 dark:border-red-800 dark:bg-ui-surface dark:text-red-300 dark:hover:bg-red-950"
        >
          {zh('删除', 'Delete')}
        </button>
      </div>

      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <label className="text-xs font-medium text-slate-600 dark:text-ui-secondary">
          {zh('匹配条件', 'Match condition')}
          <select
            value={rule.mode}
            onChange={(event) => update({ mode: event.target.value })}
            className="form-field mt-1 h-9 w-full rounded-lg border border-slate-200 bg-white px-2 text-sm"
          >
            <option value="all">
              {zh(
                '当筛选条件包含以下所有选中筛选时',
                'When filters include all selected filter types'
              )}
            </option>
            <option value="any">
              {zh(
                '当筛选条件包含以下任意选中筛选时',
                'When filters include any selected filter type'
              )}
            </option>
          </select>
        </label>
        <label className="text-xs font-medium text-slate-600 dark:text-ui-secondary">
          {zh('命中后排序', 'Sort when matched')}
          <select
            value={rule.sort}
            onChange={(event) => update({ sort: event.target.value })}
            className="form-field mt-1 h-9 w-full rounded-lg border border-slate-200 bg-white px-2 text-sm"
          >
            {javSortChoices.map((choice) => (
              <option key={choice.value} value={choice.value}>
                {choice.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="mt-3">
        <div className="flex flex-wrap gap-1.5">
          {JAV_SORT_RULE_FILTERS.map((filter) => {
            const checked = (rule.active || []).includes(filter.key)
            return (
              <label
                key={filter.key}
                className={`cursor-pointer rounded-full border px-2.5 py-1 text-xs transition ${
                  checked
                    ? 'border-blue-500 bg-blue-50 text-ui-primary-hover dark:bg-ui-blue-surface dark:text-blue-300'
                    : 'border-slate-200 bg-white text-slate-600 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary'
                }`}
              >
                <input
                  type="checkbox"
                  checked={checked}
                  onChange={() => toggleFilter(filter.key)}
                  className="sr-only"
                />
                {zh(filter.label[0], filter.label[1])}
              </label>
            )
          })}
        </div>
        {(rule.active || []).length === 0 ? (
          <p className="mt-1.5 text-xs text-amber-600 dark:text-amber-300">
            {zh('请选择至少一种筛选', 'Select at least one filter')}
          </p>
        ) : null}
      </div>
    </div>
  )
}

const controlClassName =
  'form-field h-9 w-32 rounded-lg border border-slate-200 bg-white px-3 text-sm text-slate-700 outline-none transition hover:border-slate-300 dark:hover:border-ui-faint focus:border-blue-500 focus:ring-2 focus:ring-blue-100'

function normalizeSettingsTab(tab) {
  return ['video', 'jav', 'idol', 'studio', 'series', 'tag'].includes(tab) ? tab : 'jav'
}

export default function DisplaySettingsModal({
  open,
  initialTab = 'jav',
  onClose,
  savingTabs = {},
  videoSettings,
  javPageSizeInput,
  onJavPageSizeChange,
  javGridColumnsInput,
  onJavGridColumnsChange,
  javCardPortraitInput = true,
  onJavCardPortraitChange,
  javTitleMaxRowsInput,
  onJavTitleMaxRowsChange,
  javIdolTagMaxRowsInput,
  onJavIdolTagMaxRowsChange,
  javTagMaxRowsInput,
  onJavTagMaxRowsChange,
  javHighSaturationTagsInput = true,
  onJavHighSaturationTagsChange,
  javHideStudioInput = false,
  onJavHideStudioChange,
  javHideSeriesInput = false,
  onJavHideSeriesChange,
  javHideIdolsInput = false,
  onJavHideIdolsChange,
  javHideTagsInput = false,
  onJavHideTagsChange,
  javFavoriteRatingShowFullInput = false,
  onJavFavoriteRatingShowFullChange,
  javWaterfallDefaultInput = false,
  onJavWaterfallDefaultChange,
  idolPageSizeInput,
  onIdolPageSizeChange,
  idolWaterfallDefaultInput = false,
  onIdolWaterfallDefaultChange,
  studioPageSizeInput,
  onStudioPageSizeChange,
  studioWaterfallDefaultInput = false,
  onStudioWaterfallDefaultChange,
  seriesPageSizeInput,
  onSeriesPageSizeChange,
  seriesWaterfallDefaultInput = false,
  onSeriesWaterfallDefaultChange,
  javSortInput,
  onJavSortChange,
  javSortRulesInput = [],
  onJavSortRulesChange,
  idolSortInput,
  onIdolSortChange,
  javIdolPreferChineseNameInput = false,
  onJavIdolPreferChineseNameChange,
  javTagShowSimplifiedInput = false,
  onJavTagShowSimplifiedChange,
  javWatchTimeIconMinutesInput = 30,
  onJavWatchTimeIconMinutesChange,
  onSave,
}) {
  const [activeTab, setActiveTab] = useState(() => normalizeSettingsTab(initialTab))
  const [externalLinksOpen, setExternalLinksOpen] = useState(false)
  const coverModeName = useId()
  const saving = Boolean(savingTabs[activeTab])

  if (!open) return null

  const tabs = [
    { key: 'video', label: zh('视频', 'Videos') },
    { key: 'jav', label: zh('JAV', 'JAV') },
    { key: 'idol', label: zh('女优', 'Idols') },
    { key: 'studio', label: zh('片商', 'Studios') },
    { key: 'series', label: zh('系列', 'Series') },
    { key: 'tag', label: zh('标签', 'Tags') },
  ]

  const resetActiveTab = () => {
    switch (activeTab) {
      case 'video':
        videoSettings.onPageSizeChange(25)
        videoSettings.onSortChange(VIDEO_SORT_OPTIONS[0].defaultValue)
        videoSettings.onHideJavChange(false)
        videoSettings.onWaterfallDefaultChange(false)
        videoSettings.onShowDirectoryBarChange(true)
        videoSettings.onWatchTimeIconMinutesChange(30)
        break
      case 'idol':
        onIdolPageSizeChange?.(24)
        onIdolWaterfallDefaultChange?.(false)
        onIdolSortChange?.(IDOL_SORT_OPTIONS[0]?.defaultValue || 'recent')
        onJavIdolPreferChineseNameChange?.(false)
        break
      case 'studio':
        onStudioPageSizeChange?.(25)
        onStudioWaterfallDefaultChange?.(false)
        break
      case 'series':
        onSeriesPageSizeChange?.(25)
        onSeriesWaterfallDefaultChange?.(false)
        break
      case 'tag':
        onJavTagShowSimplifiedChange?.(false)
        break
      default:
        onJavPageSizeChange?.(24)
        onJavWatchTimeIconMinutesChange?.(30)
        onJavWaterfallDefaultChange?.(false)
        onJavGridColumnsChange?.(0)
        onJavCardPortraitChange?.(true)
        onJavHighSaturationTagsChange?.(true)
        onJavTitleMaxRowsChange?.(2)
        onJavIdolTagMaxRowsChange?.(2)
        onJavTagMaxRowsChange?.(2)
        onJavHideStudioChange?.(false)
        onJavHideSeriesChange?.(false)
        onJavHideIdolsChange?.(false)
        onJavHideTagsChange?.(false)
        onJavFavoriteRatingShowFullChange?.(false)
        onJavSortChange?.(JAV_SORT_OPTIONS[0]?.defaultValue || 'recent')
        onJavSortRulesChange?.([])
        break
    }
  }

  return (
    <AppModal
      ariaLabelledby="display-settings-title"
      className="px-4 py-4"
      contentClassName="flex h-[860px] max-h-[94vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl bg-slate-50 dark:bg-ui-canvas shadow-2xl shadow-slate-900/20"
      onClose={onClose}
    >
      <header className="flex shrink-0 items-center justify-between px-5 pb-3 pt-5">
        <h2
          id="display-settings-title"
          className="text-xl font-bold tracking-tight text-slate-900 dark:text-ui-text"
        >
          {zh('显示设置', 'Display settings')}
        </h2>
        <button
          type="button"
          onClick={onClose}
          className="inline-flex h-8 w-8 items-center justify-center rounded-full text-slate-500 transition hover:bg-slate-200/70 hover:text-slate-800 focus:outline-none dark:text-ui-faint dark:hover:bg-ui-hover/70 dark:hover:text-ui-text"
          aria-label={zh('关闭设置', 'Close settings')}
        >
          <CloseRoundedIcon sx={{ fontSize: 22 }} />
        </button>
      </header>

      <div className="flex shrink-0 flex-wrap gap-2 px-5 pb-4" role="tablist">
        {tabs.map((tab) => {
          const active = activeTab === tab.key
          return (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setActiveTab(tab.key)}
              className={`rounded-full border px-4 py-1.5 text-sm font-medium transition focus:outline-none ${
                active
                  ? 'border-ui-primary bg-ui-primary text-white shadow-md shadow-blue-200 dark:border-ui-blue-border dark:bg-ui-blue-surface dark:text-blue-300 dark:shadow-none'
                  : 'border-slate-200 bg-white text-slate-600 hover:border-blue-200 hover:bg-blue-50 hover:text-ui-primary-hover dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary dark:hover:border-blue-400 dark:hover:bg-ui-blue-hover dark:hover:text-blue-300'
              }`}
            >
              {tab.label}
            </button>
          )
        })}
      </div>

      <div className="min-h-0 min-w-0 flex-1 overflow-y-auto px-5 pb-4">
        <fieldset
          disabled={saving}
          className="min-w-0 [&_:disabled]:cursor-default [&_button:disabled]:opacity-50 [&_input:disabled]:bg-slate-100 dark:[&_input:disabled]:bg-ui-muted [&_select:disabled]:bg-slate-100 dark:[&_select:disabled]:bg-ui-muted"
        >
          {activeTab === 'video' ? <VideoDisplaySettings {...videoSettings} /> : null}
          {activeTab === 'jav' ? (
            <div className="space-y-3">
              <SettingsSection title={zh('布局设置', 'Layout')}>
                <div className="divide-y divide-slate-100 px-1 dark:divide-ui-border">
                  <SettingsRow label={zh('每页 JAV 数量', 'JAVs per page')}>
                    <input
                      type="number"
                      min="1"
                      value={javPageSizeInput}
                      onChange={(e) => onJavPageSizeChange?.(e.target.value)}
                      className={controlClassName}
                    />
                  </SettingsRow>
                  <SettingsRow label={zh('每行 JAV 数量', 'JAVs per row')}>
                    <select
                      value={String(javGridColumnsInput ?? 0)}
                      onChange={(e) => onJavGridColumnsChange?.(e.target.value)}
                      className={controlClassName}
                    >
                      <option value="0">{zh('自适应', 'Auto')}</option>
                      {Array.from({ length: 12 }, (_, index) => index + 1).map((count) => (
                        <option key={count} value={String(count)}>
                          {count}
                        </option>
                      ))}
                    </select>
                  </SettingsRow>
                  <SettingsRow label={zh('默认开启瀑布流', 'Enable waterfall by default')}>
                    <SettingsSwitch
                      label={zh('默认开启瀑布流', 'Enable waterfall by default')}
                      checked={javWaterfallDefaultInput}
                      onChange={onJavWaterfallDefaultChange}
                    />
                  </SettingsRow>
                </div>
              </SettingsSection>

              <SettingsSection title={zh('卡片设置', 'Card settings')}>
                <div className="divide-y divide-slate-100 px-1 dark:divide-ui-border">
                  <SettingsRow label={zh('封面显示模式', 'Cover display mode')}>
                    <div
                      role="radiogroup"
                      aria-label={zh('封面显示模式', 'Cover display mode')}
                      className="flex shrink-0 items-center gap-4"
                    >
                      {[
                        { value: 'landscape', label: zh('横版', 'Landscape') },
                        { value: 'portrait', label: zh('竖版', 'Portrait') },
                      ].map((option) => (
                        <label
                          key={option.value}
                          className="flex min-h-8 cursor-pointer items-center gap-1.5"
                        >
                          <input
                            type="radio"
                            name={coverModeName}
                            value={option.value}
                            checked={javCardPortraitInput === (option.value === 'portrait')}
                            onChange={() => onJavCardPortraitChange?.(option.value === 'portrait')}
                            className="h-4 w-4 accent-ui-primary"
                          />
                          <span>{option.label}</span>
                        </label>
                      ))}
                    </div>
                  </SettingsRow>
                  <SettingsRow label={zh('外链跳转', 'External links')}>
                    <button
                      type="button"
                      aria-label={zh('配置外链跳转', 'Configure external links')}
                      aria-haspopup="dialog"
                      onClick={() => setExternalLinksOpen(true)}
                      className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-sm text-slate-600 hover:bg-slate-50 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary dark:hover:bg-ui-hover"
                    >
                      {zh('配置', 'Configure')}
                    </button>
                  </SettingsRow>
                  <SettingsRow label={zh('每个观看图标代表的分钟数', 'Minutes per watch icon')}>
                    <input
                      type="number"
                      min="1"
                      step="1"
                      aria-label={zh('每个观看图标代表的分钟数', 'Minutes per watch icon')}
                      value={javWatchTimeIconMinutesInput}
                      onChange={(event) => onJavWatchTimeIconMinutesChange?.(event.target.value)}
                      className={controlClassName}
                    />
                  </SettingsRow>
                  <SettingsRow label={zh('标题最多行数', 'Title max rows')}>
                    <select
                      value={String(javTitleMaxRowsInput ?? 2)}
                      onChange={(e) => onJavTitleMaxRowsChange?.(e.target.value)}
                      className={controlClassName}
                    >
                      <option value="0">{zh('完全展开', 'All')}</option>
                      {Array.from({ length: 12 }, (_, index) => index + 1).map((count) => (
                        <option key={count} value={String(count)}>
                          {count}
                        </option>
                      ))}
                    </select>
                  </SettingsRow>
                  <SettingsRow label={zh('演员最多行数', 'Actor max rows')}>
                    <select
                      aria-label={zh('演员最多行数', 'Actor max rows')}
                      value={javHideIdolsInput ? 'hidden' : String(javIdolTagMaxRowsInput ?? 0)}
                      onChange={(event) => {
                        const value = event.target.value
                        onJavHideIdolsChange?.(value === 'hidden')
                        if (value !== 'hidden') onJavIdolTagMaxRowsChange?.(value)
                      }}
                      className={controlClassName}
                    >
                      <option value="hidden">{zh('隐藏', 'Hide')}</option>
                      <option value="0">{zh('完全展开', 'All')}</option>
                      {Array.from({ length: 12 }, (_, index) => index + 1).map((count) => (
                        <option key={count} value={String(count)}>
                          {count}
                        </option>
                      ))}
                    </select>
                  </SettingsRow>
                  <SettingsRow label={zh('标签最多行数', 'Tag max rows')}>
                    <select
                      aria-label={zh('标签最多行数', 'Tag max rows')}
                      value={javHideTagsInput ? 'hidden' : String(javTagMaxRowsInput ?? 2)}
                      onChange={(event) => {
                        const value = event.target.value
                        onJavHideTagsChange?.(value === 'hidden')
                        if (value !== 'hidden') onJavTagMaxRowsChange?.(value)
                      }}
                      className={controlClassName}
                    >
                      <option value="hidden">{zh('隐藏', 'Hide')}</option>
                      <option value="0">{zh('完全展开', 'All')}</option>
                      {Array.from({ length: 12 }, (_, index) => index + 1).map((count) => (
                        <option key={count} value={String(count)}>
                          {count}
                        </option>
                      ))}
                    </select>
                  </SettingsRow>
                  <SettingsRow
                    label={zh(
                      '浅色模式下使用高饱和度标签',
                      'Use high-saturation tags in light mode'
                    )}
                  >
                    <SettingsSwitch
                      label={zh(
                        '浅色模式下使用高饱和度标签',
                        'Use high-saturation tags in light mode'
                      )}
                      checked={javHighSaturationTagsInput}
                      onChange={onJavHighSaturationTagsChange}
                    />
                  </SettingsRow>
                  <SettingsRow label={zh('显示片商', 'Show studio')}>
                    <SettingsSwitch
                      label={zh('显示片商', 'Show studio')}
                      checked={!javHideStudioInput}
                      onChange={(visible) => onJavHideStudioChange?.(!visible)}
                    />
                  </SettingsRow>
                  <SettingsRow label={zh('显示系列', 'Show series')}>
                    <SettingsSwitch
                      label={zh('显示系列', 'Show series')}
                      checked={!javHideSeriesInput}
                      onChange={(visible) => onJavHideSeriesChange?.(!visible)}
                    />
                  </SettingsRow>
                  {!javCardPortraitInput ? (
                    <SettingsRow
                      label={zh('展示完整喜爱度爱心', 'Show full favorite-rating hearts')}
                    >
                      <SettingsSwitch
                        label={zh('展示完整喜爱度爱心', 'Show full favorite-rating hearts')}
                        checked={javFavoriteRatingShowFullInput}
                        onChange={onJavFavoriteRatingShowFullChange}
                      />
                    </SettingsRow>
                  ) : null}
                </div>
              </SettingsSection>

              <SettingsSection title={zh('排序规则', 'Sort rules')}>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <p className="text-xs leading-5 text-slate-500 dark:text-ui-faint">
                    {zh(
                      '规则从上到下匹配，第一条命中的规则生效。',
                      'Rules match top to bottom; the first match wins.'
                    )}
                  </p>
                  <div className="flex gap-2">
                    <button
                      type="button"
                      disabled={(javSortRulesInput || []).length >= 50}
                      onClick={() =>
                        onJavSortRulesChange?.([
                          ...(javSortRulesInput || []),
                          {
                            id: nextJavSortRuleID('rule', javSortRulesInput),
                            enabled: true,
                            mode: 'any',
                            active: [],
                            sort: 'recent',
                          },
                        ])
                      }
                      className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:border-blue-300 disabled:cursor-default disabled:opacity-40 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary dark:hover:border-blue-400"
                    >
                      {zh('添加规则', 'Add rule')}
                    </button>
                  </div>
                </div>
                <div className="space-y-2">
                  {(javSortRulesInput || []).map((rule, index) => (
                    <JavSortRuleEditor
                      key={rule.id}
                      rule={rule}
                      index={index}
                      total={javSortRulesInput.length}
                      onChange={(nextRule) =>
                        onJavSortRulesChange?.(
                          javSortRulesInput.map((item, itemIndex) =>
                            itemIndex === index ? nextRule : item
                          )
                        )
                      }
                      onMove={(direction) => {
                        const target = index + direction
                        if (target < 0 || target >= javSortRulesInput.length) return
                        const next = [...javSortRulesInput]
                        ;[next[index], next[target]] = [next[target], next[index]]
                        onJavSortRulesChange?.(next)
                      }}
                      onRemove={() =>
                        onJavSortRulesChange?.(
                          javSortRulesInput.filter((_, itemIndex) => itemIndex !== index)
                        )
                      }
                    />
                  ))}
                  {(javSortRulesInput || []).length === 0 ? (
                    <div className="rounded-lg border border-dashed border-slate-300 px-3 py-5 text-center text-xs text-slate-500 dark:border-ui-border dark:text-ui-faint">
                      {zh('暂无排序规则', 'No sort rules')}
                    </div>
                  ) : null}
                </div>
                <div className="mt-4 border-t border-slate-200 pt-4 dark:border-ui-border">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div>
                      <div className="text-sm font-semibold text-slate-700 dark:text-ui-secondary">
                        {zh('默认排序（兜底）', 'Default sort (fallback)')}
                      </div>
                      <div className="mt-1 text-xs font-normal leading-5 text-slate-500 dark:text-ui-faint">
                        {zh('当所有规则都不满足时使用。', 'Used when none of the rules match.')}
                      </div>
                    </div>
                    <select
                      aria-label={zh('默认排序（兜底）', 'Default sort (fallback)')}
                      value={javSortInput}
                      onChange={(event) => onJavSortChange?.(event.target.value)}
                      className="form-field h-10 w-full rounded-lg border border-slate-200 bg-white px-3 text-sm font-normal text-slate-700 outline-none transition hover:border-slate-300 focus:border-blue-500 focus:ring-2 focus:ring-blue-100 dark:hover:border-ui-faint sm:w-64"
                    >
                      {javSortChoices.map((choice) => (
                        <option key={choice.value} value={choice.value}>
                          {choice.label}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
              </SettingsSection>
            </div>
          ) : null}

          {activeTab === 'idol' ? (
            <div className="space-y-3">
              <SettingsSection title={zh('布局设置', 'Layout')}>
                <div className="divide-y divide-slate-100 px-1 dark:divide-ui-border">
                  <SettingsRow label={zh('每页 女优 数量', 'Idols per page')}>
                    <input
                      type="number"
                      min="1"
                      value={idolPageSizeInput}
                      onChange={(e) => onIdolPageSizeChange?.(e.target.value)}
                      className={controlClassName}
                    />
                  </SettingsRow>
                  <SettingsRow label={zh('默认开启瀑布流', 'Enable waterfall by default')}>
                    <SettingsSwitch
                      label={zh('默认开启瀑布流', 'Enable waterfall by default')}
                      checked={idolWaterfallDefaultInput}
                      onChange={onIdolWaterfallDefaultChange}
                    />
                  </SettingsRow>
                </div>
              </SettingsSection>
              <SettingsSection title={zh('卡片设置', 'Card settings')}>
                <SettingsRow label={zh('优先显示中文名', 'Prefer Chinese name')}>
                  <SettingsSwitch
                    label={zh('优先显示中文名', 'Prefer Chinese name')}
                    checked={javIdolPreferChineseNameInput}
                    onChange={onJavIdolPreferChineseNameChange}
                  />
                </SettingsRow>
              </SettingsSection>
              <SettingsSection title={zh('默认排序', 'Default sort')}>
                <div className="space-y-2">
                  {IDOL_SORT_OPTIONS.map((option) => (
                    <SortOptionRow
                      key={option.base}
                      option={option}
                      name="idol-sort"
                      inputValue={idolSortInput}
                      onChange={onIdolSortChange}
                    />
                  ))}
                </div>
              </SettingsSection>
            </div>
          ) : null}

          {activeTab === 'studio' ? (
            <SettingsSection title={zh('布局设置', 'Layout')}>
              <div className="divide-y divide-slate-100 px-1 dark:divide-ui-border">
                <SettingsRow label={zh('每页 片商 数量', 'Studios per page')}>
                  <input
                    type="number"
                    min="1"
                    value={studioPageSizeInput}
                    onChange={(e) => onStudioPageSizeChange?.(e.target.value)}
                    className={controlClassName}
                  />
                </SettingsRow>
                <SettingsRow label={zh('默认开启瀑布流', 'Enable waterfall by default')}>
                  <SettingsSwitch
                    label={zh('默认开启瀑布流', 'Enable waterfall by default')}
                    checked={studioWaterfallDefaultInput}
                    onChange={onStudioWaterfallDefaultChange}
                  />
                </SettingsRow>
              </div>
            </SettingsSection>
          ) : null}

          {activeTab === 'series' ? (
            <SettingsSection title={zh('布局设置', 'Layout')}>
              <div className="divide-y divide-slate-100 px-1 dark:divide-ui-border">
                <SettingsRow label={zh('每页 系列 数量', 'Series per page')}>
                  <input
                    type="number"
                    min="1"
                    value={seriesPageSizeInput}
                    onChange={(e) => onSeriesPageSizeChange?.(e.target.value)}
                    className={controlClassName}
                  />
                </SettingsRow>
                <SettingsRow label={zh('默认开启瀑布流', 'Enable waterfall by default')}>
                  <SettingsSwitch
                    label={zh('默认开启瀑布流', 'Enable waterfall by default')}
                    checked={seriesWaterfallDefaultInput}
                    onChange={onSeriesWaterfallDefaultChange}
                  />
                </SettingsRow>
              </div>
            </SettingsSection>
          ) : null}

          {activeTab === 'tag' ? (
            <SettingsSection title={zh('标签设置', 'Tag settings')}>
              <SettingsRow label={zh('刮削标签显示语言', 'Scraped tag display language')}>
                <select
                  aria-label={zh('刮削标签显示语言', 'Scraped tag display language')}
                  value={javTagShowSimplifiedInput ? 'simplified' : 'traditional'}
                  onChange={(event) =>
                    onJavTagShowSimplifiedChange?.(event.target.value === 'simplified')
                  }
                  className={controlClassName}
                >
                  <option value="traditional">{zh('繁体中文', 'Traditional Chinese')}</option>
                  <option value="simplified">{zh('简体中文', 'Simplified Chinese')}</option>
                </select>
              </SettingsRow>
            </SettingsSection>
          ) : null}
        </fieldset>
      </div>

      <footer className="flex shrink-0 items-center justify-between gap-3 border-t border-slate-200 bg-white px-5 py-4 dark:border-ui-border dark:bg-ui-surface">
        <button
          type="button"
          onClick={resetActiveTab}
          disabled={saving}
          className="rounded-lg px-3 py-2 text-sm font-medium text-slate-500 transition hover:bg-slate-100 hover:text-slate-800 focus:outline-none disabled:opacity-50 dark:text-ui-faint dark:hover:bg-ui-hover dark:hover:text-ui-text"
        >
          {zh('恢复默认', 'Restore defaults')}
        </button>
        <button
          type="button"
          onClick={() => onSave?.(activeTab)}
          disabled={saving}
          className="min-w-24 rounded-lg bg-ui-primary px-5 py-2 text-sm font-medium text-white shadow-md shadow-blue-200 transition hover:bg-ui-primary-hover focus:outline-none disabled:opacity-50 dark:shadow-black/20"
        >
          {zh('保存', 'Save')}
        </button>
      </footer>
      <ExternalLinkSettingsModal
        open={externalLinksOpen}
        onClose={() => setExternalLinksOpen(false)}
      />
    </AppModal>
  )
}
