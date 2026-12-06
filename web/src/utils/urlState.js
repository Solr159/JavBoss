import {
  createDefaultIdolProfileFilters,
  IDOL_PROFILE_FILTER_DEFINITIONS,
  normalizeIdolProfileFilters,
  normalizeIdolSort,
  normalizeJavSort,
  normalizeJavActorCounts,
  normalizeJavMovieType,
} from '@/constants/jav'
import { normalizeVideoSort } from '@/constants/video'

const RANDOM_SEED_MAX = 2147483646

const parseSeed = (seed) => {
  const n = Number(seed)
  return Number.isInteger(n) && n > 0 && n <= RANDOM_SEED_MAX ? n : null
}

const parseIds = (raw) =>
  (raw || '')
    .split(',')
    .map((s) => Number.parseInt(s.trim(), 10))
    .filter((id) => Number.isFinite(id) && id > 0)

const parsePositiveInt = (raw) => {
  const value = Number.parseInt(String(raw || '').trim(), 10)
  return Number.isFinite(value) && value > 0 ? value : null
}

const parseNonNegativeInt = (raw) => {
  const value = Number.parseInt(String(raw || '').trim(), 10)
  return Number.isFinite(value) && value >= 0 ? value : null
}

const parseJavPrefix = (raw) => {
  const value = String(raw || '')
    .trim()
    .toUpperCase()
  return /^[A-Z0-9]+$/.test(value) ? value : ''
}

const parseFavoriteRating = (raw) => {
  const value = Number(String(raw || '').trim())
  if (!Number.isFinite(value) || value < 0.5 || value > 5 || !Number.isInteger(value * 2)) {
    return null
  }
  return value
}

const parseIdolProfileFilters = (sp) => {
  const filters = createDefaultIdolProfileFilters()
  for (const definition of IDOL_PROFILE_FILTER_DEFINITIONS) {
    const rawMin = sp.get(`idol_${definition.key}_min`)
    const rawMax = sp.get(`idol_${definition.key}_max`)
    if (rawMin == null && rawMax == null) continue
    const min = Number(rawMin)
    const max = Number(rawMax)
    if (
      !Number.isInteger(min) ||
      !Number.isInteger(max) ||
      min < definition.min ||
      max > definition.max ||
      min > max
    ) {
      continue
    }
    filters[definition.key] = { enabled: true, min, max }
  }
  return filters
}

const parseIntSafe = (val, def = 1) => {
  const n = Number.parseInt(val || '', 10)
  return Number.isFinite(n) && n > 0 ? n : def
}

export const parseUrlState = (searchString = window.location.search, options = {}) => {
  const sp = new URLSearchParams(searchString)
  const defaultView = options.defaultView === 'jav' ? 'jav' : 'video'
  const rawView = sp.get('view')
  const view = rawView === 'jav' ? 'jav' : rawView === 'video' ? 'video' : defaultView
  const videoTempSort = normalizeVideoSort((sp.get('temp_sort') || '').trim(), '')
  // Random links must identify a reproducible ordering; never generate a seed on hydration.
  const seed = sp.get('random') === '1' ? parseSeed(sp.get('seed')) : null
  const random = seed !== null

  const video = {
    page: parseIntSafe(sp.get('page'), 1),
    search: (sp.get('search') || '').trim(),
    tempSort: videoTempSort,
    directoryId: parsePositiveInt(sp.get('directory_id')),
    subdirectory: sp.get('subdirectory') || '',
    tagIds: parseIds(sp.get('tag_ids')),
    random,
    seed,
  }

  const rawJavTab = sp.get('tab')
  const javTab =
    rawJavTab === 'download'
      ? 'download'
      : rawJavTab === 'idol'
        ? 'idol'
        : rawJavTab === 'studio'
          ? 'studio'
          : rawJavTab === 'series'
            ? 'series'
            : 'list'
  const rawJavTempSort = (sp.get('temp_sort') || '').trim()
  const javTempSort =
    javTab === 'idol' ? normalizeIdolSort(rawJavTempSort, '') : normalizeJavSort(rawJavTempSort, '')
  const favoriteRatingMin = parseFavoriteRating(sp.get('favorite_rating_min'))
  const favoriteRatingMax = parseFavoriteRating(sp.get('favorite_rating_max'))
  const favoriteRatingEnabled =
    favoriteRatingMin !== null &&
    favoriteRatingMax !== null &&
    favoriteRatingMin <= favoriteRatingMax

  const jav = {
    tab: javTab,
    page: parseIntSafe(sp.get('page'), 1),
    search: (sp.get('search') || '').trim(),
    idolIds: parseIds(sp.get('idol_ids')),
    tagIds: parseIds(sp.get('tag_ids')),
    studioId: sp.get('studio_unknown') === '1' ? 0 : parseNonNegativeInt(sp.get('studio_id')),
    studioName: (sp.get('studio_name') || '').trim(),
    seriesId: parsePositiveInt(sp.get('series_id')),
    seriesName: (sp.get('series_name') || '').trim(),
    prefix: parseJavPrefix(sp.get('prefix')),
    soloOnly: sp.get('solo') === '1',
    actorCounts: normalizeJavActorCounts((sp.get('actor_counts') || '').split(',')),
    movieType: normalizeJavMovieType(sp.get('movie_type')),
    favoriteRatingEnabled,
    favoriteRatingMin: favoriteRatingEnabled ? favoriteRatingMin : 0.5,
    favoriteRatingMax: favoriteRatingEnabled ? favoriteRatingMax : 5,
    favoriteGroupId: parsePositiveInt(sp.get('favorite_group_id')),
    idolFavoriteGroupId: parsePositiveInt(sp.get('favorite_group_id')),
    idolProfileFilters:
      javTab === 'idol' ? parseIdolProfileFilters(sp) : createDefaultIdolProfileFilters(),
    tempSort: javTempSort,
    random: javTab === 'list' && random,
    seed: javTab === 'list' ? seed : null,
  }

  return { view, video, jav }
}

