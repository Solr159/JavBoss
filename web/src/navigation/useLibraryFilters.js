import { favoriteGroupFilters } from '@/features/favorites/filterState'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useCallback, useEffect, useMemo } from 'react'
import { withJavTagDisplayName } from '@/utils/javTag'
import { configFlag } from '@/utils/config'
import { resolveJavIdols } from '@/features/jav/api'
import { generateRandomSeed } from '@/utils/urlState'
import {
  IDOL_PROFILE_FILTER_DEFINITIONS,
  UNKNOWN_SERIES_ID,
  normalizeIdolProfileFilters,
  normalizeJavActorCounts,
  normalizeJavMovieType,
  createDefaultIdolProfileFilters,
} from '@/constants/jav'
import { zh } from '@/utils/i18n'
import { getIdolDisplayName } from '@/utils/javIdol'
import { filterPinScope } from '@/state/pinnedFilters'

export default function useLibraryFilters({
  saveScrollBeforeUrlStateChange,
  setSearchInput,
  setJavSearchInput,
  directoryStateKey,
  isJavMode,
  buildVideoUrl,
  searchInput,
  buildJavUrl,
  javSearchInput,
  setJavQueryEditorOpen,
}) {
  const {
    searchTerm,
    javSearchTerm,
    javTagOptions,
    config,
    idolItems,
    seriesItems,
    javItems,
    javTab,
    javIdolIds,
    videoTagIds,
    randomMode,
    javTags,
    javStudioId,
    javStudioName,
    javSeriesId,
    javSeriesName,
    javPrefix,
    javSoloOnly,
    javActorCounts,
    javMovieType,
    javFavoriteRatingEnabled,
    javFavoriteRatingMin,
    javFavoriteRatingMax,
    javRandomMode,
  } = useStore(
    useShallow((state) => ({
      searchTerm: state.searchTerm,
      javSearchTerm: state.javSearchTerm,
      javTagOptions: state.javTagOptions,
      config: state.config,
      idolItems: state.idolItems,
      seriesItems: state.seriesItems,
      javItems: state.javItems,
      javTab: state.javTab,
      javIdolIds: state.javIdolIds,
      videoTagIds: state.videoTagIds,
      randomMode: state.randomMode,
      javTags: state.javTags,
      javStudioId: state.javStudioId,
      javStudioName: state.javStudioName,
      javSeriesId: state.javSeriesId,
      javSeriesName: state.javSeriesName,
      javPrefix: state.javPrefix,
      javSoloOnly: state.javSoloOnly,
      javActorCounts: state.javActorCounts,
      javMovieType: state.javMovieType,
      javFavoriteRatingEnabled: state.javFavoriteRatingEnabled,
      javFavoriteRatingMin: state.javFavoriteRatingMin,
      javFavoriteRatingMax: state.javFavoriteRatingMax,
      javRandomMode: state.javRandomMode,
    }))
  )
  const favoriteFilter = favoriteGroupFilters[javTab]
  const { favoriteGroupId, favoriteGroupName } = useStore(
    useShallow((state) => {
      const filter = favoriteGroupFilters[state.javTab]
      const id = filter ? state[filter.field] : null
      return {
        favoriteGroupId: id,
        favoriteGroupName: filter
          ? state.favoriteGroupsByType[filter.type]?.find((group) => Number(group.id) === id)?.name
          : '',
      }
    })
  )
  const videoTags = useStore((state) => state.tags)
  const javResolvedIdols = useStore((state) => state.javResolvedIdols)
  const pinnedFilters = useStore((state) => state.pinnedFilters[filterPinScope(state)])
  const toggleFilterPin = useStore((state) => state.toggleFilterPin)

  const handleVideoTagClick = useCallback(
    (name) => {
      if (!name) return
      saveScrollBeforeUrlStateChange()
      useStore.getState().updateQuery({
        searchTerm: '',
        videoTagIds: [name],
        videoTempSort: '',
        randomMode: false,
        page: 1,
      })
    },
    [saveScrollBeforeUrlStateChange]
  )

  const applyJavTagFilter = useCallback(
    (tagIds, { reset = false } = {}) => {
      const clean = Array.from(
        new Set(
          (tagIds || [])
            .map((id) => Number.parseInt(String(id), 10))
            .filter((value) => Number.isFinite(value) && value > 0)
        )
      )
      saveScrollBeforeUrlStateChange()
      useStore.getState().applyFilterSelection(
        {
          viewMode: 'jav',
          videoTempSort: '',
          javTab: 'list',
          ...(reset ? { javFavoriteGroupId: null } : {}),
          javTempSort: '',
          idolTempSort: '',
          javRandomMode: false,
          javRandomSeed: null,
          javIdolIds: [],
          javStudioId: null,
          javStudioName: '',
          javSeriesId: null,
          javSeriesName: '',
          javPrefix: '',
          javSoloOnly: false,
          javActorCounts: [],
          javMovieType: '',
          javFavoriteRatingEnabled: false,
          javFavoriteRatingMin: 0.5,
          javFavoriteRatingMax: 5,
          idolFavoriteGroupId: null,
          javTags: clean,
          javSearchTerm: '',
          javPage: 1,
          idolPage: 1,
          studioPage: 1,
          seriesPage: 1,
        },
        { resetPins: reset }
      )
    },
    [saveScrollBeforeUrlStateChange]
  )

  useEffect(() => {
    setSearchInput(searchTerm)
  }, [searchTerm, setSearchInput])

  useEffect(() => {
    setJavSearchInput(javSearchTerm)
  }, [javSearchTerm, setJavSearchInput])

  const displayJavTagOptions = useMemo(
    () =>
      (javTagOptions || []).map((tag) =>
        withJavTagDisplayName(tag, configFlag(config?.jav_tag_show_simplified))
      ),
    [config?.jav_tag_show_simplified, javTagOptions]
  )

  const javTagNameMap = useMemo(
    () => new Map(displayJavTagOptions.map((tag) => [tag.id, tag.name])),
    [displayJavTagOptions]
  )

  const javIdolOptionMap = useMemo(() => {
    const map = new Map()
    const addIdol = (idol) => {
      const id = Number(idol?.id)
      if (!Number.isFinite(id) || id <= 0 || map.has(id)) return
      map.set(id, idol)
    }
    Object.values(javResolvedIdols || {}).forEach(addIdol)
    ;(idolItems || []).forEach(addIdol)
    ;(javItems || []).forEach((item) => {
      ;(item?.idols || []).forEach(addIdol)
    })
    return map
  }, [idolItems, javItems, javResolvedIdols])

  const javIdolFilterOptions = useMemo(
    () => Array.from(javIdolOptionMap.values()),
    [javIdolOptionMap]
  )

  useEffect(() => {
    useStore.setState({ javResolvedIdols: {} })
  }, [directoryStateKey])

  useEffect(() => {
    if (!isJavMode || javTab !== 'list' || javIdolIds.length === 0) return undefined
    const missingIds = javIdolIds
      .map((id) => Number(id))
      .filter((id) => Number.isFinite(id) && id > 0 && !javIdolOptionMap.has(id))
    if (missingIds.length === 0) return undefined

    let cancelled = false
    resolveJavIdols(missingIds)
      .then((items) => {
        if (cancelled) return
        const loaded = {}
        for (const idol of items || []) {
          const id = Number(idol?.id)
          if (Number.isFinite(id) && id > 0) loaded[id] = idol
        }
        if (Object.keys(loaded).length > 0) {
          useStore.setState((state) => ({
            javResolvedIdols: { ...loaded, ...state.javResolvedIdols },
          }))
        }
      })
      .catch((err) => {
        console.warn('resolve jav idol names failed', err)
      })

    return () => {
      cancelled = true
    }
  }, [isJavMode, javTab, javIdolIds, javIdolOptionMap, directoryStateKey])

  const searchHref = buildVideoUrl({
    search: searchInput,
    page: 1,
    tempSort: '',
  })

  const javSearchHref = buildJavUrl({
    search: javSearchInput,
    page: 1,
    tab: javTab,
    tempSort: '',
  })

  const handleJavRandomClick = useCallback(() => {
    useStore.getState().updateQuery({
      viewMode: 'jav',
      javTab: 'list',
      videoTempSort: '',
      javTempSort: '',
      idolTempSort: '',
      javRandomMode: true,
      javRandomSeed: generateRandomSeed(),
      javPage: 1,
    })
  }, [])
  const handleVideoRandomClick = useCallback(() => {
    useStore.getState().updateQuery({
      viewMode: 'video',
      videoTempSort: '',
      randomMode: true,
      randomSeed: generateRandomSeed(),
      page: 1,
    })
  }, [])

  const updateVideoFilters = useCallback(
    (updates) => {
      saveScrollBeforeUrlStateChange()
      useStore.getState().updateQuery({
        videoTempSort: '',
        page: 1,
        ...updates,
      })
    },
    [saveScrollBeforeUrlStateChange]
  )

  const updateJavFilters = useCallback(
    (updates) => {
      saveScrollBeforeUrlStateChange()
      useStore.getState().updateQuery({
        javTempSort: '',
        idolTempSort: '',
        javPage: 1,
        ...updates,
      })
    },
    [saveScrollBeforeUrlStateChange]
  )

  const handleFavoriteRatingEnabledChange = useCallback(
    (enabled) => {
      updateJavFilters({ javFavoriteRatingEnabled: Boolean(enabled) })
    },
    [updateJavFilters]
  )

  const handleFavoriteRatingRangeChange = useCallback(
    (range) => {
      if (!Array.isArray(range) || range.length !== 2) return
      const min = Number(range[0])
      const max = Number(range[1])
      if (!Number.isFinite(min) || !Number.isFinite(max) || min > max) return
      updateJavFilters({
        javFavoriteRatingMin: min,
        javFavoriteRatingMax: max,
      })
    },
    [updateJavFilters]
  )

  const handleIdolProfileFilterChange = useCallback(
    (key, updates) => {
      if (!IDOL_PROFILE_FILTER_DEFINITIONS.some((definition) => definition.key === key)) return
      const current = normalizeIdolProfileFilters(useStore.getState().idolProfileFilters)
      const next = normalizeIdolProfileFilters({
        ...current,
        [key]: { ...current[key], ...(updates || {}) },
      })
      updateJavFilters({ idolProfileFilters: next, idolPage: 1 })
    },
    [updateJavFilters]
  )

  const activeFilterItems = useMemo(() => {
    if (!isJavMode) {
      const items = []
      const activeSearch = String(searchTerm || '').trim()
      if (activeSearch) {
        items.push({
          key: 'video-search',
          label: zh(`搜索: ${activeSearch}`, `Search: ${activeSearch}`),
          onRemove: () => {
            setSearchInput('')
            updateVideoFilters({ searchTerm: '' })
          },
        })
      }
      videoTagIds.forEach((id) => {
        const name = videoTags.find((tag) => tag.id === id)?.name || `#${id}`
        items.push({
          key: `video-tag-${id}`,
          label: zh(`标签: ${name}`, `Tag: ${name}`),
          onRemove: () =>
            updateVideoFilters({ videoTagIds: videoTagIds.filter((tag) => tag !== id) }),
        })
      })
      if (randomMode) {
        items.push({
          key: 'video-random',
          label: zh('随机', 'Random'),
          onRemove: () => updateVideoFilters({ randomMode: false, randomSeed: null }),
        })
      }
      return items
    }

    if (javTab !== 'list') return []

    const items = []
    if (favoriteFilter && favoriteGroupId) {
      const name = favoriteGroupName || `#${favoriteGroupId}`
      items.push({
        key: 'favorite-group',
        label: zh(`收藏夹: ${name}`, `Favorite group: ${name}`),
        onRemove: () =>
          updateJavFilters({ [favoriteFilter.field]: null, [favoriteFilter.page]: 1 }),
      })
    }
    const activeSearch = String(javSearchTerm || '').trim()
    if (activeSearch) {
      items.push({
        key: 'jav-search',
        label: zh(`搜索: ${activeSearch}`, `Search: ${activeSearch}`),
        onRemove: () => {
          setJavSearchInput('')
          updateJavFilters({ javSearchTerm: '' })
        },
      })
    }

    javIdolIds.forEach((id) => {
      const idol = javIdolOptionMap.get(Number(id))
      const name = idol
        ? getIdolDisplayName(idol, configFlag(config?.jav_idol_prefer_chinese_name))
        : `#${id}`
      items.push({
        key: `jav-idol-${id}`,
        label: zh(`女优: ${name}`, `Idol: ${name}`),
        onRemove: () =>
          updateJavFilters({
            javIdolIds: javIdolIds.filter((item) => Number(item) !== Number(id)),
          }),
      })
    })
    javTags.forEach((id) => {
      const name = javTagNameMap.get(id) || `#${id}`
      items.push({
        key: `jav-tag-${id}`,
        label: zh(`标签: ${name}`, `Tag: ${name}`),
        onRemove: () =>
          updateJavFilters({ javTags: javTags.filter((item) => Number(item) !== Number(id)) }),
      })
    })
    if (javStudioId !== null) {
      const name =
        javStudioName || (javStudioId === 0 ? zh('未知片商', 'Unknown studio') : `#${javStudioId}`)
      items.push({
        key: 'jav-studio',
        label: zh(`片商: ${name}`, `Studio: ${name}`),
        onRemove: () => updateJavFilters({ javStudioId: null, javStudioName: '' }),
      })
    }
    if (javSeriesId != null) {
      const series =
        seriesItems.find((item) => Number(item.id) === Number(javSeriesId)) ||
        javItems.find((item) => Number(item.series?.id) === Number(javSeriesId))?.series
      const name =
        javSeriesId === UNKNOWN_SERIES_ID
          ? zh('未知系列', 'Unknown series')
          : javSeriesId === 0
            ? zh('无系列', 'No series')
            : getSeriesDisplayName(series, preferChineseSeries(config)) ||
              javSeriesName ||
              `#${javSeriesId}`
      items.push({
        key: 'jav-series',
        label: zh(`系列: ${name}`, `Series: ${name}`),
        onRemove: () => updateJavFilters({ javSeriesId: null, javSeriesName: '' }),
      })
    }
    if (javPrefix) {
      items.push({
        key: 'jav-prefix',
        label: zh(`番号: ${javPrefix}`, `Code: ${javPrefix}`),
        onRemove: () => updateJavFilters({ javPrefix: '' }),
      })
    }
    if (javMovieType) {
      const labels = {
        censored: zh('有码', 'Censored'),
        uncensored: zh('无码', 'Uncensored'),
        unknown: zh('未知', 'Unknown'),
      }
      items.push({
        key: 'jav-movie-type',
        label: zh(`影片类型: ${labels[javMovieType]}`, `Movie type: ${labels[javMovieType]}`),
        onRemove: () => updateJavFilters({ javMovieType: '' }),
      })
    }
    if (javActorCounts?.length) {
      items.push({
        key: 'jav-actor-counts',
        label: zh(
          `女优数量: ${javActorCounts.map((count) => (count === 0 ? '无女优' : `${count} 人`)).join('、')}`,
          `Actress count: ${javActorCounts.map((count) => (count === 0 ? 'No actresses' : count)).join(', ')}`
        ),
        onRemove: () => updateJavFilters({ javActorCounts: [], javSoloOnly: false }),
      })
    } else if (javSoloOnly) {
      items.push({
        key: 'jav-solo',
        label: zh('单体作品', 'Solo works'),
        onRemove: () => updateJavFilters({ javSoloOnly: false }),
      })
    }
    if (javFavoriteRatingEnabled) {
      const formatRating = (value) => {
        const rating = Number(value)
        return Number.isInteger(rating) ? String(rating) : rating.toFixed(1)
      }
      const range = `${formatRating(javFavoriteRatingMin)}–${formatRating(javFavoriteRatingMax)}`
      items.push({
        key: 'jav-favorite-rating',
        label: zh(`喜爱度: ${range}`, `Favorite rating: ${range}`),
        onRemove: () => updateJavFilters({ javFavoriteRatingEnabled: false }),
      })
    }
    if (javRandomMode) {
      items.push({
        key: 'jav-random',
        label: zh('随机', 'Random'),
        onRemove: () => updateJavFilters({ javRandomMode: false, javRandomSeed: null }),
      })
    }
    return items
  }, [
    favoriteFilter,
    favoriteGroupId,
    favoriteGroupName,
    config,
    seriesItems,
    javItems,
    isJavMode,
    javFavoriteRatingEnabled,
    javFavoriteRatingMax,
    javFavoriteRatingMin,
    javIdolIds,
    javIdolOptionMap,
    javPrefix,
    javRandomMode,
    javSearchTerm,
    javSeriesId,
    javSeriesName,
    javSoloOnly,
    javActorCounts,
    javMovieType,
    javStudioId,
    javStudioName,
    javTab,
    javTagNameMap,
    javTags,
    randomMode,
    searchTerm,
    videoTagIds,
    videoTags,
    setJavSearchInput,
    setSearchInput,
    updateJavFilters,
    updateVideoFilters,
  ])

  const handleClearActiveFilters = useCallback(() => {
    if (!isJavMode) {
      updateVideoFilters({
        videoTagIds: [],
        searchTerm: '',
        randomMode: false,
        randomSeed: null,
      })
      setSearchInput(useStore.getState().searchTerm)
      return
    }
    const updates = {
      javSearchTerm: '',
      ...(favoriteFilter ? { [favoriteFilter.field]: null } : {}),
    }
    if (javTab === 'list') {
      Object.assign(updates, {
        javIdolIds: [],
        javTags: [],
        javStudioId: null,
        javStudioName: '',
        javSeriesId: null,
        javSeriesName: '',
        javPrefix: '',
        javSoloOnly: false,
        javActorCounts: [],
        javMovieType: '',
        javFavoriteRatingEnabled: false,
        javFavoriteRatingMin: 0.5,
        javFavoriteRatingMax: 5,
        javRandomMode: false,
        javRandomSeed: null,
      })
    } else if (javTab === 'idol') {
      Object.assign(updates, {
        idolPage: 1,
        idolProfileFilters: createDefaultIdolProfileFilters(),
      })
    } else if (javTab === 'studio') {
      Object.assign(updates, { studioPage: 1, studioMovieType: '' })
    } else {
      Object.assign(updates, { seriesPage: 1 })
    }
    updateJavFilters(updates)
    setJavSearchInput(useStore.getState().javSearchTerm)
  }, [
    favoriteFilter,
    isJavMode,
    javTab,
    setJavSearchInput,
    setSearchInput,
    updateJavFilters,
    updateVideoFilters,
  ])

  const submitSearch = (e) => {
    e?.preventDefault()
    const nextSearch = (searchInput || '').trim()
    useStore.getState().updateQuery({
      viewMode: 'video',
      searchTerm: nextSearch,
      videoTempSort: '',
      page: 1,
    })
  }

  const submitJavSearch = (e) => {
    e?.preventDefault()
    useStore.getState().updateQuery({
      viewMode: 'jav',
      videoTempSort: '',
      javTempSort: '',
      idolTempSort: '',
      javSearchTerm: (javSearchInput || '').trim(),
      javPage: 1,
      idolPage: 1,
      studioPage: 1,
      seriesPage: 1,
    })
  }

  const handleApplyJavTags = useCallback(
    (tagIds) => {
      saveScrollBeforeUrlStateChange()
      useStore.getState().updateQuery({
        javTags: [...new Set(tagIds.map(Number).filter((id) => Number.isFinite(id) && id > 0))],
        javPage: 1,
      })
    },
    [saveScrollBeforeUrlStateChange]
  )

  const handleApplyJavQuery = useCallback(
    (query) => {
      const nextSearch = String(query?.search || '').trim()
      const nextIdolIds = Array.from(
        new Set(
          (query?.idolIds || [])
            .map((id) => Number(id))
            .filter((id) => Number.isFinite(id) && id > 0)
        )
      )
      const nextTags = Array.from(
        new Set(
          (query?.tagIds || [])
            .map((id) => Number(id))
            .filter((id) => Number.isFinite(id) && id > 0)
        )
      )
      const nextStudioId = Number(query?.studio?.id)
      const hasStudio = Number.isFinite(nextStudioId) && nextStudioId >= 0
      const nextStudioName = hasStudio ? String(query?.studio?.name || '').trim() : ''
      const nextSeriesId = Number(query?.series?.id)
      const hasSeries = Number.isInteger(nextSeriesId) && nextSeriesId >= UNKNOWN_SERIES_ID
      const nextSeriesName = hasSeries
        ? getSeriesDisplayName(query?.series, preferChineseSeries(useStore.getState().config))
        : ''
      const nextPrefix = String(query?.prefix || '')
        .trim()
        .toUpperCase()
      const nextFavoriteRatingEnabled = Boolean(query?.favoriteRatingEnabled)
      const normalizeFavoriteRating = (value, fallback) => {
        const parsed = Number(value)
        if (!Number.isFinite(parsed)) return fallback
        return Math.min(5, Math.max(0.5, Math.round(parsed * 2) / 2))
      }
      let nextFavoriteRatingMin = normalizeFavoriteRating(query?.favoriteRatingMin, 0.5)
      let nextFavoriteRatingMax = normalizeFavoriteRating(query?.favoriteRatingMax, 5)
      if (nextFavoriteRatingMin > nextFavoriteRatingMax) {
        nextFavoriteRatingMin = 0.5
        nextFavoriteRatingMax = 5
      }
      saveScrollBeforeUrlStateChange()
      useStore.getState().updateQuery({
        viewMode: 'jav',
        videoTempSort: '',
        javTab: 'list',
        javTempSort: '',
        idolTempSort: '',
        javSearchTerm: nextSearch,
        javIdolIds: nextIdolIds,
        javTags: nextTags,
        javStudioId: hasStudio ? nextStudioId : null,
        javStudioName: nextStudioName,
        javSeriesId: hasSeries ? nextSeriesId : null,
        javSeriesName: nextSeriesName,
        javPrefix: nextPrefix,
        javSoloOnly: false,
        javActorCounts: normalizeJavActorCounts(query?.actorCounts),
        javMovieType: normalizeJavMovieType(query?.movieType),
        javFavoriteRatingEnabled: nextFavoriteRatingEnabled,
        javFavoriteRatingMin: nextFavoriteRatingMin,
        javFavoriteRatingMax: nextFavoriteRatingMax,
        idolFavoriteGroupId: null,
        javPage: 1,
        idolPage: 1,
        studioPage: 1,
        seriesPage: 1,
      })
      setJavSearchInput(useStore.getState().javSearchTerm)
      setJavQueryEditorOpen(false)
    },
    [saveScrollBeforeUrlStateChange, setJavQueryEditorOpen, setJavSearchInput]
  )
  return {
    handleVideoTagClick,
    handleApplyJavTags,
    applyJavTagFilter,
    displayJavTagOptions,
    javIdolFilterOptions,
    searchHref,
    javSearchHref,
    handleJavRandomClick,
    handleVideoRandomClick,
    handleFavoriteRatingEnabledChange,
    handleFavoriteRatingRangeChange,
    handleIdolProfileFilterChange,
    activeFilterItems: activeFilterItems.map((item) => ({
      ...item,
      pinned: Boolean(pinnedFilters?.[item.key]),
      onTogglePin: () => {
        toggleFilterPin(item.key)
        if (item.key === 'jav-search') setJavSearchInput(useStore.getState().javSearchTerm)
        if (item.key === 'video-search') setSearchInput(useStore.getState().searchTerm)
      },
      onRemove: pinnedFilters?.[item.key] ? undefined : item.onRemove,
    })),
    handleClearActiveFilters,
    submitSearch,
    submitJavSearch,
    handleApplyJavQuery,
  }
}
