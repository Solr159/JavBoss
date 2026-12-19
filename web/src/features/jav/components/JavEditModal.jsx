import {
  preferChineseTitle,
  preferChineseSeries,
  getSeriesDisplayName,
  parseTranslationConfig,
} from '@/features/jav/titleTranslation'
import { useCloseOnOutsidePointer } from '@/shared/hooks/useCloseOnOutsidePointer'
import { useStore } from '@/store'
import { configFlag } from '@/utils/config'
import { useState, useRef, useMemo, useEffect } from 'react'
import {
  mergeOptionsById,
  includeSelectedOptions,
  filterOptionsByName,
  buildStudioSearchText,
  buildIdolSearchText,
  optionsByIds,
  javEditIdolNames,
  javEditScrapedTagNames,
  editableJavTitle,
  formatDateInputFromUnix,
  fetchAllJavEditOptions,
  JavEditDropdown,
  SelectedChip,
  JavEditOptionStatus,
  javEditWorkCountLabel,
} from '@/features/jav/components/JavEditorFields'
import { isUserJavTag } from '@/constants/jav'
import { getJavTagDisplayName } from '@/utils/javTag'
import BrowserScrapePanel from '@/features/jav/components/BrowserScrapePanel'
import {
  findJavEditOptionByName,
  isJavEditDraft,
  javEditDraft,
  matchJavEditNames,
  splitJavEditSelection,
} from '@/utils/javEdit'
import {
  fetchJavStudioOptions,
  fetchJavSeriesOptions,
  fetchJavIdolOptions,
  translateJavTitle,
  deleteJavVideos,
} from '@/features/jav/api'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'
import AppModal from '@/shared/ui/AppModal'
import { getIdolDisplayName, getIdolDisplayNames } from '@/utils/javIdol'
import AddIcon from '@mui/icons-material/Add'
import CloseOutlinedIcon from '@mui/icons-material/CloseOutlined'
import RefreshOutlinedIcon from '@mui/icons-material/RefreshOutlined'

function addSelection(name, match, setDrafts, setSelected) {
  const option = match || javEditDraft(name)
  if (!match) setDrafts((current) => mergeOptionsById(current, [option]))
  setSelected((current) => [...new Set([...current, String(option.id)])])
}

const studioAliases = (studio) => studio.aliases || []
const seriesAliases = (series) => [series.zh_name]

export function JavEditModal({ open, item, ...props }) {
  return open ? <JavEditForm key={item?.id ?? 'new'} item={item} {...props} /> : null
}