export const buildUrlFromState = (state, basePath = window.location.pathname) => {
  const sp = new URLSearchParams()
  const activeState = state.view === 'jav' ? state.jav : state.video
  const seed = activeState.random ? parseSeed(activeState.seed) : null
  const random = seed !== null && (state.view !== 'jav' || state.jav.tab === 'list')
  if (state.view === 'jav') {
    sp.set('view', 'jav')
    if (
      state.jav.tab === 'idol' ||
      state.jav.tab === 'studio' ||
      state.jav.tab === 'series' ||
      state.jav.tab === 'download'
    ) {
      sp.set('tab', state.jav.tab)
    }
    if (state.jav.search) sp.set('search', state.jav.search)
    if (state.jav.tab === 'list' && state.jav.idolIds?.length) {
      sp.set('idol_ids', state.jav.idolIds.join(','))
    }
    if (state.jav.tab === 'list' && state.jav.tagIds?.length) {
      sp.set('tag_ids', state.jav.tagIds.join(','))
    }
    if (
      state.jav.tab === 'list' &&
      state.jav.studioId !== null &&
      state.jav.studioId !== undefined
    ) {
      sp.set('studio_id', String(state.jav.studioId))
      if (state.jav.studioName) sp.set('studio_name', state.jav.studioName)
    }
    if (state.jav.tab === 'list' && state.jav.seriesId) {
      sp.set('series_id', String(state.jav.seriesId))
      if (state.jav.seriesName) sp.set('series_name', state.jav.seriesName)
    }
    if (state.jav.tab === 'list' && state.jav.prefix) {
      sp.set('prefix', state.jav.prefix)
    }
    if (state.jav.tab === 'list' && state.jav.movieType) {
      sp.set('movie_type', normalizeJavMovieType(state.jav.movieType))
    }
    if (state.jav.tab === 'list' && state.jav.actorCounts?.length) {
      sp.set('actor_counts', normalizeJavActorCounts(state.jav.actorCounts).join(','))
    } else if (state.jav.tab === 'list' && state.jav.soloOnly) {
      sp.set('solo', '1')
    }
    if (state.jav.tab === 'list' && state.jav.favoriteRatingEnabled) {
      sp.set('favorite_rating_min', String(state.jav.favoriteRatingMin))
      sp.set('favorite_rating_max', String(state.jav.favoriteRatingMax))
    }
    if (
      (state.jav.tab === 'list' ||
        state.jav.tab === 'idol' ||
        state.jav.tab === 'studio' ||
        state.jav.tab === 'series') &&
      state.jav.favoriteGroupId
    ) {
      sp.set('favorite_group_id', String(state.jav.favoriteGroupId))
    }
    if (state.jav.tab === 'idol') {
      const profileFilters = normalizeIdolProfileFilters(state.jav.idolProfileFilters)
      for (const definition of IDOL_PROFILE_FILTER_DEFINITIONS) {
        const value = profileFilters[definition.key]
        if (!value.enabled) continue
        sp.set(`idol_${definition.key}_min`, String(value.min))
        sp.set(`idol_${definition.key}_max`, String(value.max))
      }
    }
    if ((state.jav.tab === 'list' || state.jav.tab === 'idol') && !random && state.jav.tempSort) {
      sp.set('temp_sort', state.jav.tempSort)
    }
    if (random) {
      sp.set('random', '1')
      sp.set('seed', String(seed))
    } else {
      sp.set('page', String(state.jav.page || 1))
    }
    const query = sp.toString()
    return `${basePath}${query ? `?${query}` : ''}`
  }

  sp.set('view', 'video')
  if (state.video.search) sp.set('search', state.video.search)
  if (state.video.directoryId) {
    sp.set('directory_id', String(state.video.directoryId))
    if (state.video.subdirectory) sp.set('subdirectory', state.video.subdirectory)
  }
  if (!random && state.video.tempSort) sp.set('temp_sort', state.video.tempSort)
  if (state.video.tagIds?.length) {
    sp.set('tag_ids', [...state.video.tagIds].sort((a, b) => a - b).join(','))
  }
  if (random) {
    sp.set('random', '1')
    sp.set('seed', String(seed))
  } else {
    sp.set('page', String(state.video.page || 1))
  }
  const query = sp.toString()
  return `${basePath}${query ? `?${query}` : ''}`
}

