import BrowserScrapePanel from '@/features/jav/components/BrowserScrapePanel'
import Tooltip from '@/shared/ui/Tooltip'
import { useEffect, useState } from 'react'
import CloseOutlinedIcon from '@mui/icons-material/CloseOutlined'
import SearchIcon from '@mui/icons-material/Search'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

const SKIP_OVERRIDE = ':skip'
const MANUAL_OVERRIDE_PREFIX = ':manual:'
const AUTO_SOURCE_FILENAME = 'filename'
const AUTO_SOURCE_CODE = 'code'
const CODE_PATTERN = /^[A-Z0-9_-]+$/
const CODE_INPUT_PATTERN = '[A-Z0-9_\\-]+'
const emptyManualInfo = {
  code: '',
  title: '',
  studio: '',
  series: '',
  release_date: '',
  duration_min: '',
  tags_text: '',
  actors_text: '',
  cover_url: '',
  is_uncensored: '',
}

function initialState(video) {
  const override = String(video?.jav_scrape_override || '').trim()
  if (override === SKIP_OVERRIDE) {
    return { mode: 'skip', code: '', autoSource: AUTO_SOURCE_FILENAME }
  }
  if (override.toLowerCase().startsWith(MANUAL_OVERRIDE_PREFIX)) {
    return {
      mode: 'manual',
      code: override.slice(MANUAL_OVERRIDE_PREFIX.length).trim(),
      autoSource: AUTO_SOURCE_FILENAME,
    }
  }
  if (override) {
    return { mode: 'auto', code: override, autoSource: AUTO_SOURCE_CODE }
  }
  return { mode: 'auto', code: '', autoSource: AUTO_SOURCE_FILENAME }
}

function listToText(values) {
  if (!Array.isArray(values)) return ''
  return values
    .map((item) => String(item?.name || item || '').trim())
    .filter(Boolean)
    .join('\n')
}

function textToList(value) {
  const seen = new Set()
  return String(value || '')
    .split(/[\n,，;；]+/)
    .map((item) => item.trim())
    .filter((item) => {
      if (!item || seen.has(item)) return false
      seen.add(item)
      return true
    })
}

function ManualListEditor({
  values,
  input,
  onInputChange,
  onAdd,
  onRemove,
  disabled,
  placeholder,
}) {
  return (
    <div
      aria-disabled={disabled}
      className={`form-field-group min-h-24 rounded border px-2 py-2 focus-within:border-blue-500 focus-within:ring-1 focus-within:ring-blue-500 ${
        disabled ? 'bg-gray-50' : 'bg-white'
      }`}
    >
      <div className="flex flex-wrap items-center gap-2">
        {values.map((value) => (
          <span
            key={value}
            className="inline-flex min-w-0 items-center gap-1 rounded-full bg-gray-100 px-2 py-1 text-sm text-gray-800 dark:bg-ui-muted dark:text-ui-text"
          >
            <span className="max-w-48 truncate">{value}</span>
            <button
              type="button"
              className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-gray-500 hover:bg-gray-200 hover:text-gray-900 disabled:cursor-not-allowed disabled:opacity-50 dark:text-ui-faint dark:hover:bg-ui-hover dark:hover:text-ui-text"
              onClick={() => onRemove(value)}
              disabled={disabled}
              aria-label={zh(`移除 ${value}`, `Remove ${value}`)}
            >
              <CloseOutlinedIcon sx={{ fontSize: 13 }} />
            </button>
          </span>
        ))}
        <input
          type="text"
          value={input}
          onChange={(event) => onInputChange(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
            event.preventDefault()
            onAdd()
          }}
          disabled={disabled}
          placeholder={values.length === 0 ? placeholder : ''}
          className="form-field-input min-w-40 flex-1 bg-transparent px-1 py-1 text-sm outline-none disabled:cursor-not-allowed"
        />
      </div>
    </div>
  )
}

function initialManualInfo(video) {
  const state = initialState(video)
  const code = String(state.code || '')
    .trim()
    .toUpperCase()
  return {
    ...emptyManualInfo,
    code,
  }
}

