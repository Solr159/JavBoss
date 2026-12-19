import { navigationRoute, defaultJavListQuery } from '@/navigation/queryState'
import { buildUrlFromState, parseUrlState } from '@/utils/urlState'
import { normalizeIdolSort, normalizeJavSort, normalizeIdolProfileFilters } from '@/constants/jav'
import { normalizeVideoSort } from '@/constants/video'
import { applyPinnedFilterRoute, RESET_JAV_FILTERS_PARAM } from '@/navigation/pinnedFilterRoutes'

const has = (object, key) => Object.prototype.hasOwnProperty.call(object, key)

// Link overrides and browser synchronization share the same serializer.
export function buildVideoQueryLink(state, options = {}, pathname = '/') {
  const current = navigationRoute(state.navigation)
  const video = { ...current.video }
  for (const key of ['page', 'search', 'random', 'seed', 'tagIds']) {
    if (options[key] != null) video[key] = options[key]
  }
  for (const key of ['directoryId', 'subdirectory']) {
    if (has(options, key)) video[key] = options[key]
  }
  video.search = String(video.search || '').trim()
  if (has(options, 'tempSort')) video.tempSort = normalizeVideoSort(options.tempSort, '')
  return buildUrlFromState(
    applyPinnedFilterRoute({ ...current, view: 'video', video }, state),
    pathname
  )
}

export function buildJavQueryLink(state, options = {}, pathname = '/') {
  const reset = options.reset === true
  const tab = options.tab ?? state.javTab
  const current = reset
    ? parseUrlState(`?view=jav&tab=${tab}`)
    : navigationRoute({ ...state.navigation, javTab: tab })
  return serializeJavLink(current.jav, options, pathname, state)
}

// A fresh list starts from the same defaults as in-app filter selection.
// A reset link intentionally has no inherited filter context.
export function buildJavListLink(context, filters, pathname = '/') {
  return serializeJavLink(defaultJavListQuery, filters, pathname, context)
}

function serializeJavLink(base, options, pathname, context) {
  const jav = { ...base }
  const tab = base.tab
  // Preserve explicit nulls for clearing relations and favorites.
  for (const key of ['studioId', 'seriesId', 'favoriteGroupId']) {
    if (has(options, key)) jav[key] = options[key]
  }
  for (const key of [
    'page',
    'search',
    'idolIds',
    'actorCounts',
    'movieType',
    'tagIds',
    'studioName',
    'seriesName',
    'favoriteRatingMin',
    'favoriteRatingMax',
    'seed',
  ]) {
    if (options[key] != null) jav[key] = options[key]
  }
  if (has(options, 'studioId') && options.studioName == null) jav.studioName = ''
  if (has(options, 'seriesId') && options.seriesName == null) jav.seriesName = ''
  jav.search = String(jav.search || '').trim()
  jav.prefix = String(has(options, 'prefix') ? options.prefix || '' : base.prefix || '')
    .trim()
    .toUpperCase()
  for (const key of ['soloOnly', 'favoriteRatingEnabled']) {
    if (has(options, key)) jav[key] = Boolean(options[key])
  }
  jav.idolProfileFilters = normalizeIdolProfileFilters(
    options.idolProfileFilters ?? base.idolProfileFilters
  )
  jav.random = tab === 'list' && (options.random ?? base.random)
  jav.seed = jav.random ? (options.seed ?? base.seed) : null
  jav.page = options.page ?? base.page
  const normalizeSort = tab === 'idol' ? normalizeIdolSort : normalizeJavSort
  jav.tempSort = has(options, 'tempSort') ? normalizeSort(options.tempSort, '') : base.tempSort
  const target = { view: 'jav', jav }
  if (options.reset === true) {
    // Carry reset intent across native link navigation, including copied links
    // and new tabs that inherit session storage from their opener.
    const route = buildUrlFromState(target, pathname)
    return `${route}${route.includes('?') ? '&' : '?'}${RESET_JAV_FILTERS_PARAM}=1`
  }
  return buildUrlFromState(applyPinnedFilterRoute(target, context), pathname)
}