export const normalizeUrlStateFromStore = (store, tagsByName) => {
  const selectedIds = Array.isArray(tagsByName)
    ? []
    : store.selectedTags
        .map((name) => tagsByName.get(name))
        .filter((id) => Number.isFinite(id) && id > 0)

  return {
    view: store.viewMode === 'jav' ? 'jav' : 'video',
    video: {
      page: store.randomMode ? 1 : store.page,
      search: (store.searchTerm || '').trim(),
      directoryId: store.videoDirectoryId || null,
      subdirectory: store.videoSubdirectory || '',
      tempSort: store.randomMode ? '' : store.videoTempSort || '',
      tagIds: selectedIds,
      random: store.randomMode,
      seed: store.randomMode ? store.randomSeed : null,
    },
    jav: {
      tab:
        store.javTab === 'download'
          ? 'download'
          : store.javTab === 'idol'
            ? 'idol'
            : store.javTab === 'studio'
              ? 'studio'
              : store.javTab === 'series'
                ? 'series'
                : 'list',
      page:
        store.javTab === 'idol'
          ? store.idolPage
          : store.javTab === 'studio'
            ? store.studioPage
            : store.javTab === 'series'
              ? store.seriesPage
              : store.javRandomMode
                ? 1
                : store.javPage,
      search: (store.javSearchTerm || '').trim(),
      idolIds: store.javIdolIds || [],
      tagIds: store.javTags || [],
      studioId: store.javStudioId ?? null,
      studioName: (store.javStudioName || '').trim(),
      seriesId: store.javSeriesId || null,
      seriesName: (store.javSeriesName || '').trim(),
      prefix: store.javPrefix || '',
      soloOnly: Boolean(store.javSoloOnly),
      actorCounts: normalizeJavActorCounts(store.javActorCounts),
      movieType: normalizeJavMovieType(store.javMovieType),
      favoriteRatingEnabled: Boolean(store.javFavoriteRatingEnabled),
      favoriteRatingMin: store.javFavoriteRatingMin ?? 0.5,
      favoriteRatingMax: store.javFavoriteRatingMax ?? 5,
      favoriteGroupId:
        store.javTab === 'idol'
          ? store.idolFavoriteGroupId || null
          : store.javTab === 'studio'
            ? store.studioFavoriteGroupId || null
            : store.javTab === 'series'
              ? store.seriesFavoriteGroupId || null
              : store.javFavoriteGroupId || null,
      idolFavoriteGroupId: store.javTab === 'idol' ? store.idolFavoriteGroupId || null : null,
      idolProfileFilters:
        store.javTab === 'idol'
          ? normalizeIdolProfileFilters(store.idolProfileFilters)
          : createDefaultIdolProfileFilters(),
      tempSort:
        store.javTab === 'list' && !store.javRandomMode
          ? store.javTempSort || ''
          : store.javTab === 'idol'
            ? store.idolTempSort || ''
            : '',
      random: store.javTab === 'list' && store.javRandomMode,
      seed: store.javTab === 'list' && store.javRandomMode ? store.javRandomSeed : null,
    },
  }
}

export const generateRandomSeed = () => Math.floor(Math.random() * RANDOM_SEED_MAX) + 1
