import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useRef, useState, useMemo, useCallback, useEffect } from 'react'
import { normalizeInitialViewMode } from '@/utils/config'
import { normalizeIdolProfileFilters, createDefaultIdolProfileFilters } from '@/constants/jav'
import { normalizeUrlStateFromStore } from '@/utils/urlState'
import useUrlStateSync from '@/navigation/useUrlStateSync'
import { buildVideoQueryLink, buildJavQueryLink } from '@/navigation/queryLinks'
import { applyPinnedFilterRoute } from '@/navigation/pinnedFilterRoutes'
import { reconcileTagPins } from '@/features/tags/tagFilterMutations'

export default function useLibraryRoute({ setJavSearchInput, setSearchInput, configLoaded }) {
  const {
    tags,
    config,
    viewMode,
    page,
    searchTerm,
    videoDirectoryId,
    videoSubdirectory,
    videoTempSort,
    selectedTags,
    randomMode,
    randomSeed,
    javTab,
    javPage,
    javSearchTerm,
    javIdolIds,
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
    javFavoriteGroupId,
    javTempSort,
    idolTempSort,
    javRandomMode,
    javRandomSeed,
    idolPage,
    idolFavoriteGroupId,
    idolProfileFilters,
    studioFavoriteGroupId,
    seriesFavoriteGroupId,
    studioPage,
    seriesPage,
    setSelectedTags,
    pinnedFilters,
    tagMutationVersion,
  } = useStore(
    useShallow((state) => ({
      tags: state.tags,
      config: state.config,
      viewMode: state.viewMode,
      page: state.page,
      searchTerm: state.searchTerm,
      videoDirectoryId: state.videoDirectoryId,
      videoSubdirectory: state.videoSubdirectory,
      videoTempSort: state.videoTempSort,
      selectedTags: state.selectedTags,
      randomMode: state.randomMode,
      randomSeed: state.randomSeed,
      javTab: state.javTab,
      javPage: state.javPage,
      javSearchTerm: state.javSearchTerm,
      javIdolIds: state.javIdolIds,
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
      javFavoriteGroupId: state.javFavoriteGroupId,
      javTempSort: state.javTempSort,
      idolTempSort: state.idolTempSort,
      javRandomMode: state.javRandomMode,
      javRandomSeed: state.javRandomSeed,
      idolPage: state.idolPage,
      idolFavoriteGroupId: state.idolFavoriteGroupId,
      idolProfileFilters: state.idolProfileFilters,
      studioFavoriteGroupId: state.studioFavoriteGroupId,
      seriesFavoriteGroupId: state.seriesFavoriteGroupId,
      studioPage: state.studioPage,
      seriesPage: state.seriesPage,
      setSelectedTags: state.setSelectedTags,
      pinnedFilters: state.pinnedFilters,
      tagMutationVersion: state.tagFilterMutations.length,
    }))
  )
  const pendingVideoTagIdsRef = useRef(null)

  const [hydrated, setHydrated] = useState(false)

  const tagsByName = useMemo(() => new Map(tags.map((t) => [t.name, t.id])), [tags])

  const initialViewMode = normalizeInitialViewMode(config?.initial_view_mode)

  const mapTagIdsToNames = useCallback(
    (ids) => {
      if (!Array.isArray(ids) || ids.length === 0) return []
      const idSet = new Set(ids)
      return tags.filter((t) => idSet.has(t.id)).map((t) => t.name)
    },
    [tags]
  )

  const applyUrlState = useCallback(
    (parsed, { pinnedFilters: historyPins } = {}) => {
      const mapTagIdsToNamesFromStore = (ids) => {
        if (!Array.isArray(ids) || ids.length === 0) return []
        const { tags: storeTags } = useStore.getState()
        const idSet = new Set(ids)
        return (storeTags || []).filter((t) => idSet.has(t.id)).map((t) => t.name)
      }
      if (parsed.view === 'jav') {
        const { jav } = parsed
        const current = useStore.getState()
        const sameIdolFavoriteGroup =
          jav.tab === 'idol' &&
          Number(jav.favoriteGroupId || 0) > 0 &&
          current.javTab === 'idol' &&
          Number(current.idolFavoriteGroupId || 0) === Number(jav.favoriteGroupId || 0)
        useStore.setState({
          ...(historyPins ? { pinnedFilters: historyPins } : {}),
          viewMode: 'jav',
          videoTempSort: '',
          javTab: jav.tab,
          javRandomMode: jav.tab === 'list' ? jav.random : false,
          javRandomSeed: jav.tab === 'list' && jav.random ? jav.seed : null,
          javSearchTerm: jav.search,
          javIdolIds: jav.tab === 'list' ? jav.idolIds : [],
          javTags: jav.tab === 'list' ? jav.tagIds : [],
          javStudioId: jav.tab === 'list' ? jav.studioId : null,
          javStudioName:
            jav.tab === 'list' && jav.studioId !== null && jav.studioId !== undefined
              ? jav.studioName
              : '',
          javSeriesId: jav.tab === 'list' ? jav.seriesId : null,
          javSeriesName: jav.tab === 'list' && jav.seriesId ? jav.seriesName : '',
          javPrefix: jav.tab === 'list' ? jav.prefix : '',
          javSoloOnly: jav.tab === 'list' ? jav.soloOnly : false,
          javActorCounts: jav.tab === 'list' ? jav.actorCounts : [],
          javMovieType: jav.tab === 'list' ? jav.movieType : '',
          javFavoriteRatingEnabled: jav.tab === 'list' ? jav.favoriteRatingEnabled : false,
          javFavoriteRatingMin: jav.tab === 'list' ? jav.favoriteRatingMin : 0.5,
          javFavoriteRatingMax: jav.tab === 'list' ? jav.favoriteRatingMax : 5,
          javFavoriteGroupId: jav.tab === 'list' ? jav.favoriteGroupId : null,
          javPage: jav.random ? 1 : jav.page,
          idolPage: jav.tab === 'idol' ? jav.page : 1,
          idolFavoriteGroupId: jav.tab === 'idol' ? jav.favoriteGroupId : null,
          idolProfileFilters:
            jav.tab === 'idol'
              ? normalizeIdolProfileFilters(jav.idolProfileFilters)
              : createDefaultIdolProfileFilters(),
          studioPage: jav.tab === 'studio' ? jav.page : 1,
          studioFavoriteGroupId: jav.tab === 'studio' ? jav.favoriteGroupId : null,
          seriesPage: jav.tab === 'series' ? jav.page : 1,
          seriesFavoriteGroupId: jav.tab === 'series' ? jav.favoriteGroupId : null,
          javTempSort: jav.tab !== 'list' || jav.random ? '' : jav.tempSort,
          idolTempSort:
            jav.tab === 'idol' && (!jav.favoriteGroupId || sameIdolFavoriteGroup || jav.tempSort)
              ? jav.tempSort
              : '',
        })
        setJavSearchInput(jav.search)
        if (jav.tab === 'list' && jav.random) {
          useStore.getState().loadJavRandom(jav.seed ?? undefined)
        }
        setHydrated(true)
        return
      }

      const { video } = parsed
      useStore.setState({
        ...(historyPins ? { pinnedFilters: historyPins } : {}),
        viewMode: 'video',
        javTempSort: '',
        idolTempSort: '',
        videoTempSort: video.random ? '' : video.tempSort,
        randomMode: video.random,
        randomSeed: video.random ? video.seed : null,
        searchTerm: video.search,
        videoDirectoryId: video.directoryId,
        videoSubdirectory: video.directoryId ? video.subdirectory : '',
        page: video.random ? 1 : video.page,
      })
      setSearchInput(video.search)
      pendingVideoTagIdsRef.current = null
      const names = mapTagIdsToNamesFromStore(video.tagIds)
      if (names.length || video.tagIds.length === 0) {
        useStore.getState().setSelectedTags(names, { resetPage: false, preserveTempSort: true })
      } else {
        pendingVideoTagIdsRef.current = video.tagIds
      }
      if (video.random) {
        useStore.getState().loadRandom(video.seed ?? undefined)
      }
      setHydrated(true)
    },
    [setJavSearchInput, setSearchInput]
  )

  const currentUrlState = useMemo(
    () =>
      normalizeUrlStateFromStore(
        {
          viewMode,
          page,
          searchTerm,
          videoDirectoryId,
          videoSubdirectory,
          videoTempSort,
          selectedTags,
          randomMode,
          randomSeed,
          javTab,
          javPage,
          javSearchTerm,
          javIdolIds,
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
          javFavoriteGroupId,
          javTempSort,
          idolTempSort,
          javRandomMode,
          javRandomSeed,
          idolPage,
          idolFavoriteGroupId,
          idolProfileFilters,
          studioFavoriteGroupId,
          seriesFavoriteGroupId,
          studioPage,
          seriesPage,
        },
        tagsByName
      ),
    [
      idolFavoriteGroupId,
      idolProfileFilters,
      idolTempSort,
      javFavoriteGroupId,
      idolPage,
      studioPage,
      seriesPage,
      javIdolIds,
      javStudioId,
      javSeriesId,
      javPrefix,
      javSoloOnly,
      javActorCounts,
      javMovieType,
      javFavoriteRatingEnabled,
      javFavoriteRatingMin,
      javFavoriteRatingMax,
      studioFavoriteGroupId,
      seriesFavoriteGroupId,
      javPage,
      javRandomMode,
      javRandomSeed,
      javSearchTerm,
      javTempSort,
      javTab,
      javTags,
      page,
      randomMode,
      randomSeed,
      searchTerm,
      videoDirectoryId,
      videoSubdirectory,
      selectedTags,
      videoTempSort,
      tagsByName,
      viewMode,
      javStudioName,
      javSeriesName,
    ]
  )

  const handleParsedUrlView = useCallback((parsedView) => {
    useStore.setState({ viewMode: parsedView === 'jav' ? 'jav' : 'video' })
  }, [])

  const resolveUrlState = useCallback(
    (parsed, { pinnedFilters: historyPins } = {}) =>
      applyPinnedFilterRoute(parsed, {
        ...useStore.getState(),
        ...(historyPins ? { pinnedFilters: historyPins } : {}),
      }),
    []
  )

  const resolveHistoryPins = useCallback(
    (pins, version = 0) =>
      reconcileTagPins(pins, useStore.getState().tagFilterMutations.slice(version)),
    []
  )

  const {
    javDetailId,
    javDetailItem,
    javDetailState,
    cacheJavDetail,
    openJavDetail,
    closeJavDetail,
    saveJavDetailState,
    navigateFromJavDetail,
    studioDetailId,
    studioDetailKey,
    studioDetailState,
    studioDetailItem,
    cacheStudioDetail,
    openStudioDetail,
    closeStudioDetail,
    saveStudioDetailState,
    navigateFromStudioDetail,
    browserNavigation,
    handleBrowserBack,
    handleBrowserForward,
    pathname,
    pendingScrollRestoreRef,
    saveScrollBeforeUrlStateChange,
    schedulePendingScrollRestore,
    switchLibraryTab,
  } = useUrlStateSync({
    applyUrlState,
    resolveUrlState,
    pinnedFilters,
    resolveHistoryPins,
    tagMutationVersion,
    configLoaded,
    currentUrlState,
    hydrated,
    initialViewMode,
    onParsedView: handleParsedUrlView,
  })

  const buildVideoUrl = useCallback(
    (options = {}) => buildVideoQueryLink(useStore.getState(), options, pathname),
    [pathname]
  )

  const buildJavUrl = useCallback(
    (options = {}) => buildJavQueryLink(useStore.getState(), options, pathname),
    [pathname]
  )

  useEffect(() => {
    if (!pendingVideoTagIdsRef.current || !tags.length) return
    const names = mapTagIdsToNames(pendingVideoTagIdsRef.current)
    setSelectedTags(names, { resetPage: false, preserveTempSort: true })
    pendingVideoTagIdsRef.current = null
  }, [mapTagIdsToNames, setSelectedTags, tags])
  return {
    hydrated,
    javDetailId,
    javDetailItem,
    javDetailState,
    cacheJavDetail,
    openJavDetail,
    closeJavDetail,
    saveJavDetailState,
    navigateFromJavDetail,
    studioDetailId,
    studioDetailKey,
    studioDetailState,
    studioDetailItem,
    cacheStudioDetail,
    openStudioDetail,
    closeStudioDetail,
    saveStudioDetailState,
    navigateFromStudioDetail,
    browserNavigation,
    handleBrowserBack,
    handleBrowserForward,
    pendingScrollRestoreRef,
    saveScrollBeforeUrlStateChange,
    schedulePendingScrollRestore,
    switchLibraryTab,
    buildVideoUrl,
    buildJavUrl,
  }
}
