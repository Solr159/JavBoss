import { updateVideoSubtitleSettings, updateVideoSubtitleSelection } from '@/features/playback/api'
import { withoutLocations, resolveEntity } from '@/state/entities/library'
import { updateVideoJavScrapeSettings, manualVideoJavScrape } from '@/features/jav/api'
import {
  deleteVideoScreenshot,
  resetVideoCover,
  updateVideoCover,
  updateVideoScrapeSettingsBatch,
  renameVideoLocation,
  deleteVideoLocation,
  deleteVideoLocationsBatch,
} from '@/features/video/api'
import { JAV_SCRAPE_OVERRIDE_SKIP, applyScrapeOverrideToVideo } from '@/features/video/scrapeModel'
import { VIDEO_PAGE_SIZE, videoSelectionKey, normalizeSeed, generateSeed } from '@/state/model'
import { normalizeVideoSort } from '@/constants/video'
import { videoQueryKey } from '@/query/listQueries'

export function createVideoSlice({ set, get, lists }) {
  function selectVideos(items, entities = get().entities) {
    const selectedVideoIds = new Set(get().selectedVideoIds)
    const selectedVideoMeta = { ...get().selectedVideoMeta }
    let count = 0
    for (const row of items) {
      const key = videoSelectionKey(row)
      if (!key || !(row.id > 0)) continue
      const video = resolveEntity(entities, 'video', row)
      selectedVideoIds.add(key)
      selectedVideoMeta[key] = {
        label: video.filename || video.path || '#' + video.id,
        video_id: video.id,
        location_id: video.location_id || null,
        jav_id: video.jav_id || null,
        jav_code: video.jav?.code || video.locations?.[0]?.jav?.code || '',
      }
      count++
    }
    if (count) set({ entities, selectedVideoIds, selectedVideoMeta })
    return count
  }
  function deselectVideos(items) {
    const selectedVideoIds = new Set(get().selectedVideoIds)
    const selectedVideoMeta = { ...get().selectedVideoMeta }
    for (const row of items) {
      const key = videoSelectionKey(row)
      selectedVideoIds.delete(key)
      delete selectedVideoMeta[key]
    }
    set({ selectedVideoIds, selectedVideoMeta })
  }

  // Scrape settings belong to the content, even for copies on other pages.
  function publishScrape(ids, override, manual) {
    const state = get()
    const affected = new Set(ids)
    const updates = ids.map((id) => ({ id, jav_scrape_override: override }))
    const locations = new Map()
    for (const loc of Object.values(state.entities.location)) {
      if (affected.has(loc.video_id)) locations.set(loc.id, loc.video_id)
    }
    for (const meta of Object.values(state.selectedVideoMeta)) {
      if (affected.has(meta?.video_id) && meta.location_id)
        locations.set(meta.location_id, meta.video_id)
    }
    for (const [location_id, id] of locations) {
      const ref = { id, location_id }
      const value =
        manual || applyScrapeOverrideToVideo(resolveEntity(state.entities, 'video', ref), override)
      if ('jav_id' in value) updates.push({ ...ref, jav_id: value.jav_id })
    }
    if (manual) updates.push(manual)
    state.acceptMediaResponse('video', updates, undefined, false)
    return state.reconcileMedia('metadata')
  }
  function publishCover(id, updated) {
    get().acceptMediaResponse(
      'video',
      [
        {
          id,
          cover_screenshot_name: updated?.cover_screenshot_name ?? '',
          updated_at: updated?.updated_at || new Date().toISOString(),
        },
      ],
      undefined,
      false
    )
  }
  return {
    saveVideoCover: async (id, name) => {
      const updated = name ? await updateVideoCover(id, name) : await resetVideoCover(id)
      publishCover(id, updated)
    },
    deleteVideoScreenshot: async (id, screenshot) => {
      await deleteVideoScreenshot(id, screenshot.name)
      if (screenshot.is_cover) publishCover(id)
    },
    saveSubtitleSettings: async (id, changes) => {
      const updated =
        'track' in changes
          ? await updateVideoSubtitleSelection(id, changes.track)
          : await updateVideoSubtitleSettings(id, changes.offset_ms)
      const settings = get().entities.video[id]?.subtitle_settings
      get().acceptMediaResponse(
        'video',
        [{ id, subtitle_settings: { ...settings, ...updated } }],
        undefined,
        false
      )
      return updated
    },
    renameVideo: async (video, filename) => {
      const updated = await renameVideoLocation(video.id, video.location_id, filename)
      get().acceptMediaResponse(
        'video',
        [
          {
            id: video.id,
            location_id: video.location_id,
            filename: updated.filename,
            path: updated.path,
          },
        ],
        undefined,
        false
      )
      void get().reconcileMedia('video')
      return updated
    },
    deleteVideo: async (video) => {
      await deleteVideoLocation(video.id, video.location_id)
      void get().removeVideoLocations([videoSelectionKey(video)])
    },
    deleteVideos: async (targets) => {
      const { deleted_location_ids, failed } = await deleteVideoLocationsBatch(
        targets.map(({ videoId, locationId }) => ({
          video_id: videoId,
          location_id: locationId,
        }))
      )
      const deleted = new Set(deleted_location_ids)
      const deletedKeys = targets
        .filter((target) => deleted.has(target.locationId))
        .map((target) => target.key)
      if (deletedKeys.length) void get().removeVideoLocations(deletedKeys)
      return { deletedKeys, failed }
    },
    saveVideoScrapeSettings: async (video, { mode, code }) => {
      const updated = await updateVideoJavScrapeSettings(video.id, {
        mode,
        code,
      })
      const override =
        updated?.jav_scrape_override ??
        (mode === 'skip'
          ? JAV_SCRAPE_OVERRIDE_SKIP
          : mode === 'code'
            ? String(code || '')
                .trim()
                .toUpperCase()
            : '')
      void publishScrape([video.id], override)
      return applyScrapeOverrideToVideo(video, override)
    },
    saveManualScrape: async (video, locationId, info) => {
      const updated = await manualVideoJavScrape(video.id, locationId, info)
      const result = {
        id: video.id,
        ...updated,
        location_id: locationId,
        jav_scrape_override: updated.jav_scrape_override || ':manual:' + info.code,
      }
      void publishScrape([video.id], result.jav_scrape_override, result)
      return { ...video, ...result }
    },

    saveVideoScrapeSettingsBatch: async (ids, mode) => {
      const result = await updateVideoScrapeSettingsBatch(ids, mode)
      await publishScrape(ids, mode === 'skip' ? JAV_SCRAPE_OVERRIDE_SKIP : '')
      return result
    },
    removeVideoLocations: (keys) => {
      const deletedKeys = new Set(keys.filter(Boolean))
      if (deletedKeys.size === 0) return
      set((state) => {
        const selectedVideoIds = new Set(state.selectedVideoIds)
        const selectedVideoMeta = { ...state.selectedVideoMeta }
        for (const key of deletedKeys) {
          selectedVideoIds.delete(key)
          delete selectedVideoMeta[key]
        }
        return {
          entities: withoutLocations(state.entities, (loc) => deletedKeys.has('loc:' + loc.id)),
          selectedVideoIds,
          selectedVideoMeta,
        }
      })
      return get().reconcileMedia('library', {
        silent: false,
        remove: { video: (video) => deletedKeys.has(videoSelectionKey(video)) },
      })
    },
    page: 1,
    pageSize: VIDEO_PAGE_SIZE,
    setPageSize: (size) => {
      const next = Math.max(1, Math.floor(Number(size) || VIDEO_PAGE_SIZE))
      set({
        pageSize: next,
        videoTempSort: '',
        page: 1,
        randomMode: false,
        randomSeed: null,
      })
    },
    videoTagIds: [],
    selectedVideoIds: new Set(),
    selectedVideoMeta: {},
    searchTerm: '',
    videoDirectoryId: null,
    videoSubdirectory: '',
    setVideoDirectoryFilter: (directory) =>
      set({
        videoDirectoryId: directory?.directory_id || null,
        videoSubdirectory: directory?.path || '',
        searchTerm: '',
        videoTagIds: [],
        randomMode: false,
        randomSeed: null,
        videoTempSort: '',
        page: 1,
      }),
    sortOrder: 'recent',
    videoTempSort: '',
    randomMode: false,
    randomSeed: null,
    videos: [],
    loading: false,
    videoLoadingMore: false,
    error: null,
    total: 0,
    hasNext: false,
    setPage: (p) => set({ page: p }),
    setVideoTagIds: (ids, options = {}) => {
      const { resetPage = true, preserveTempSort = false } = options
      const clean = Array.from(
        new Set((ids || []).map(Number).filter((id) => Number.isSafeInteger(id) && id > 0))
      )
      const updates = { videoTagIds: clean }
      if (!preserveTempSort) {
        updates.videoTempSort = ''
      }
      if (resetPage) {
        updates.page = 1
      }
      set(updates)
    },
    setSearchTerm: (value, options = {}) => {
      const { resetPage = true } = options
      const trimmed = (value || '').trim()
      const state = get()
      const baseUpdate = {
        videoTempSort: '',
        randomMode: false,
        randomSeed: null,
      }
      if (trimmed === state.searchTerm) {
        // 仅重置分页/随机模式
        const updates = { ...baseUpdate }
        if (resetPage && state.page !== 1) {
          updates.page = 1
        }
        set(updates)
        return
      }
      const next = { searchTerm: trimmed, ...baseUpdate }
      if (resetPage) {
        next.page = 1
      }
      set(next)
    },
    toggleTagFilter: (tagId) => {
      const { videoTagIds } = get()
      const exists = videoTagIds.includes(tagId)
      const next = exists ? videoTagIds.filter((t) => t !== tagId) : [...videoTagIds, tagId]
      set({ videoTagIds: next, videoTempSort: '', page: 1 })
    },
    clearFilters: () =>
      set({
        videoTagIds: [],
        videoTempSort: '',
        page: 1,
      }),
    toggleSelectVideo: (video) => {
      if (get().selectedVideoIds.has(videoSelectionKey(video))) deselectVideos([video])
      else selectVideos([video])
    },
    selectVideoPage: () => selectVideos(get().videos),
    deselectVideoPage: () => deselectVideos(get().videos),
    selectAllVideos: () => lists.video.readAll(selectVideos, { index: true }),
    deselectAllVideos: () => lists.video.readAll(deselectVideos),
    playAllVideos: (play) => lists.video.readAll(play),
    clearSelection: () => set({ selectedVideoIds: new Set(), selectedVideoMeta: {} }),
    setSortOrder: (order) => {
      const normalized = normalizeVideoSort(order)
      set({
        sortOrder: normalized,
        videoTempSort: '',
        randomMode: false,
        randomSeed: null,
        page: 1,
      })
    },
    setVideoTempSort: (order) => {
      const normalized = normalizeVideoSort(order, '')
      set({ videoTempSort: normalized, randomMode: false, randomSeed: null })
    },
    clearRandomMode: () => set({ randomMode: false, randomSeed: null }),
    loadVideos: lists.video.load,
    loadMoreVideos: lists.video.loadMore,
    goToLastPage: async () => {
      const queryKey = videoQueryKey(get())
      if (!get().total) await lists.video.load({ force: true })
      if (queryKey !== videoQueryKey(get())) return
      const state = get()
      set({
        page: Math.max(1, Math.ceil((state.total || 0) / state.pageSize)),
      })
      return lists.video.load()
    },
    loadRandom: async (seed) => {
      const nextSeed = normalizeSeed(seed) ?? generateSeed()
      const nextPage = 1
      set({
        videoTempSort: '',
        randomMode: true,
        randomSeed: nextSeed,
        page: nextPage,
      })
    },
  }
}
