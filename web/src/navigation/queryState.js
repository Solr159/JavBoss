import { parseUrlState, buildUrlFromState } from '@/utils/urlState'
import {
  mergePinnedFilterValues,
  filterPinScope,
  normalizePinnedFilters,
} from '@/state/pinnedFilters'

// Only this model owns committed queries. The flat fields are a read projection
// for existing components/slice commands, never a second mutable query store.
const videoFields = {
  page: 'page',
  searchTerm: 'search',
  videoDirectoryId: 'directoryId',
  videoSubdirectory: 'subdirectory',
  videoTempSort: 'tempSort',
  videoTagIds: 'tagIds',
  randomSeed: 'seed',
}
const javFields = {
  javPage: 'page',
  javIdolIds: 'idolIds',
  javTags: 'tagIds',
  javStudioId: 'studioId',
  javStudioName: 'studioName',
  javSeriesId: 'seriesId',
  javSeriesName: 'seriesName',
  javPrefix: 'prefix',
  javSoloOnly: 'soloOnly',
  javActorCounts: 'actorCounts',
  javMovieType: 'movieType',
  javFavoriteRatingEnabled: 'favoriteRatingEnabled',
  javFavoriteRatingMin: 'favoriteRatingMin',
  javFavoriteRatingMax: 'favoriteRatingMax',
  javFavoriteGroupId: 'favoriteGroupId',
  javTempSort: 'tempSort',
  javRandomSeed: 'seed',
}
const catalogFields = {
  idolPage: ['idol', 'page'],
  idolTempSort: ['idol', 'tempSort'],
  idolFavoriteGroupId: ['idol', 'favoriteGroupId'],
  idolProfileFilters: ['idol', 'idolProfileFilters'],
  studioPage: ['studio', 'page'],
  studioMovieType: ['studio', 'movieType'],
  studioFavoriteGroupId: ['studio', 'favoriteGroupId'],
  seriesPage: ['series', 'page'],
  seriesFavoriteGroupId: ['series', 'favoriteGroupId'],
}
export const queryFields = new Set([
  ...Object.keys(videoFields),
  ...Object.keys(javFields),
  ...Object.keys(catalogFields),
  'viewMode',
  'javTab',
  'javSearchTerm',
  'randomMode',
  'javRandomMode',
  'pinnedFilters',
])
const tabs = ['list', 'idol', 'studio', 'series', 'download']
const copyFields = (target, source, fields) => {
  for (const [field, key] of Object.entries(fields)) target[field] = source[key]
}
// Use the same empty list for native links and in-app selections. Navigation reapplies pins.
export const defaultJavListQuery = parseUrlState('?view=jav&tab=list').jav
export function javListFields(query) {
  const fields = { javSearchTerm: query.search }
  copyFields(fields, query, javFields)
  return fields
}
export const defaultJavListFields = javListFields(defaultJavListQuery)

export function projectQuery(navigation) {
  const { pages, view, javTab, pins } = navigation
  const fields = {
    viewMode: view,
    javTab,
    pinnedFilters: pins,
    randomMode: pages.video.seed !== null,
    javRandomMode: pages['jav-list'].seed !== null,
    javSearchTerm: pages[`jav-${javTab}`].search,
  }
  copyFields(fields, pages.video, videoFields)
  copyFields(fields, pages['jav-list'], javFields)
  for (const [field, [tab, key]] of Object.entries(catalogFields))
    fields[field] = pages[`jav-${tab}`][key]
  return fields
}
export function navigationRoute(navigation) {
  const video = navigation.pages.video,
    jav = navigation.pages[`jav-${navigation.javTab}`]
  return {
    view: navigation.view,
    video: { ...video, random: video.seed !== null },
    jav: { ...jav, random: jav.seed !== null },
  }
}
function normalizePage(page, scope) {
  const view = scope === 'video' ? 'video' : 'jav'
  const seed = page.seed
  const query = { ...page, random: seed != null }
  const normalized = parseUrlState(
    new URL(buildUrlFromState({ view, [view]: query }, '/'), 'http://localhost').search
  )[view]
  // Random mode has exactly one representation internally: its seed.
  delete normalized.random
  return normalized
}
export function createNavigationState() {
  const video = parseUrlState('?view=video').video
  const pages = { video: normalizePage(video, 'video') }
  for (const tab of tabs)
    pages[`jav-${tab}`] = normalizePage(parseUrlState(`?view=jav&tab=${tab}`).jav, `jav-${tab}`)
  return { view: 'video', javTab: 'list', pages, pins: {} }
}
function assignQuery(navigation, patch) {
  const next = { ...navigation, pages: { ...navigation.pages } }
  next.view =
    patch.viewMode === undefined ? navigation.view : patch.viewMode === 'jav' ? 'jav' : 'video'
  next.javTab =
    patch.javTab === undefined
      ? navigation.javTab
      : tabs.includes(patch.javTab)
        ? patch.javTab
        : 'list'
  if (patch.pinnedFilters !== undefined) next.pins = patch.pinnedFilters
  const changed = new Set()
  const put = (scope, key, value) => {
    if (!changed.has(scope)) next.pages[scope] = { ...next.pages[scope] }
    changed.add(scope)
    next.pages[scope][key] = value
  }
  for (const [field, key] of Object.entries(videoFields))
    if (Object.hasOwn(patch, field)) put('video', key, patch[field])
  for (const [field, key] of Object.entries(javFields))
    if (Object.hasOwn(patch, field)) put('jav-list', key, patch[field])
  for (const [field, [tab, key]] of Object.entries(catalogFields))
    if (Object.hasOwn(patch, field)) put(`jav-${tab}`, key, patch[field])
  if (Object.hasOwn(patch, 'javSearchTerm'))
    put(`jav-${next.javTab}`, 'search', patch.javSearchTerm)
  if (patch.randomMode === false) put('video', 'seed', null)
  if (patch.javRandomMode === false) put('jav-list', 'seed', null)
  for (const scope of changed) next.pages[scope] = normalizePage(next.pages[scope], scope)
  return next
}
export function changeQuery(navigation, patch, { resetPins = false, enforcePins = true } = {}) {
  let next = assignQuery(navigation, patch)
  next.pins = normalizePinnedFilters(next.pins)
  const scope = filterPinScope(projectQuery(next))
  if (scope && resetPins) next.pins = { ...next.pins, [scope]: {} }
  if (scope && enforcePins) {
    const pinned = mergePinnedFilterValues(projectQuery(next), next.pins[scope])
    next = assignQuery(next, pinned)
  }
  return JSON.stringify(next) === JSON.stringify(navigation) ? navigation : next
}
export function restoreQuery(navigation, route, pins = navigation.pins) {
  const scope = route.view === 'video' ? 'video' : `jav-${route.jav.tab}`
  const page = route[route.view]
  const next = {
    ...navigation,
    view: route.view,
    javTab: route.view === 'jav' ? route.jav.tab : navigation.javTab,
    pages: {
      ...navigation.pages,
      [scope]: normalizePage({ ...page, seed: page.random ? page.seed : null }, scope),
    },
    pins,
  }
  return changeQuery(next, {})
}