function JavEditForm({
  item: initialItem,
  preferChineseName = false,
  onClose,
  onSaved,
  onDeleted,
}) {
  // Keep the opening values as the draft baseline across background item updates.
  const [item] = useState(initialItem)
  const translationCaps = useStore((state) => state.config?.jav_title_translation_capabilities)
  const reasoning = parseTranslationConfig(translationCaps).reasoning
  const translateSeries = useStore((state) => preferChineseSeries(state.config))
  const tagOptions = useStore((state) => state.javTagOptions || [])
  const loadJavTags = useStore((state) => state.loadJavTags)
  const showSimplifiedTags = useStore((state) => configFlag(state.config?.jav_tag_show_simplified))
  const [title, setTitle] = useState('')
  const [zhTitle, setZhTitle] = useState('')
  const [refreshedTitle, setRefreshedTitle] = useState(null)
  const originalMovieType = String(item?.is_uncensored ?? '')
  const [movieType, setMovieType] = useState(originalMovieType)
  const [coverUrl, setCoverUrl] = useState('')
  const [selectedTagIds, setSelectedTagIds] = useState([])
  const [selectedIdolIds, setSelectedIdolIds] = useState([])
  const [selectedScrapedTagIds, setSelectedScrapedTagIds] = useState([])
  const [draftUserTags, setDraftUserTags] = useState([])
  const [draftScrapedTags, setDraftScrapedTags] = useState([])
  const [draftIdols, setDraftIdols] = useState([])
  const [selectedStudioId, setSelectedStudioId] = useState('')
  const [selectedSeriesId, setSelectedSeriesId] = useState('')
  const [idolOptions, setIdolOptions] = useState([])
  const [studioOptions, setStudioOptions] = useState([])
  const [seriesOptions, setSeriesOptions] = useState([])
  const [idolSearch, setIdolSearch] = useState('')
  const [tagSearch, setTagSearch] = useState('')
  const [scrapedTagSearch, setScrapedTagSearch] = useState('')
  const [studioSearch, setStudioSearch] = useState('')
  const [seriesSearch, setSeriesSearch] = useState('')
  const [idolPickerOpen, setIdolPickerOpen] = useState(false)
  const [tagPickerOpen, setTagPickerOpen] = useState(false)
  const [scrapedTagPickerOpen, setScrapedTagPickerOpen] = useState(false)
  const [studioDropdownOpen, setStudioDropdownOpen] = useState(false)
  const [seriesDropdownOpen, setSeriesDropdownOpen] = useState(false)
  const [optionsLoading, setOptionsLoading] = useState(false)
  const [tagOptionsLoading, setTagOptionsLoading] = useState(false)
  const [optionsError, setOptionsError] = useState('')
  const [releaseDate, setReleaseDate] = useState('')
  const [durationMin, setDurationMin] = useState('')
  const [saving, setSaving] = useState(false)
  const [translationMode, setTranslationMode] = useState('')
  const translating = translationMode !== ''
  const [deleting, setDeleting] = useState(false)
  const [error, setError] = useState('')
  const idolPickerRef = useRef(null)
  const scrapedTagPickerRef = useRef(null)
  const tagPickerRef = useRef(null)
  useCloseOnOutsidePointer(idolPickerOpen, idolPickerRef, setIdolPickerOpen)
  useCloseOnOutsidePointer(scrapedTagPickerOpen, scrapedTagPickerRef, setScrapedTagPickerOpen)
  useCloseOnOutsidePointer(tagPickerOpen, tagPickerRef, setTagPickerOpen)
  const code = String(item?.code || '').trim()
  const userTagOptions = useMemo(() => tagOptions.filter((tag) => isUserJavTag(tag)), [tagOptions])
  const scrapedTagOptions = useMemo(
    () => tagOptions.filter((tag) => !isUserJavTag(tag)),
    [tagOptions]
  )
  const currentScrapedTags = useMemo(
    () => (Array.isArray(item?.tags) ? item.tags.filter((tag) => !isUserJavTag(tag)) : []),
    [item?.tags]
  )
  const currentUserTags = useMemo(
    () => (Array.isArray(item?.tags) ? item.tags.filter((tag) => isUserJavTag(tag)) : []),
    [item?.tags]
  )
  const currentSeries = item?.series
  const noSeries = selectedSeriesId === '0'
  const mergedUserTagOptions = useMemo(
    () => mergeOptionsById(userTagOptions, [...currentUserTags, ...draftUserTags]),
    [draftUserTags, currentUserTags, userTagOptions]
  )
  const mergedScrapedTagOptions = useMemo(
    () => mergeOptionsById(scrapedTagOptions, [...currentScrapedTags, ...draftScrapedTags]),
    [draftScrapedTags, currentScrapedTags, scrapedTagOptions]
  )
  const mergedStudioOptions = useMemo(
    () => mergeOptionsById(studioOptions, item?.studio ? [item.studio] : []),
    [item?.studio, studioOptions]
  )
  const mergedSeriesOptions = useMemo(
    () => [
      { id: 0, name: zh('无系列', 'No series') },
      ...mergeOptionsById(seriesOptions, currentSeries ? [currentSeries] : []),
    ],
    [currentSeries, seriesOptions]
  )
  const mergedIdolOptions = useMemo(
    () =>
      mergeOptionsById(idolOptions, [
        ...(Array.isArray(item?.idols) ? item.idols : []),
        ...draftIdols,
      ]),
    [draftIdols, idolOptions, item?.idols]
  )
  const visibleStudioOptions = useMemo(
    () =>
      includeSelectedOptions(
        filterOptionsByName(mergedStudioOptions, studioSearch, buildStudioSearchText),
        mergedStudioOptions,
        [selectedStudioId]
      ),
    [mergedStudioOptions, selectedStudioId, studioSearch]
  )
  const visibleSeriesOptions = useMemo(
    () =>
      includeSelectedOptions(
        filterOptionsByName(mergedSeriesOptions, seriesSearch, (series) =>
          [series.name, series.zh_name].filter(Boolean).join(' ')
        ),
        mergedSeriesOptions,
        [selectedSeriesId]
      ),
    [mergedSeriesOptions, selectedSeriesId, seriesSearch]
  )
  const visibleIdolOptions = useMemo(
    () =>
      includeSelectedOptions(
        filterOptionsByName(mergedIdolOptions, idolSearch, (idol) =>
          buildIdolSearchText(idol, preferChineseName)
        ),
        mergedIdolOptions,
        selectedIdolIds
      ),
    [idolSearch, mergedIdolOptions, preferChineseName, selectedIdolIds]
  )
  const visibleTagOptions = useMemo(
    () =>
      includeSelectedOptions(
        filterOptionsByName(mergedUserTagOptions, tagSearch),
        mergedUserTagOptions,
        selectedTagIds
      ),
    [mergedUserTagOptions, selectedTagIds, tagSearch]
  )
  const visibleScrapedTagOptions = useMemo(
    () =>
      filterOptionsByName(mergedScrapedTagOptions, scrapedTagSearch, (tag) =>
        [tag?.original_name, tag?.name, tag?.simplified_name, getJavTagDisplayName(tag, true)]
          .filter(Boolean)
          .join(' ')
      ),
    [mergedScrapedTagOptions, scrapedTagSearch]
  )
  const selectedIdolOptions = useMemo(
    () => optionsByIds(mergedIdolOptions, selectedIdolIds),
    [mergedIdolOptions, selectedIdolIds]
  )
  const selectedTagOptions = useMemo(
    () => optionsByIds(mergedUserTagOptions, selectedTagIds),
    [mergedUserTagOptions, selectedTagIds]
  )
  const selectedScrapedTagOptions = useMemo(
    () => optionsByIds(mergedScrapedTagOptions, selectedScrapedTagIds),
    [mergedScrapedTagOptions, selectedScrapedTagIds]
  )
  const matchingIdolOption = useMemo(
    () =>
      findJavEditOptionByName(mergedIdolOptions, idolSearch, (idol) =>
        javEditIdolNames(idol, preferChineseName)
      ),
    [idolSearch, mergedIdolOptions, preferChineseName]
  )
  const matchingScrapedTagOption = useMemo(
    () =>
      findJavEditOptionByName(mergedScrapedTagOptions, scrapedTagSearch, (tag) =>
        javEditScrapedTagNames(tag, showSimplifiedTags)
      ),
    [mergedScrapedTagOptions, scrapedTagSearch, showSimplifiedTags]
  )
  const matchingUserTagOption = useMemo(
    () => findJavEditOptionByName(mergedUserTagOptions, tagSearch),
    [mergedUserTagOptions, tagSearch]
  )
  const availableIdolOptions = useMemo(
    () => visibleIdolOptions.filter((idol) => !selectedIdolIds.includes(String(idol.id))),
    [selectedIdolIds, visibleIdolOptions]
  )
  const availableTagOptions = useMemo(
    () => visibleTagOptions.filter((tag) => !selectedTagIds.includes(String(tag.id))),
    [selectedTagIds, visibleTagOptions]
  )
  const availableScrapedTagOptions = useMemo(
    () => visibleScrapedTagOptions.filter((tag) => !selectedScrapedTagIds.includes(String(tag.id))),
    [selectedScrapedTagIds, visibleScrapedTagOptions]
  )

  useEffect(() => {
    let cancelled = false
    setTitle(editableJavTitle(item))
    setZhTitle(item?.zh_title || '')
    setRefreshedTitle(null)
    setCoverUrl('')
    setSelectedTagIds(
      Array.isArray(item?.tags)
        ? item.tags.filter((tag) => isUserJavTag(tag)).map((tag) => String(tag.id))
        : []
    )
    setSelectedIdolIds(
      Array.isArray(item?.idols)
        ? item.idols
            .map((idol) => Number(idol?.id))
            .filter((id) => Number.isFinite(id) && id > 0)
            .map((id) => String(id))
        : []
    )
    setSelectedScrapedTagIds(currentScrapedTags.map((tag) => String(tag.id)))
    setDraftUserTags([])
    setDraftScrapedTags([])
    setDraftIdols([])
    setSelectedStudioId(item?.studio?.id ? String(item.studio.id) : '')
    setSelectedSeriesId(item?.no_series ? '0' : currentSeries?.id ? String(currentSeries.id) : '')
    setIdolSearch('')
    setTagSearch('')
    setScrapedTagSearch('')
    setStudioSearch('')
    setSeriesSearch('')
    setIdolPickerOpen(false)
    setTagPickerOpen(false)
    setScrapedTagPickerOpen(false)
    setStudioDropdownOpen(false)
    setSeriesDropdownOpen(false)
    setOptionsError('')
    setReleaseDate(formatDateInputFromUnix(item?.release_unix))
    setDurationMin(item?.duration_min ? String(item.duration_min) : '')
    setError('')
    setSaving(false)
    setTagOptionsLoading(true)
    Promise.resolve(loadJavTags?.({ skipUnchanged: true })).finally(() => {
      if (!cancelled) setTagOptionsLoading(false)
    })
    return () => {
      cancelled = true
    }
  }, [currentScrapedTags, currentSeries?.id, item, loadJavTags])

  useEffect(() => {
    let cancelled = false
    setOptionsLoading(true)
    setOptionsError('')
    Promise.all([
      fetchAllJavEditOptions(fetchJavStudioOptions),
      fetchAllJavEditOptions(fetchJavSeriesOptions),
      fetchAllJavEditOptions(fetchJavIdolOptions),
    ])
      .then(([studios, series, idols]) => {
        if (cancelled) return
        setStudioOptions(studios)
        setSeriesOptions(series)
        setIdolOptions(idols)
      })
      .catch((err) => {
        if (cancelled) return
        setOptionsError(getErrorMessage(err))
        setStudioOptions([])
        setSeriesOptions([])
        setIdolOptions([])
      })
      .finally(() => {
        if (!cancelled) setOptionsLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  const toggleTag = (tagId, checked) => {
    const id = String(tagId)
    setSelectedTagIds((current) => {
      const next = new Set(current)
      if (checked) {
        next.add(id)
      } else {
        next.delete(id)
      }
      return Array.from(next)
    })
  }

  const toggleIdol = (idolId, checked) => {
    const id = String(idolId)
    setSelectedIdolIds((current) => {
      const next = new Set(current)
      if (checked) {
        next.add(id)
      } else {
        next.delete(id)
      }
      return Array.from(next)
    })
  }

  const addIdol = () => {
    if (!idolSearch.trim() || optionsLoading) return
    addSelection(idolSearch, matchingIdolOption, setDraftIdols, setSelectedIdolIds)
    setIdolSearch('')
  }

  const addScrapedTag = () => {
    if (!scrapedTagSearch.trim() || tagOptionsLoading) return
    addSelection(
      scrapedTagSearch,
      matchingScrapedTagOption,
      setDraftScrapedTags,
      setSelectedScrapedTagIds
    )
    setScrapedTagSearch('')
  }

  const addCustomTag = () => {
    if (!tagSearch.trim() || tagOptionsLoading) return
    addSelection(tagSearch, matchingUserTagOption, setDraftUserTags, setSelectedTagIds)
    setTagSearch('')
  }

  const handleRefreshTitle = async (thinking) => {
    if (!item?.id || !title.trim() || saving || deleting || translating) return
    setTranslationMode(thinking ? 'thinking' : 'default')
    setError('')
    const sourceTitle = title.trim()
    try {
      const result = await translateJavTitle(item.id, {
        title: sourceTitle,
        thinking,
      })
      setZhTitle(result.zh_title)
      setRefreshedTitle(sourceTitle)
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setTranslationMode('')
    }
  }

  const fillFromAssistant = (info) => {
    setError('')
    if (info.title && info.title !== title.trim()) {
      setTitle(info.title)
      setZhTitle('')
      setRefreshedTitle(null)
    }
    if (info.release_date) setReleaseDate(info.release_date)
    if (info.duration_min) setDurationMin(info.duration_min)
    if (info.cover_url) setCoverUrl(info.cover_url)
    if (info.is_uncensored) setMovieType(info.is_uncensored)

    const selectNames = (names, options, addOptions, select, aliases) => {
      const { ids, drafts } = matchJavEditNames(options, names, aliases)
      if (drafts.length) addOptions((current) => mergeOptionsById(current, drafts))
      select(ids)
    }
    if (info.studio) {
      selectNames(
        [info.studio],
        mergedStudioOptions,
        setStudioOptions,
        ([id]) => setSelectedStudioId(id),
        studioAliases
      )
      setStudioSearch('')
    }
    if (info.series && !noSeries) {
      selectNames(
        [info.series],
        mergedSeriesOptions,
        setSeriesOptions,
        ([id]) => setSelectedSeriesId(id),
        seriesAliases
      )
      setSeriesSearch('')
    }
    if (info.actors.length) {
      selectNames(
        info.actors,
        mergedIdolOptions,
        setDraftIdols,
        setSelectedIdolIds,
        javEditIdolNames
      )
      setIdolSearch('')
    }
    if (info.tags.length) {
      selectNames(
        info.tags,
        mergedScrapedTagOptions,
        setDraftScrapedTags,
        setSelectedScrapedTagIds,
        javEditScrapedTagNames
      )
      setScrapedTagSearch('')
    }
  }

  const handleSave = async () => {
    if (saving || deleting || translating) return
    if (!item?.id) {
      setError(zh('缺少 JAV ID', 'Missing JAV ID'))
      return
    }
    const duration = durationMin === '' ? 0 : Math.floor(Number(durationMin))
    if (!Number.isFinite(duration) || duration < 0) {
      setError(zh('时长必须是非负数字', 'Duration must be a non-negative number'))
      return
    }
    setSaving(true)
    setError('')
    const trimmedCoverUrl = coverUrl.trim()
    try {
      const idols = splitJavEditSelection(selectedIdolIds)
      const customTags = splitJavEditSelection(selectedTagIds)
      const tags = splitJavEditSelection(selectedScrapedTagIds)
      const studio = splitJavEditSelection([selectedStudioId])
      const series = splitJavEditSelection([selectedSeriesId])
      const payload = {
        title: title.trim(),
        ...(zhTitle.trim() !== (item?.zh_title || '').trim() || refreshedTitle === title.trim()
          ? { zh_title: zhTitle.trim() }
          : {}),
        ...(trimmedCoverUrl ? { cover_url: trimmedCoverUrl } : {}),
        tag_ids: customTags.ids,
        ...(customTags.names.length ? { tag_names: customTags.names } : {}),
        idol_ids: idols.ids,
        ...(idols.names.length ? { idol_names: idols.names } : {}),
        scraped_tag_ids: tags.ids,
        ...(tags.names.length ? { scraped_tag_names: tags.names } : {}),
        ...(studio.names.length
          ? { studio_name: studio.names[0] }
          : { studio_id: studio.ids[0] || 0 }),
        ...(noSeries !== Boolean(item?.no_series) ? { no_series: noSeries } : {}),
        ...(series.names.length
          ? { series_name: series.names[0] }
          : { series_id: series.ids[0] || 0 }),
        ...(movieType !== originalMovieType
          ? { is_uncensored: movieType === '' ? null : movieType === 'true' }
          : {}),
        release_date: releaseDate,
        duration_min: duration,
      }
      const updated = await useStore.getState().saveJavItem(item.id, payload)
      void loadJavTags?.({ force: true })
      const normalizedUpdated = {
        ...updated,
        ...(selectedIdolIds.length === 0 ? { idols: [] } : {}),
        ...(selectedTagIds.length === 0 &&
        selectedScrapedTagIds.length === 0 &&
        !Array.isArray(updated?.tags)
          ? { tags: [] }
          : {}),
        ...(selectedStudioId ? {} : { studio_id: null, studio: null }),
        ...(!selectedSeriesId || noSeries ? { series_id: null, series: null } : {}),
      }
      onSaved?.(normalizedUpdated, Boolean(trimmedCoverUrl))
    } catch (err) {
      const message = getErrorMessage(err)
      setError(
        trimmedCoverUrl ? zh(`${message}。请重试。`, `${message}. Please try again.`) : message
      )
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async () => {
    if (!item?.id || saving || deleting || translating) return
    if (
      !window.confirm(
        zh(
          `确定删除“${code}”的吗？视频文件、视频截图及相关视频记录都会被删除。`,
          `Delete videos for “${code}”? Video files, video screenshots and related video records will be deleted.`
        )
      )
    )
      return
    setDeleting(true)
    setError('')
    try {
      const result = await deleteJavVideos(item.id)
      onDeleted?.(item.id, result.video_ids || [])
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  const hasDrafts = [
    selectedStudioId,
    selectedSeriesId,
    ...selectedIdolIds,
    ...selectedScrapedTagIds,
    ...selectedTagIds,
  ].some(isJavEditDraft)
  const busy = saving || deleting || translating
  const translationEnabled = useStore((state) => preferChineseTitle(state.config))
  const translationActions = !translationEnabled
    ? []
    : [
        { mode: 'default', label: zh('快速重新翻译', 'Quick retranslation'), thinking: false },
        {
          mode: 'thinking',
          label: zh('重新推理翻译', 'Retranslate with reasoning'),
          thinking: true,
        },
      ]

  return (
    <AppModal
      ariaLabel={zh('编辑 JAV 信息', 'Edit JAV info')}
      className="p-4"
      closeDisabled={busy}
      contentClassName="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-lg bg-white dark:bg-ui-surface shadow-2xl"
      onClose={onClose}
      zIndex={1600}
    >
      <div className="mb-4 flex items-center gap-2 px-5 pt-5">
        <div className="shrink-0">
          <div className="text-base font-semibold text-gray-900 dark:text-ui-text">
            {zh('编辑 JAV', 'Edit JAV')}
          </div>
        </div>
        {code ? (
          <div className="max-w-[50%] truncate text-xs font-medium text-gray-700 dark:text-ui-secondary">
            {code}
          </div>
        ) : null}
        <button
          type="button"
          className="ml-auto rounded px-2 py-1 text-xl leading-none text-gray-500 hover:bg-gray-100 hover:text-gray-900 dark:text-ui-faint dark:hover:bg-ui-hover dark:hover:text-ui-text"
          onClick={onClose}
          disabled={busy}
          aria-label={zh('关闭', 'Close')}
        >
          ×
        </button>
      </div>
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 pb-5">
        <BrowserScrapePanel
          code={code}
          editing
          disabled={busy || optionsLoading || tagOptionsLoading}
          onFill={fillFromAssistant}
        />
        <div>
          <label
            className="block text-[13px] font-semibold text-black dark:text-ui-text"
            htmlFor={`jav-title-${item?.id || 'new'}`}
          >
            {zh('标题', 'Title')}
          </label>
          <textarea
            id={`jav-title-${item?.id || 'new'}`}
            rows={2}
            value={title}
            onChange={(event) => {
              const nextTitle = event.target.value
              setTitle(nextTitle)
              if (refreshedTitle !== null && nextTitle.trim() !== refreshedTitle) {
                setZhTitle('')
                setRefreshedTitle(null)
              }
              if (error) setError('')
            }}
            className="form-field mt-2 w-full resize-y rounded-md border border-gray-300 px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
            disabled={saving || translating}
          />
        </div>
        <div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <label
              className="block text-[13px] font-semibold text-black dark:text-ui-text"
              htmlFor={`jav-zh-title-${item?.id || 'new'}`}
            >
              {zh('中文标题', 'Chinese title')}
            </label>
            <div className="flex flex-wrap items-center gap-2">
              {translationActions.map(({ mode, label, thinking }) => {
                const active = translationMode === mode
                return (
                  <button
                    key={mode}
                    type="button"
                    onClick={() => void handleRefreshTitle(thinking)}
                    disabled={
                      !item?.id ||
                      !title.trim() ||
                      busy ||
                      reasoning === 'unknown' ||
                      (!thinking && reasoning === 'always')
                    }
                    title={
                      !thinking && reasoning === 'always'
                        ? zh('此模型无法关闭推理', 'This model cannot disable reasoning')
                        : thinking && reasoning === 'none'
                          ? zh(
                              '此模型不支持推理，将使用快速翻译',
                              'This model does not reason; using quick translation'
                            )
                          : undefined
                    }
                    className="inline-flex items-center gap-1 rounded-md border border-gray-300 px-2 py-1 text-xs text-gray-700 hover:bg-gray-50 disabled:opacity-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
                  >
                    <RefreshOutlinedIcon
                      className={active ? 'animate-spin' : ''}
                      sx={{ fontSize: 15 }}
                    />
                    {active ? zh('翻译中…', 'Translating…') : label}
                  </button>
                )
              })}
            </div>
          </div>
          <textarea
            id={`jav-zh-title-${item?.id || 'new'}`}
            rows={2}
            value={zhTitle}
            onChange={(event) => {
              setZhTitle(event.target.value)
              setRefreshedTitle(null)
              if (error) setError('')
            }}
            className="form-field mt-2 w-full resize-y rounded-md border border-gray-300 px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
            disabled={saving || translating}
          />
          {translationEnabled && (
            <p className="mt-1 text-xs text-gray-500 dark:text-ui-faint">
              {zh(
                '使用当前原标题重新翻译，保存后生效。',
                'Translate the current original title again; save to apply.'
              )}
            </p>
          )}
        </div>
        <div>
          <label
            className="block text-[13px] font-semibold text-black dark:text-ui-text"
            htmlFor={`jav-cover-url-${item?.id || 'new'}`}
          >
            {zh('封面链接', 'Cover URL')}
          </label>
          <input
            id={`jav-cover-url-${item?.id || 'new'}`}
            type="url"
            value={coverUrl}
            onChange={(event) => {
              setCoverUrl(event.target.value)
              if (error) setError('')
            }}
            placeholder="https://..."
            className="form-field mt-2 w-full rounded-md border border-gray-300 px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
            disabled={saving}
          />
          <div className="mt-1 text-xs text-gray-500 dark:text-ui-faint">
            {zh(
              '当封面缺失或显示错误时，可手动输入封面图片链接；保存后会自动下载到本地并完成更新。',
              'If the cover is missing or incorrect, enter an image URL; saving downloads it locally and updates the cover.'
            )}
          </div>
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <label className="block text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('发行日期', 'Release date')}
            <input
              type="date"
              value={releaseDate}
              onChange={(event) => setReleaseDate(event.target.value)}
              className="form-field mt-2 w-full rounded-md border border-gray-300 px-3 py-2 text-sm font-medium text-gray-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
              disabled={saving}
            />
          </label>
          <label className="block text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('时长（分钟）', 'Duration (min)')}
            <input
              type="number"
              min="0"
              step="1"
              value={durationMin}
              onChange={(event) => setDurationMin(event.target.value)}
              className="form-field mt-2 w-full rounded-md border border-gray-300 px-3 py-2 text-sm font-medium text-gray-900 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
              disabled={saving}
            />
          </label>
          <label className="block text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('影片类型', 'Movie type')}
            <select
              className="form-field mt-2 w-full rounded-md border border-gray-300 px-3 py-2 text-sm font-medium text-gray-900 dark:text-ui-text"
              value={movieType}
              disabled={saving}
              onChange={(event) => setMovieType(event.target.value)}
            >
              <option value="true">{zh('无码', 'Uncensored')}</option>
              <option value="false">{zh('有码', 'Censored')}</option>
              <option value="">{zh('未知', 'Unknown')}</option>
            </select>
          </label>
        </div>
        {hasDrafts && (
          <p className="text-xs text-emerald-700 dark:text-emerald-300" role="status">
            {zh(
              '标为“新增”的项目将在保存时创建，取消后丢弃。',
              'New items are created on save and discarded on cancel.'
            )}
          </p>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <JavEditDropdown
            label={zh('片商', 'Studio')}
            selectedId={selectedStudioId}
            options={visibleStudioOptions}
            search={studioSearch}
            onSearchChange={setStudioSearch}
            onSelect={setSelectedStudioId}
            match={findJavEditOptionByName(mergedStudioOptions, studioSearch, studioAliases)}
            onCreate={(option) => setStudioOptions((current) => [...current, option])}
            open={studioDropdownOpen}
            onOpenChange={setStudioDropdownOpen}
            emptyLabel={zh('未知片商', 'Unknown studio')}
            searchPlaceholder={zh('搜索或输入片商名称', 'Search or enter a studio')}
            disabled={saving || optionsLoading}
          />
          <JavEditDropdown
            label={zh('系列', 'Series')}
            selectedId={selectedSeriesId}
            options={visibleSeriesOptions}
            getOptionLabel={(series) => getSeriesDisplayName(series, translateSeries)}
            search={seriesSearch}
            onSearchChange={setSeriesSearch}
            onSelect={setSelectedSeriesId}
            match={findJavEditOptionByName(mergedSeriesOptions, seriesSearch, seriesAliases)}
            onCreate={(option) => setSeriesOptions((current) => [...current, option])}
            open={seriesDropdownOpen}
            onOpenChange={setSeriesDropdownOpen}
            emptyLabel={zh('未知系列', 'Unknown series')}
            searchPlaceholder={zh('搜索或输入系列名称', 'Search or enter a series')}
            disabled={saving || optionsLoading}
          />
        </div>
        <div ref={idolPickerRef}>
          <div className="text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('女优', 'Idols')}
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {selectedIdolOptions.map((idol) => (
              <SelectedChip
                id={idol.id}
                key={idol.id}
                label={getIdolDisplayName(idol)}
                disabled={saving}
                compact
                onRemove={() => toggleIdol(idol.id, false)}
              />
            ))}
            <button
              type="button"
              className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-gray-300 text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
              onClick={() => {
                setIdolPickerOpen((current) => !current)
                setScrapedTagPickerOpen(false)
                setTagPickerOpen(false)
                setScrapedTagSearch('')
                setTagSearch('')
              }}
              disabled={saving}
              title={zh('新增女优', 'Add idol')}
              aria-label={zh('新增女优', 'Add idol')}
            >
              <AddIcon sx={{ fontSize: 13 }} />
            </button>
          </div>
          {idolPickerOpen ? (
            <div className="mt-2 rounded-md border border-gray-200 p-2 dark:border-ui-border">
              <div className="mb-2 flex items-center gap-2">
                <input
                  type="text"
                  value={idolSearch}
                  onChange={(event) => setIdolSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
                    event.preventDefault()
                    addIdol()
                  }}
                  placeholder={zh('搜索或输入女优名称', 'Search or enter an idol name')}
                  className="form-field min-w-0 flex-1 rounded border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
                  disabled={saving || optionsLoading}
                />
                <button
                  type="button"
                  className="inline-flex shrink-0 items-center gap-1 rounded-md border border-gray-300 px-2 py-1.5 text-xs text-gray-700 hover:bg-gray-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
                  onClick={() => {
                    setIdolSearch('')
                    setIdolPickerOpen(false)
                  }}
                >
                  <CloseOutlinedIcon sx={{ fontSize: 14 }} />
                  {zh('完成', 'Done')}
                </button>
              </div>
              <div className="max-h-44 overflow-y-auto">
                {!optionsLoading && idolSearch.trim() && !matchingIdolOption ? (
                  <button
                    type="button"
                    className="mb-1 flex w-full items-center gap-1 rounded bg-blue-50 px-2 py-1.5 text-left text-sm text-ui-primary-hover hover:bg-blue-100 dark:bg-ui-blue-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
                    onClick={addIdol}
                    disabled={saving}
                  >
                    <AddIcon sx={{ fontSize: 15 }} />
                    {zh(`新建“${idolSearch.trim()}”`, `Create “${idolSearch.trim()}”`)}
                  </button>
                ) : null}
                {optionsLoading ? (
                  <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
                    {zh('加载中...', 'Loading...')}
                  </div>
                ) : availableIdolOptions.length === 0 && !idolSearch.trim() ? (
                  <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
                    {zh('暂无可添加女优', 'No idols to add')}
                  </div>
                ) : (
                  availableIdolOptions.map((idol) => {
                    const { primaryName, secondaryName } = getIdolDisplayNames(idol, false)
                    return (
                      <button
                        key={idol.id}
                        type="button"
                        className="flex w-full items-center gap-3 rounded px-2 py-1.5 text-left text-sm text-gray-800 hover:bg-gray-50 dark:text-ui-text dark:hover:bg-ui-hover"
                        onClick={() => toggleIdol(idol.id, true)}
                        disabled={saving}
                      >
                        <span className="flex min-w-0 flex-1 items-baseline gap-2">
                          <span className="truncate">{primaryName}</span>
                          {secondaryName ? (
                            <span className="truncate text-xs text-gray-500 dark:text-ui-faint">
                              {secondaryName}
                            </span>
                          ) : null}
                        </span>
                        <span className="shrink-0 text-xs tabular-nums text-gray-400 dark:text-ui-faint">
                          {isJavEditDraft(idol.id) ? (
                            <JavEditOptionStatus id={idol.id} />
                          ) : (
                            javEditWorkCountLabel(idol?.work_count)
                          )}
                        </span>
                      </button>
                    )
                  })
                )}
              </div>
            </div>
          ) : null}
        </div>
        {optionsError ? (
          <div className="text-sm text-red-600 dark:text-red-300">{optionsError}</div>
        ) : null}
        <div ref={scrapedTagPickerRef}>
          <div className="text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('刮削标签', 'Scraped tags')}
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {selectedScrapedTagOptions.map((tag) => (
              <SelectedChip
                id={tag.id}
                key={tag.id}
                label={getJavTagDisplayName(tag)}
                disabled={saving}
                compact
                onRemove={() =>
                  setSelectedScrapedTagIds((current) =>
                    current.filter((id) => id !== String(tag.id))
                  )
                }
              />
            ))}
            <button
              type="button"
              className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-gray-300 text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
              onClick={() => {
                setScrapedTagPickerOpen((current) => !current)
                setIdolPickerOpen(false)
                setTagPickerOpen(false)
                setIdolSearch('')
                setTagSearch('')
              }}
              disabled={saving}
              title={zh('新增刮削标签', 'Add scraped tag')}
              aria-label={zh('新增刮削标签', 'Add scraped tag')}
            >
              <AddIcon sx={{ fontSize: 13 }} />
            </button>
          </div>
          {scrapedTagPickerOpen ? (
            <div className="mt-2 rounded-md border border-gray-200 p-2 dark:border-ui-border">
              <div className="mb-2 flex items-center gap-2">
                <input
                  type="text"
                  value={scrapedTagSearch}
                  onChange={(event) => setScrapedTagSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
                    event.preventDefault()
                    addScrapedTag()
                  }}
                  placeholder={zh('搜索或输入刮削标签', 'Search or enter a scraped tag')}
                  className="form-field min-w-0 flex-1 rounded border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
                  disabled={saving || tagOptionsLoading}
                />
                <button
                  type="button"
                  className="inline-flex shrink-0 items-center gap-1 rounded-md border border-gray-300 px-2 py-1.5 text-xs text-gray-700 hover:bg-gray-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
                  onClick={() => {
                    setScrapedTagSearch('')
                    setScrapedTagPickerOpen(false)
                  }}
                >
                  <CloseOutlinedIcon sx={{ fontSize: 14 }} />
                  {zh('完成', 'Done')}
                </button>
              </div>
              <div className="max-h-40 overflow-y-auto">
                {!tagOptionsLoading && scrapedTagSearch.trim() && !matchingScrapedTagOption ? (
                  <button
                    type="button"
                    className="mb-1 flex w-full items-center gap-1 rounded bg-blue-50 px-2 py-1.5 text-left text-sm text-ui-primary-hover hover:bg-blue-100 dark:bg-ui-blue-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
                    onClick={addScrapedTag}
                    disabled={saving}
                  >
                    <AddIcon sx={{ fontSize: 15 }} />
                    {zh(`新建“${scrapedTagSearch.trim()}”`, `Create “${scrapedTagSearch.trim()}”`)}
                  </button>
                ) : null}
                {tagOptionsLoading ? (
                  <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
                    {zh('加载中...', 'Loading...')}
                  </div>
                ) : availableScrapedTagOptions.length === 0 && !scrapedTagSearch.trim() ? (
                  <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
                    {zh('暂无可添加刮削标签', 'No scraped tags to add')}
                  </div>
                ) : (
                  availableScrapedTagOptions.map((tag) => (
                    <button
                      key={`${tag.id}-${tag.name}`}
                      type="button"
                      className="flex w-full items-center gap-3 rounded px-2 py-1.5 text-left text-sm text-gray-800 hover:bg-gray-50 dark:text-ui-text dark:hover:bg-ui-hover"
                      onClick={() =>
                        setSelectedScrapedTagIds((current) =>
                          Array.from(new Set([...current, String(tag.id)]))
                        )
                      }
                      disabled={saving}
                    >
                      <span className="min-w-0 flex-1 truncate">{getJavTagDisplayName(tag)}</span>
                      <span className="shrink-0 text-xs tabular-nums text-gray-400 dark:text-ui-faint">
                        {isJavEditDraft(tag.id) ? (
                          <JavEditOptionStatus id={tag.id} />
                        ) : (
                          javEditWorkCountLabel(tag?.count)
                        )}
                      </span>
                    </button>
                  ))
                )}
              </div>
            </div>
          ) : null}
        </div>
        <div ref={tagPickerRef}>
          <div className="text-[13px] font-semibold text-black dark:text-ui-text">
            {zh('自定义标签', 'Custom tags')}
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {selectedTagOptions.map((tag) => (
              <SelectedChip
                id={tag.id}
                key={`${tag.id}-${tag.provider || 0}`}
                label={tag.name}
                disabled={saving}
                compact
                onRemove={() => toggleTag(tag.id, false)}
              />
            ))}
            <button
              type="button"
              className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-gray-300 text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
              onClick={() => {
                setTagPickerOpen((current) => !current)
                setIdolPickerOpen(false)
                setScrapedTagPickerOpen(false)
                setIdolSearch('')
                setScrapedTagSearch('')
              }}
              disabled={saving}
              title={zh('新增自定义标签', 'Add custom tag')}
              aria-label={zh('新增自定义标签', 'Add custom tag')}
            >
              <AddIcon sx={{ fontSize: 13 }} />
            </button>
          </div>
          {tagPickerOpen ? (
            <div className="mt-2 rounded-md border border-gray-200 p-2 dark:border-ui-border">
              <div className="mb-2 flex items-center gap-2">
                <input
                  type="text"
                  value={tagSearch}
                  onChange={(event) => setTagSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
                    event.preventDefault()
                    addCustomTag()
                  }}
                  placeholder={zh('搜索或输入自定义标签', 'Search or enter a custom tag')}
                  className="form-field min-w-0 flex-1 rounded border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-100"
                  disabled={saving || tagOptionsLoading}
                />
                <button
                  type="button"
                  className="inline-flex shrink-0 items-center gap-1 rounded-md border border-gray-300 px-2 py-1.5 text-xs text-gray-700 hover:bg-gray-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
                  onClick={() => {
                    setTagSearch('')
                    setTagPickerOpen(false)
                  }}
                >
                  <CloseOutlinedIcon sx={{ fontSize: 14 }} />
                  {zh('完成', 'Done')}
                </button>
              </div>
              <div className="max-h-40 overflow-y-auto">
                {!tagOptionsLoading && tagSearch.trim() && !matchingUserTagOption ? (
                  <button
                    type="button"
                    className="mb-1 flex w-full items-center gap-1 rounded bg-blue-50 px-2 py-1.5 text-left text-sm text-ui-primary-hover hover:bg-blue-100 disabled:cursor-wait disabled:opacity-60 dark:bg-ui-blue-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
                    onClick={addCustomTag}
                    disabled={saving}
                  >
                    <AddIcon sx={{ fontSize: 15 }} />
                    {zh(`新建“${tagSearch.trim()}”`, `Create “${tagSearch.trim()}”`)}
                  </button>
                ) : null}
                {availableTagOptions.length === 0 && !tagSearch.trim() ? (
                  <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
                    {zh('暂无可添加标签', 'No tags to add')}
                  </div>
                ) : (
                  availableTagOptions.map((tag) => (
                    <button
                      key={`${tag.id}-${tag.provider || 0}`}
                      type="button"
                      className="flex w-full items-center gap-3 rounded px-2 py-1.5 text-left text-sm text-gray-800 hover:bg-gray-50 dark:text-ui-text dark:hover:bg-ui-hover"
                      onClick={() => toggleTag(tag.id, true)}
                      disabled={saving}
                    >
                      <span className="min-w-0 flex-1 truncate">{tag.name}</span>
                      <span className="shrink-0 text-xs tabular-nums text-gray-400 dark:text-ui-faint">
                        {isJavEditDraft(tag.id) ? (
                          <JavEditOptionStatus id={tag.id} />
                        ) : (
                          javEditWorkCountLabel(tag?.count)
                        )}
                      </span>
                    </button>
                  ))
                )}
              </div>
            </div>
          ) : null}
        </div>
        {error ? <div className="text-sm text-red-600 dark:text-red-300">{error}</div> : null}
      </div>
      <div className="flex justify-end gap-2 border-t border-gray-200 p-5 dark:border-ui-border">
        <button
          type="button"
          className="mr-auto rounded-md border border-red-300 px-4 py-2 text-sm text-red-600 hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-red-800 dark:text-red-300 dark:hover:bg-red-950"
          onClick={handleDelete}
          disabled={!item?.id || busy}
        >
          {deleting ? zh('删除中...', 'Deleting...') : zh('删除', 'Delete')}
        </button>
        <button
          type="button"
          className="rounded-md border border-gray-300 px-4 py-2 text-sm text-gray-700 hover:bg-gray-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
          onClick={onClose}
          disabled={busy}
        >
          {zh('取消', 'Cancel')}
        </button>
        <button
          type="button"
          className={`rounded-md px-4 py-2 text-sm font-medium text-white ${
            saving ? 'cursor-wait bg-blue-400' : 'bg-ui-primary hover:bg-ui-primary-hover'
          }`}
          onClick={handleSave}
          disabled={busy}
        >
          {saving ? zh('保存中...', 'Saving...') : zh('保存', 'Save')}
        </button>
      </div>
    </AppModal>
  )
}