function manualPayload(info) {
  const duration = String(info.duration_min || '').trim()
  const isUncensored = String(info.is_uncensored || '')
  const payload = {
    code: String(info.code || '')
      .trim()
      .toUpperCase(),
    title: String(info.title || '').trim(),
    studio: String(info.studio || '').trim(),
    series: String(info.series || '').trim(),
    release_date: String(info.release_date || '').trim(),
    duration_min: duration === '' ? null : Number.parseInt(duration, 10),
    tags: textToList(info.tags_text),
    actors: textToList(info.actors_text),
    cover_url: String(info.cover_url || '').trim(),
  }
  if (isUncensored === 'true') payload.is_uncensored = true
  if (isUncensored === 'false') payload.is_uncensored = false
  return payload
}

export default function VideoScrapeSettingsModal({
  open,
  video,
  saving = false,
  onClose,
  onSave,
  onFetchPossibleCodes,
  onManualScrape,
  onLinkExistingJav,
}) {
  const [mode, setMode] = useState('auto')
  const [autoSource, setAutoSource] = useState(AUTO_SOURCE_FILENAME)
  const [code, setCode] = useState('')
  const [manualInfo, setManualInfo] = useState(emptyManualInfo)
  const [manualCensorError, setManualCensorError] = useState(false)
  const [tagInput, setTagInput] = useState('')
  const [actorInput, setActorInput] = useState('')
  const [linkLoading, setLinkLoading] = useState(false)
  const [linkError, setLinkError] = useState('')
  const [possibleCodesOpen, setPossibleCodesOpen] = useState(false)
  const [possibleCodesLoading, setPossibleCodesLoading] = useState(false)
  const [possibleCodesError, setPossibleCodesError] = useState('')
  const [possibleCodesResult, setPossibleCodesResult] = useState(null)
  useEffect(() => {
    if (!open) return
    const next = initialState(video)
    setMode(next.mode)
    setAutoSource(next.autoSource)
    setCode(next.code)
    setManualInfo(initialManualInfo(video))
    setManualCensorError(false)
    setTagInput('')
    setActorInput('')
    setLinkLoading(false)
    setLinkError('')
    setPossibleCodesOpen(false)
    setPossibleCodesLoading(false)
    setPossibleCodesError('')
    setPossibleCodesResult(null)
  }, [open, video])

  if (!open) return null

  const displayName = String(video?.filename || video?.path || `#${video?.id || ''}`).trim()
  const rawCode = code.toUpperCase()
  const normalizedCode = rawCode.trim()
  const codeInvalid =
    rawCode.length > 0 && (rawCode !== normalizedCode || !CODE_PATTERN.test(rawCode))
  const codeValid = normalizedCode.length > 0 && !codeInvalid
  const manualTitleValid = String(manualInfo.title || '').trim().length > 0
  const manualReleaseDate = String(manualInfo.release_date || '').trim()
  const manualReleaseDateValid = /^\d{4}-\d{2}-\d{2}$/.test(manualReleaseDate)
  const manualDuration = String(manualInfo.duration_min || '').trim()
  const manualDurationValid =
    /^\d+$/.test(manualDuration) &&
    Number.isFinite(Number.parseInt(manualDuration, 10)) &&
    Number.parseInt(manualDuration, 10) >= 0
  const manualCensorStateValid = ['true', 'false'].includes(manualInfo.is_uncensored)
  const manualRequiredFieldsValid =
    manualTitleValid && manualReleaseDateValid && manualDurationValid && manualCensorStateValid
  const manualTags = textToList(manualInfo.tags_text)
  const manualActors = textToList(manualInfo.actors_text)
  const canSave =
    !saving &&
    !linkLoading &&
    (mode === 'skip' ||
      (mode === 'auto' && autoSource === AUTO_SOURCE_FILENAME) ||
      (codeValid && (mode !== 'manual' || manualRequiredFieldsValid)))

  const updateManual = (patch) => setManualInfo((current) => ({ ...current, ...patch }))

  const updateCode = (value) => {
    const nextCode = value.toUpperCase()
    setCode(nextCode)
    setManualInfo((current) => ({ ...current, code: nextCode }))
    if (linkError) setLinkError('')
  }

  const testPossibleCodes = async () => {
    if (possibleCodesLoading || saving) return
    setPossibleCodesOpen(true)
    setPossibleCodesLoading(true)
    setPossibleCodesError('')
    setPossibleCodesResult(null)
    try {
      const data = await onFetchPossibleCodes?.()
      setPossibleCodesResult(data || {})
    } catch (err) {
      setPossibleCodesError(getErrorMessage(err))
    } finally {
      setPossibleCodesLoading(false)
    }
  }

  const linkExistingJav = async () => {
    if (!codeValid || saving || linkLoading || !onLinkExistingJav) return
    setLinkLoading(true)
    setLinkError('')
    try {
      await onLinkExistingJav(normalizedCode)
    } catch (err) {
      setLinkError(getErrorMessage(err))
    } finally {
      setLinkLoading(false)
    }
  }

  const addManualListValues = (field, value, clearInput) => {
    const additions = textToList(value)
    if (additions.length === 0) return
    setManualInfo((current) => ({
      ...current,
      [field]: listToText([...textToList(current[field]), ...additions]),
    }))
    clearInput('')
  }

  const removeManualListValue = (field, value) => {
    setManualInfo((current) => ({
      ...current,
      [field]: listToText(textToList(current[field]).filter((item) => item !== value)),
    }))
  }

  const submit = () => {
    if (mode === 'manual' && !manualCensorStateValid) {
      setManualCensorError(true)
      return
    }
    if (!canSave) return
    setManualCensorError(false)
    if (mode === 'manual') {
      onManualScrape?.(
        manualPayload({
          ...manualInfo,
          code: normalizedCode,
          tags_text: listToText([...manualTags, ...textToList(tagInput)]),
          actors_text: listToText([...manualActors, ...textToList(actorInput)]),
        })
      )
      return
    }
    onSave?.({
      mode: mode === 'auto' && autoSource === AUTO_SOURCE_CODE ? 'code' : mode,
      code: normalizedCode,
    })
  }

  return (
    <AppModal
      ariaLabel={zh('刮削设置', 'Scrape Settings')}
      className="px-4"
      closeDisabled={saving}
      contentClassName="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-lg bg-white dark:bg-ui-surface shadow-xl"
      onClose={onClose}
    >
      <div className="shrink-0 p-3 pb-0">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 className="min-w-0 truncate text-base font-semibold">
            {zh('刮削设置', 'Scrape Settings')}
          </h2>
          <button
            type="button"
            onClick={onClose}
            disabled={saving}
            className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 disabled:opacity-50 dark:text-ui-faint dark:hover:bg-ui-hover"
            aria-label={zh('关闭设置', 'Close settings')}
          >
            ✕
          </button>
        </div>
        {displayName ? (
          <div
            className="mb-3 truncate text-xs text-gray-500 dark:text-ui-faint"
            title={displayName}
          >
            {displayName}
          </div>
        ) : null}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3">
        <div className="space-y-2">
          <section
            className={`overflow-hidden rounded-lg border ${
              mode === 'auto'
                ? 'border-blue-500 bg-blue-50/30 dark:bg-ui-blue-surface'
                : 'border-gray-200 dark:border-ui-border'
            }`}
          >
            <label className="flex cursor-pointer items-center gap-2 px-3 py-2.5 text-sm font-semibold text-gray-800 dark:text-ui-text">
              <input
                type="radio"
                className="accent-ui-primary"
                name="video-scrape-mode"
                value="auto"
                checked={mode === 'auto'}
                onChange={() => setMode('auto')}
                disabled={saving}
              />
              <span className="shrink-0">{zh('自动刮削', 'Automatic Scrape')}</span>
              <span className="min-w-0 text-xs font-normal text-gray-500 dark:text-ui-faint">
                {zh(
                  '根据文件名或指定番号在扫描过程中自动获取影片信息',
                  'Automatically fetch metadata during scans by filename or a specified code'
                )}
              </span>
            </label>
            {mode === 'auto' ? (
              <div className="space-y-2 border-t border-blue-100 px-3 py-3 dark:border-ui-border dark:bg-ui-canvas">
                <div className="flex items-center gap-2 rounded border border-gray-200 bg-white px-3 py-2 text-sm text-gray-700 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary">
                  <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 font-medium">
                    <input
                      type="radio"
                      className="accent-ui-primary"
                      name="video-auto-scrape-source"
                      value={AUTO_SOURCE_FILENAME}
                      checked={autoSource === AUTO_SOURCE_FILENAME}
                      onChange={() => setAutoSource(AUTO_SOURCE_FILENAME)}
                      disabled={saving}
                    />
                    <span>{zh('根据文件名', 'By filename')}</span>
                  </label>
                  <button
                    type="button"
                    onClick={testPossibleCodes}
                    disabled={saving || possibleCodesLoading}
                    className="inline-flex shrink-0 items-center gap-1 rounded border px-2 py-1 text-xs font-medium text-gray-700 hover:bg-gray-50 disabled:opacity-50 dark:text-ui-secondary dark:hover:bg-ui-hover"
                    title={zh('提取番号测试', 'Test code extraction')}
                  >
                    <SearchIcon fontSize="inherit" />
                    <span>
                      {possibleCodesLoading
                        ? zh('提取中…', 'Extracting...')
                        : zh('提取番号测试', 'Test')}
                    </span>
                  </button>
                </div>
                <div className="rounded border border-gray-200 bg-white px-3 py-2 text-sm text-gray-700 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary">
                  <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                    <label className="flex flex-1 cursor-pointer items-center gap-2 font-medium">
                      <input
                        type="radio"
                        className="accent-ui-primary"
                        name="video-auto-scrape-source"
                        value={AUTO_SOURCE_CODE}
                        checked={autoSource === AUTO_SOURCE_CODE}
                        onChange={() => setAutoSource(AUTO_SOURCE_CODE)}
                        disabled={saving}
                      />
                      <span>{zh('指定番号', 'Specified code')}</span>
                    </label>
                    <input
                      type="text"
                      value={code}
                      onFocus={() => setAutoSource(AUTO_SOURCE_CODE)}
                      onChange={(event) => updateCode(event.target.value)}
                      disabled={saving || autoSource !== AUTO_SOURCE_CODE}
                      placeholder="IPX-001"
                      pattern={CODE_INPUT_PATTERN}
                      aria-label={zh('指定番号', 'Specified code')}
                      aria-invalid={autoSource === AUTO_SOURCE_CODE && codeInvalid}
                      className={`form-field w-full rounded border px-3 py-1.5 text-sm uppercase focus:outline-none focus:ring-1 disabled:bg-gray-50 sm:w-44 ${
                        autoSource === AUTO_SOURCE_CODE && codeInvalid
                          ? 'border-red-500 focus:border-red-500 focus:ring-red-500'
                          : 'focus:border-blue-500 focus:ring-blue-500'
                      }`}
                    />
                  </div>
                  {autoSource === AUTO_SOURCE_CODE && codeInvalid ? (
                    <div className="mt-2 text-xs text-red-600 dark:text-red-300">
                      {zh(
                        '番号只能包含大写字母、数字、_、-',
                        'Code can only contain uppercase letters, numbers, _, and -'
                      )}
                    </div>
                  ) : null}
                </div>
              </div>
            ) : null}
          </section>

          <section
            className={`overflow-hidden rounded-lg border ${
              mode === 'manual'
                ? 'border-blue-500 bg-blue-50/30 dark:bg-ui-blue-surface'
                : 'border-gray-200 dark:border-ui-border'
            }`}
          >
            <label className="flex cursor-pointer items-center gap-2 px-3 py-2.5 text-sm font-semibold text-gray-800 dark:text-ui-text">
              <input
                type="radio"
                className="accent-ui-primary"
                name="video-scrape-mode"
                value="manual"
                checked={mode === 'manual'}
                onChange={() => setMode('manual')}
                disabled={saving}
              />
              <span className="shrink-0">{zh('手动刮削', 'Manual Scrape')}</span>
              <span className="min-w-0 text-xs font-normal text-gray-500 dark:text-ui-faint">
                {zh(
                  '自行编辑影片信息，可使用浏览器扩展辅助回填。',
                  'Edit metadata manually; you can use the browser extension to fill it.'
                )}
              </span>
            </label>
            {mode === 'manual' ? (
              <div className="grid gap-3 border-t border-blue-100 px-3 py-3 dark:border-ui-border dark:bg-ui-canvas md:grid-cols-2">
                <div className="md:col-span-2">
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('番号', 'Code')}
                  </label>
                  <input
                    type="text"
                    value={code}
                    onChange={(event) => updateCode(event.target.value)}
                    disabled={saving}
                    placeholder="IPX-001"
                    pattern={CODE_INPUT_PATTERN}
                    aria-invalid={codeInvalid}
                    className={`form-field w-full rounded border px-3 py-1.5 text-sm uppercase focus:outline-none focus:ring-1 disabled:bg-gray-50 ${
                      codeInvalid
                        ? 'border-red-500 focus:border-red-500 focus:ring-red-500'
                        : 'focus:border-blue-500 focus:ring-blue-500'
                    }`}
                  />
                  <div className="mt-2">
                    <Tooltip
                      arrow
                      title={zh(
                        '如果该番号在 JAV 库中已存在，可直接关联，无需手动填入信息。',
                        'If this code already exists in the JAV library, link it directly without entering metadata manually.'
                      )}
                    >
                      <span className="inline-flex">
                        <button
                          type="button"
                          onClick={() => void linkExistingJav()}
                          disabled={!codeValid || saving || linkLoading || !onLinkExistingJav}
                          className="rounded border border-blue-300 bg-white px-3 py-1 text-xs font-medium text-ui-primary-hover hover:border-blue-500 hover:bg-blue-50 disabled:opacity-50 dark:border-ui-border dark:bg-ui-surface dark:text-blue-300 dark:hover:border-blue-500 dark:hover:bg-ui-blue-hover"
                        >
                          {linkLoading
                            ? zh('关联中…', 'Linking...')
                            : zh('直接关联已有番号', 'Link existing JAV directly')}
                        </button>
                      </span>
                    </Tooltip>
                  </div>
                  {linkError ? (
                    <div role="alert" className="mt-1 text-xs text-red-600 dark:text-red-300">
                      {linkError}
                    </div>
                  ) : null}
                  {codeInvalid ? (
                    <div className="mt-1 text-xs text-red-600 dark:text-red-300">
                      {zh(
                        '番号只能包含大写字母、数字、_、-',
                        'Code can only contain uppercase letters, numbers, _, and -'
                      )}
                    </div>
                  ) : null}
                  <BrowserScrapePanel
                    key={video?.id}
                    code={code}
                    disabled={saving}
                    onFill={({ actors, tags, ...info }) => {
                      setCode(info.code)
                      setManualInfo({
                        ...info,
                        actors_text: listToText(actors),
                        tags_text: listToText(tags),
                      })
                      setManualCensorError(false)
                      setTagInput('')
                      setActorInput('')
                    }}
                  />
                </div>
                <div className="md:col-span-2">
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('标题 *', 'Title *')}
                  </label>
                  <input
                    type="text"
                    value={manualInfo.title}
                    onChange={(event) => updateManual({ title: event.target.value })}
                    disabled={saving}
                    required
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('片商', 'Studio')}
                  </label>
                  <input
                    type="text"
                    value={manualInfo.studio}
                    onChange={(event) => updateManual({ studio: event.target.value })}
                    disabled={saving}
                    placeholder={zh('优先填写英文名称', 'English name preferred')}
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('系列', 'Series')}
                  </label>
                  <input
                    type="text"
                    value={manualInfo.series}
                    onChange={(event) => updateManual({ series: event.target.value })}
                    disabled={saving}
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('发行日期 *', 'Release Date *')}
                  </label>
                  <input
                    type="date"
                    value={manualInfo.release_date}
                    onChange={(event) => updateManual({ release_date: event.target.value })}
                    disabled={saving}
                    required
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('时长（分钟）*', 'Duration (min) *')}
                  </label>
                  <input
                    type="number"
                    min="0"
                    step="1"
                    value={manualInfo.duration_min}
                    onChange={(event) => updateManual({ duration_min: event.target.value })}
                    disabled={saving}
                    required
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('标签', 'Tags')}
                  </label>
                  <ManualListEditor
                    values={manualTags}
                    input={tagInput}
                    onInputChange={setTagInput}
                    onAdd={() => addManualListValues('tags_text', tagInput, setTagInput)}
                    onRemove={(value) => removeManualListValue('tags_text', value)}
                    disabled={saving}
                    placeholder={zh('输入标签后按回车添加', 'Type a tag and press Enter')}
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('女优', 'Actors')}
                  </label>
                  <ManualListEditor
                    values={manualActors}
                    input={actorInput}
                    onInputChange={setActorInput}
                    onAdd={() => addManualListValues('actors_text', actorInput, setActorInput)}
                    onRemove={(value) => removeManualListValue('actors_text', value)}
                    disabled={saving}
                    placeholder={zh(
                      '输入女优名称后按回车添加',
                      'Type an actor name and press Enter'
                    )}
                  />
                </div>
                <div className="md:col-span-2">
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('封面链接', 'Cover URL')}
                  </label>
                  <input
                    type="url"
                    value={manualInfo.cover_url}
                    onChange={(event) => updateManual({ cover_url: event.target.value })}
                    disabled={saving}
                    className="form-field w-full rounded border px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-gray-500 dark:text-ui-faint">
                    {zh('有码状态 *', 'Censor State *')}
                  </label>
                  <select
                    value={manualInfo.is_uncensored}
                    onChange={(event) => {
                      updateManual({ is_uncensored: event.target.value })
                      setManualCensorError(false)
                    }}
                    disabled={saving}
                    required
                    aria-invalid={manualCensorError}
                    className={`form-field w-full rounded border px-3 py-1.5 text-sm focus:outline-none focus:ring-1 disabled:bg-gray-50 ${
                      manualCensorError
                        ? 'border-red-500 focus:border-red-500 focus:ring-red-500'
                        : 'focus:border-blue-500 focus:ring-blue-500'
                    }`}
                  >
                    <option value="" disabled>
                      {zh('请选择', 'Select')}
                    </option>
                    <option value="false">{zh('有码', 'Censored')}</option>
                    <option value="true">{zh('无码', 'Uncensored')}</option>
                  </select>
                  {manualCensorError ? (
                    <div role="alert" className="mt-1 text-xs text-red-600 dark:text-red-300">
                      {zh('请选择有码状态', 'Select a censor state')}
                    </div>
                  ) : null}
                </div>
              </div>
            ) : null}
          </section>

          <label
            className={`flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2.5 text-sm font-semibold text-gray-800 dark:text-ui-text ${
              mode === 'skip'
                ? 'border-blue-500 bg-blue-50/30 dark:bg-ui-blue-surface'
                : 'border-gray-200 dark:border-ui-border'
            }`}
          >
            <input
              type="radio"
              className="accent-ui-primary"
              name="video-scrape-mode"
              value="skip"
              checked={mode === 'skip'}
              onChange={() => setMode('skip')}
              disabled={saving}
            />
            <span className="shrink-0">{zh('不刮削', 'Do Not Scrape')}</span>
            <span className="min-w-0 text-xs font-normal text-gray-500 dark:text-ui-faint">
              {zh(
                '扫描过程中跳过此视频，不获取影片信息',
                'Skip this video during scans without fetching metadata'
              )}
            </span>
          </label>
        </div>
      </div>
      <div className="shrink-0 p-3">
        <div className="flex justify-end">
          <button
            type="button"
            onClick={onClose}
            disabled={saving}
            className="rounded border px-3 py-1 text-sm hover:bg-gray-50 disabled:opacity-50 dark:hover:bg-ui-hover"
          >
            {zh('取消', 'Cancel')}
          </button>
          <button
            type="button"
            onClick={submit}
            disabled={!canSave}
            className="ml-2 rounded bg-ui-primary px-3 py-1 text-sm text-white hover:bg-ui-primary-hover disabled:bg-gray-300 dark:disabled:bg-ui-hover dark:disabled:text-ui-faint"
          >
            {saving
              ? zh('保存中…', 'Saving...')
              : mode === 'manual'
                ? zh('手动刮削', 'Manual Scrape')
                : zh('保存', 'Save')}
          </button>
        </div>
      </div>
      {possibleCodesOpen ? (
        <AppModal
          ariaLabel={zh('提取番号测试', 'Code Extraction Test')}
          className="px-4"
          contentClassName="w-full max-w-md rounded-lg bg-white dark:bg-ui-surface p-4 shadow-xl"
          onClose={() => setPossibleCodesOpen(false)}
          zIndex={1400}
        >
          <div className="mb-3 flex items-center justify-between gap-3">
            <h3 className="min-w-0 truncate text-base font-semibold">
              {zh('提取番号测试', 'Code Extraction Test')}
            </h3>
            <button
              type="button"
              onClick={() => setPossibleCodesOpen(false)}
              className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 dark:text-ui-faint dark:hover:bg-ui-hover"
              aria-label={zh('关闭', 'Close')}
            >
              ✕
            </button>
          </div>
          <p className="mb-3 text-sm leading-6 text-gray-600 dark:text-ui-secondary">
            {zh(
              '自动刮削会依次尝试以下番号进行刮削。如果一直未刮削或者刮削错误，可以修改文件名或修改刮削设置为：不刮削/指定番号刮削。',
              'Automatic scraping will try the following codes in order. If scraping keeps failing or matches the wrong item, rename the file or change the scrape setting to: Do not scrape / Force scrape code.'
            )}
          </p>
          {possibleCodesResult?.filename ? (
            <div
              className="mb-3 truncate rounded bg-gray-50 px-2 py-1 text-xs text-gray-500 dark:bg-ui-canvas dark:text-ui-faint"
              title={possibleCodesResult.filename}
            >
              {possibleCodesResult.filename}
            </div>
          ) : null}
          {possibleCodesLoading ? (
            <div className="rounded border border-dashed px-3 py-6 text-center text-sm text-gray-500 dark:text-ui-faint">
              {zh('正在提取…', 'Extracting...')}
            </div>
          ) : possibleCodesError ? (
            <div className="rounded border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
              {possibleCodesError}
            </div>
          ) : Array.isArray(possibleCodesResult?.possible_codes) &&
            possibleCodesResult.possible_codes.length > 0 ? (
            <ol className="max-h-64 list-decimal space-y-1 overflow-y-auto rounded border bg-gray-50 px-8 py-3 text-sm text-gray-800 dark:bg-ui-canvas dark:text-ui-text">
              {possibleCodesResult.possible_codes.map((item) => (
                <li key={item} className="font-mono">
                  {item}
                </li>
              ))}
            </ol>
          ) : (
            <div className="rounded border border-dashed px-3 py-6 text-center text-sm text-gray-500 dark:text-ui-faint">
              {zh('没有提取到番号', 'No codes extracted')}
            </div>
          )}
          <div className="mt-4 flex justify-end">
            <button
              type="button"
              onClick={() => setPossibleCodesOpen(false)}
              className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white hover:bg-ui-primary-hover"
            >
              {zh('知道了', 'OK')}
            </button>
          </div>
        </AppModal>
      ) : null}
    </AppModal>
  )
}
