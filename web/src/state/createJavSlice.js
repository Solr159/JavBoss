import { entityBatch, withoutLocations } from '@/state/entities/library'
import {
  javFilterParams,
  deleteJavVideos,
  updateJavItem,
  updateJavMetadataBatch,
} from '@/features/jav/api'
import { directoryScopeKey, javQuery, javQueryKey } from '@/query/listQueries'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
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
  function selectJavs(items, entities = get().entities) {
    const selectedJavItems = new Map(get().selectedJavItems)
    for (const item of items) if (Number(item?.id) > 0) selectedJavItems.set(Number(item.id), item)
    set({ selectedJavItems, entities })
    return items.length
  }
  function deselectJavs(items) {
    const selectedJavItems = new Map(get().selectedJavItems)
    for (const item of items) selectedJavItems.delete(Number(item.id))
    set({ selectedJavItems })
  }
  return {
    selectedJavItems: new Map(),
    selectJavs,
    deselectJavs,
    clearJavSelection: () => set({ selectedJavItems: new Map() }),
    toggleSelectJav: (item) => {
      if (get().selectedJavItems.has(Number(item.id))) deselectJavs([item])
      else selectJavs([item])
    },
    selectAllJavs: () => lists.jav.readAll(selectJavs, { index: true }),
    deselectAllJavs: () => lists.jav.readAll(deselectJavs),
    playAllJavs: (play) => lists.jav.readAll(play),
    javVideoDeletions: {},
    deleteJavVideos: async (id) => {
      const result = await deleteJavVideos(id)
      void get().removeJavVideos(id, result.video_ids || [])
      return result
    },
    removeJavVideos: (id, videoIds) => {
      const removedVideos = new Set(videoIds.map(Number))
      set((state) => {
        const selectedJavItems = new Map(state.selectedJavItems)
        selectedJavItems.delete(Number(id))
        const selectedVideoIds = new Set(state.selectedVideoIds)
        const selectedVideoMeta = { ...state.selectedVideoMeta }
        for (const [key, meta] of Object.entries(selectedVideoMeta)) {
          if (removedVideos.has(Number(meta.video_id))) {
            selectedVideoIds.delete(key)
            delete selectedVideoMeta[key]
          }
        }
        return {
          selectedJavItems,
          javVideoDeletions: {
            ...state.javVideoDeletions,
            [id]: [...(state.javVideoDeletions[id] || []), ...removedVideos],
          },
          entities: withoutLocations(state.entities, (loc) => removedVideos.has(loc.video_id)),
          selectedVideoIds,
          selectedVideoMeta,
        }
      })
      return get().reconcileMedia('library', {
        silent: false,
        remove: {
          jav: (item) => Number(item.id) === Number(id),
          video: (video) => removedVideos.has(Number(video.id)),
        },
      })
    },
    saveJavMetadataBatch: async (ids, changes) => {
      const result = await updateJavMetadataBatch(ids, changes)
      await get().reconcileMedia('library')
      return result
    },
    saveJavItem: async (id, payload) => {
      const state = get()
      const filters = javFilterParams(javQuery(state)).toString()
      const { matches_filter: matches, ...updated } = await updateJavItem(id, payload, filters)
      const current = get()
      const sameList = javQueryKey(state) === javQueryKey(current)
      const remove = sameList && matches === false
      const sameScope = directoryScopeKey(state) === directoryScopeKey(current)
      if (sameScope) {
        // The save owns the work, not the file list or concurrent edits to related records.
        const started = { ...state.entities, jav: current.entities.jav }
        current.acceptMediaResponse('jav', [{ ...updated, videos: undefined }], started)
      }
      const changedRelations = [
        'idol_ids',
        'studio_name',
        'series_name',
        'studio_id',
        'series_id',
        'no_series',
        'is_uncensored',
        'code',
      ].some((key) => Object.hasOwn(payload, key))
      if (Object.hasOwn(payload, 'tag_ids') || Object.hasOwn(payload, 'scraped_tag_ids'))
        void get().loadJavTags({ force: true })
      void current.reconcileMedia(changedRelations || !sameScope ? 'metadata' : 'jav', {
        remove: { jav: remove ? (item) => item.id === updated.id : undefined },
        ranges: { jav: current.javItems.length },
      })
      return updated
    },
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
    selectJavSidebarIdol: (idol) =>
      set((state) => {
        const batch = entityBatch(state.entities)
        if (!state.entities.idol[idol.id]?.name) batch.ingest('idol', idol)
        return { entities: batch.entities, ...defaultJavListFields, javIdolIds: [idol.id] }
      }),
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
