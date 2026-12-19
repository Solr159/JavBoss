import { javFilterParams, updateJavItem, updateJavMetadataBatch } from '@/features/jav/api'
import { javQuery, javQueryKey } from '@/query/listQueries'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import { mergeJavItem, mergeJavIdol } from '@/features/jav/entityUpdates'
import {
  JAV_PAGE_SIZE,
  JAV_GRID_COLUMNS_AUTO,
  JAV_TITLE_MAX_ROWS_DEFAULT,
  JAV_IDOL_TAG_MAX_ROWS_DEFAULT,
  JAV_TAG_MAX_ROWS_DEFAULT,
  normalizeSeed,
  generateSeed,
} from '@/state/model'
import { defaultJavListFields } from '@/navigation/queryState'
import { normalizeJavSort } from '@/constants/jav'

export function createJavSlice({ set, get, lists }) {
  return {
    javVideoDeletions: {},
    removeJavVideos: (id, videoIds) => {
      const removedVideos = new Set(videoIds.map(Number))
      get().invalidateFavoriteRequests()
      set((state) => {
        const selectedVideoIds = new Set(state.selectedVideoIds)
        const selectedVideoMeta = { ...state.selectedVideoMeta }
        for (const [key, meta] of Object.entries(selectedVideoMeta)) {
          if (removedVideos.has(Number(meta.video_id))) {
            selectedVideoIds.delete(key)
            delete selectedVideoMeta[key]
          }
        }
        return {
          javVideoDeletions: {
            ...state.javVideoDeletions,
            [id]: [...(state.javVideoDeletions[id] || []), ...removedVideos],
          },
          selectedVideoIds,
          selectedVideoMeta,
        }
      })
      const refreshed = Object.entries(lists).map(([name, list]) =>
        list.reconcile(
          name === 'jav'
            ? (item) => Number(item.id) === Number(id)
            : name === 'video'
              ? (video) => removedVideos.has(Number(video.id))
              : undefined
        )
      )
      void get().loadJavTags({ force: true })
      void get().loadTags({ force: true })
      void get().loadJavFavoriteGroups('jav', { force: true })
      return Promise.all(refreshed)
    },
    saveJavMetadataBatch: async (ids, changes) => {
      const result = await updateJavMetadataBatch(ids, changes)
      await Promise.all(
        Object.values(lists).map((list) => list.reconcile(undefined, { silent: true }))
      )
      return result
    },
    saveJavItem: async (id, payload) => {
      const state = get()
      const filters = javFilterParams(javQuery(state)).toString()
      const { matches_filter: matches, ...updated } = await updateJavItem(id, payload, filters)
      const current = get()
      const sameList = javQueryKey(state) === javQueryKey(current)
      const remove = sameList && matches === false
      if (sameList && (!filters || matches === true)) {
        // The save response is a complete record. Cleared associations may be omitted.
        set({ javItems: current.javItems.map((item) => (item.id === updated.id ? updated : item)) })
      }
      void lists.jav.reconcile(remove ? (item) => item.id === updated.id : undefined, {
        silent: true,
        // Refill the original waterfall range even if the edit removed a card.
        range: current.javItems.length,
      })
      return updated
    },
    patchJavItem: (updated) =>
      set((state) => ({ javItems: mergeJavItem(state.javItems, updated) })),
    patchJavIdol: (updated) =>
      set((state) => ({
        javItems: mergeJavIdol(state.javItems, updated),
        javResolvedIdols: state.javResolvedIdols[updated?.id]
          ? {
              ...state.javResolvedIdols,
              [updated.id]: { ...state.javResolvedIdols[updated.id], ...updated },
            }
          : state.javResolvedIdols,
      })),
    setJavError: (message) => set({ javError: message }),
    videoHideJav: false,
    javSort: 'recent',
    javSortRules: [],
    javTempSort: '',
    javRandomMode: false,
    javRandomSeed: null,
    javPage: 1,
    javPageSize: JAV_PAGE_SIZE,
    javGridColumns: JAV_GRID_COLUMNS_AUTO,
    javTitleMaxRows: JAV_TITLE_MAX_ROWS_DEFAULT,
    javIdolTagMaxRows: JAV_IDOL_TAG_MAX_ROWS_DEFAULT,
    javTagMaxRows: JAV_TAG_MAX_ROWS_DEFAULT,
    setJavGridColumns: (columns) => {
      const n = Math.floor(Number(columns))
      const next = Number.isFinite(n) && n > 0 ? Math.min(n, 12) : JAV_GRID_COLUMNS_AUTO
      set({ javGridColumns: next })
    },
    setJavPageSize: (size) => {
      const next = Math.max(1, Math.floor(Number(size) || JAV_PAGE_SIZE))
      set({
        javPageSize: next,
        javTempSort: '',
        javRandomMode: false,
        javRandomSeed: null,
        javPage: 1,
      })
    },
    javSearchTerm: '',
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
    javItems: [],
    javTotal: 0,
    javLoading: false,
    javLoadingMore: false,
    javError: null,
    javResolvedIdols: {},
    selectJavSidebarIdol: ({ id, name, chinese_name }) =>
      set((state) => ({
        javResolvedIdols: { ...state.javResolvedIdols, [id]: { id, name, chinese_name } },
        ...defaultJavListFields,
        javIdolIds: [id],
      })),
    selectJavIdol: (id) =>
      set({
        viewMode: 'jav',
        videoTempSort: '',
        javTab: 'list',
        javTempSort: '',
        idolTempSort: '',
        javRandomMode: false,
        javRandomSeed: null,
        javIdolIds: [id],
        javPrefix: '',
        javTags: [],
        javStudioId: null,
        javStudioName: '',
        javSeriesId: null,
        javSeriesName: '',
        javSoloOnly: false,
        javActorCounts: [],
        javMovieType: '',
        javFavoriteRatingEnabled: false,
        javFavoriteRatingMin: 0.5,
        javFavoriteRatingMax: 5,
        idolFavoriteGroupId: null,
        javSearchTerm: '',
        javPage: 1,
        idolPage: 1,
        studioPage: 1,
        seriesPage: 1,
      }),
    setJavSort: (order) => {
      const normalized = normalizeJavSort(order)
      set({
        javSort: normalized,
        javTempSort: '',
        javRandomMode: false,
        javRandomSeed: null,
        javPage: 1,
      })
    },
    setJavTempSort: (order) => {
      const normalized = normalizeJavSort(order, '')
      set({ javTempSort: normalized, javRandomMode: false, javRandomSeed: null, javPage: 1 })
    },
    clearJavRandom: () => set({ javTempSort: '', javRandomMode: false, javRandomSeed: null }),
    setJavIdolIds: (idolIds) => {
      const clean = Array.from(
        new Set(
          (idolIds || [])
            .map((id) => Number.parseInt(String(id), 10))
            .filter((id) => Number.isFinite(id) && id > 0)
        )
      )
      set({
        javIdolIds: clean,
        javStudioId: null,
        javStudioName: '',
        javSeriesId: null,
        javSeriesName: '',
        javPrefix: '',
        javTempSort: '',
        javPage: 1,
      })
    },
    setJavTags: (tags) => {
      const clean = Array.from(
        new Set(
          (tags || [])
            .map((t) => Number.parseInt(String(t), 10))
            .filter((id) => Number.isFinite(id) && id > 0)
        )
      )
      set({
        javTags: clean,
        javStudioId: null,
        javStudioName: '',
        javSeriesId: null,
        javSeriesName: '',
        javPrefix: '',
        javTempSort: '',
        javPage: 1,
      })
    },
    setJavStudio: (studio) => {
      const id = Number(studio?.id)
      if (!Number.isFinite(id) || id <= 0) {
        set({ javStudioId: null, javStudioName: '', javPage: 1 })
        return
      }
      set({
        javStudioId: id,
        javStudioName: String(studio?.name || '').trim(),
        javSeriesId: null,
        javSeriesName: '',
        javPrefix: '',
        javSoloOnly: false,
        javActorCounts: [],
        javMovieType: '',
        javIdolIds: [],
        javTags: [],
        javTempSort: '',
        javRandomMode: false,
        javRandomSeed: null,
        javPage: 1,
      })
    },
    setJavSeries: (series) => {
      const id = Number(series?.id)
      if (!Number.isFinite(id) || id <= 0) {
        set({ javSeriesId: null, javSeriesName: '', javPage: 1 })
        return
      }
      set({
        javSeriesId: id,
        javSeriesName: getSeriesDisplayName(series, preferChineseSeries(get().config)),
        javSoloOnly: false,
        javActorCounts: [],
        javMovieType: '',
        javStudioId: null,
        javStudioName: '',
        javPrefix: '',
        javIdolIds: [],
        javTags: [],
        javTempSort: '',
        javRandomMode: false,
        javRandomSeed: null,
        javPage: 1,
      })
    },
    setJavPage: (p) => {
      const state = get()
      set({ javPage: state.javRandomMode ? 1 : p })
    },
    setJavSearchTerm: (value, options = {}) => {
      const { resetPage = true } = options
      const trimmed = (value || '').trim()
      const state = get()
      if (trimmed === state.javSearchTerm) {
        if (resetPage && state.javPage !== 1) {
          set({
            javTempSort: '',
            idolTempSort: '',
            javPage: 1,
            idolPage: 1,
            studioPage: 1,
            seriesPage: 1,
          })
        }
        return
      }
      const next = { javSearchTerm: trimmed, javTempSort: '', idolTempSort: '' }
      if (resetPage) {
        next.javPage = 1
        next.idolPage = 1
        next.studioPage = 1
        next.seriesPage = 1
      }
      set(next)
    },
    loadJavs: lists.jav.load,
    loadMoreJavs: lists.jav.loadMore,
    loadJavRandom: async (seed) => {
      const nextSeed = normalizeSeed(seed) ?? generateSeed()
      set({ javTempSort: '', javRandomMode: true, javRandomSeed: nextSeed, javPage: 1 })
    },
  }
}
