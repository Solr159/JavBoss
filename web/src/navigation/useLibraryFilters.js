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
import { javFilterItems } from '@/features/jav/filterItems'
import { javListFields } from '@/navigation/queryState'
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
    javTab,
    javIdolIds,
    videoTagIds,
    randomMode,
    javList,
  } = useStore(
    useShallow((state) => ({
      searchTerm: state.searchTerm,
      javSearchTerm: state.javSearchTerm,
      javTagOptions: state.javTagOptions,
      config: state.config,
      javTab: state.javTab,
      javIdolIds: state.javIdolIds,
      videoTagIds: state.videoTagIds,
      randomMode: state.randomMode,
      javList: state.navigation.pages['jav-list'],
    }))
  )
  const favoriteFilter = favoriteGroupFilters[javTab]
  const favoriteGroupName = useStore(
    (state) =>
      state.favoriteGroupsByType.jav?.find((group) => Number(group.id) === javList.favoriteGroupId)
        ?.name
  )
  const videoTags = useStore((state) => state.tags)
  const idols = useStore((state) => state.entities.idol)
  const studio = useStore((state) => state.entities.studio[javList.studioId])
  const series = useStore((state) => state.entities.series[javList.seriesId])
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

  const javIdolFilterOptions = useMemo(() => Object.values(idols), [idols])

  useEffect(() => {
    if (!isJavMode || javTab !== 'list' || javIdolIds.length === 0) return undefined
    const missingIds = javIdolIds
      .map((id) => Number(id))
      .filter((id) => Number.isFinite(id) && id > 0 && !idols[id]?.name)
    if (missingIds.length === 0) return undefined

    let cancelled = false
    const started = useStore.getState().entities
    resolveJavIdols(missingIds)
      .then((items) => {
        if (cancelled) return
        if (items?.length) useStore.getState().acceptMediaResponse('idol', items, started)
      })
      .catch((err) => {
        console.warn('resolve jav idol names failed', err)
      })

    return () => {
      cancelled = true
    }
  }, [isJavMode, javTab, javIdolIds, idols, directoryStateKey])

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

    return javFilterItems(javList, {
      config,
      idols,
      tagNames: javTagNameMap,
      studio,
      series,
      favoriteGroupName,
    }).map(({ key, label, clear }) => ({
      key,
      label,
      onRemove: () => {
        if (key === 'jav-search') setJavSearchInput('')
        updateJavFilters(clear)
      },
    }))
  }, [
    favoriteGroupName,
    config,
    series,
    studio,
    isJavMode,
    javList,
    idols,
    javTab,
    javTagNameMap,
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

  const handleApplyJavPreset = (query) => {
    saveScrollBeforeUrlStateChange()
    useStore
      .getState()
      .updateQuery(javListFields(query), { resetPins: true, scroll: { x: 0, y: 0 } })
    setJavSearchInput(query.search)
  }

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
    handleApplyJavPreset,
  }
}
