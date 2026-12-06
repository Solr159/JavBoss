import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../helpers/modules.js'

test('catalog selections reset pins without auto-pinning and preserve other scopes', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  store.setState({ searchTerm: 'file' })
  store.getState().toggleFilterPin('video-search')
  store.setState({ viewMode: 'jav', javTab: 'list', javTags: [11], javStudioId: 7 })
  store.getState().toggleFilterPin('jav-tag-11')
  store.getState().toggleFilterPin('jav-studio')
  store.setState({ javTab: 'studio', javSearchTerm: 'Catalog search' })
  store.getState().toggleFilterPin('jav-search')
  const updates = { javTab: 'list', javStudioId: 8, javStudioName: 'New studio', javTags: [] }
  const observed = []
  const unsubscribe = store.subscribe((state) => observed.push(state.javStudioId))
  store.getState().applyFilterSelection(updates, { resetPins: true })
  unsubscribe()
  assert.deepEqual(observed, [8])
  assert.deepEqual(store.getState().javTags, [])
  assert.deepEqual(store.getState().pinnedFilters['jav-list'], {})
  assert.equal(store.getState().pinnedFilters['jav-studio'], undefined)
  assert.deepEqual(store.getState().pinnedFilters.video, { 'video-search': { searchTerm: 'file' } })
  store.getState().toggleFilterPin('jav-studio')
  store.getState().applyFilterSelection({ javStudioId: null })
  assert.equal(store.getState().javStudioId, 8)
  store
    .getState()
    .applyFilterSelection({ javStudioId: null, javTags: [12, 13] }, { resetPins: true })
  assert.equal(store.getState().javStudioId, null)
  assert.deepEqual(store.getState().javTags, [12, 13])
  assert.deepEqual(store.getState().pinnedFilters['jav-list'], {})
})

test('pins retain individual conditions through slice actions and navigation resets', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  store.setState({
    viewMode: 'jav',
    javTab: 'list',
    javTags: [11, 12],
    javIdolIds: [9],
    javStudioId: 0,
    javStudioName: 'Unknown',
    javPrefix: 'ABC',
    javMovieType: 'censored',
    javActorCounts: [1, 2],
    javFavoriteRatingEnabled: true,
    javFavoriteRatingMin: 2,
    javFavoriteRatingMax: 4,
  })
  const toggle = (key) => store.getState().toggleFilterPin(key)
  for (const key of [
    'jav-tag-11',
    'jav-studio',
    'jav-movie-type',
    'jav-actor-counts',
    'jav-favorite-rating',
  ])
    toggle(key)
  store.getState().selectJavIdol(15)
  let state = store.getState()
  assert.deepEqual(state.javTags, [11])
  assert.deepEqual(state.javIdolIds, [15])
  assert.equal(state.javPrefix, '')
  assert.equal(state.javStudioId, 0)
  assert.equal(state.javStudioName, 'Unknown')
  assert.equal(state.javMovieType, 'censored')
  assert.deepEqual(state.javActorCounts, [1, 2])
  assert.equal(state.javFavoriteRatingEnabled, true)
  assert.equal(state.javFavoriteRatingMin, 2)
  assert.equal(state.javFavoriteRatingMax, 4)
  store.getState().setJavTags([12])
  assert.deepEqual(store.getState().javTags, [11, 12])
  store.setState((current) => ({ javTags: current.javTags.filter((id) => id !== 11) }))
  assert.deepEqual(store.getState().javTags, [11, 12])
  toggle('jav-tag-11')
  store.getState().setJavTags([])
  assert.deepEqual(store.getState().javTags, [])
})

test('pins are isolated by page and restored when returning, without changing unrelated state', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  store.setState({ viewMode: 'jav', javTab: 'list', javSearchTerm: 'works', javTags: [11] })
  store.getState().toggleFilterPin('jav-search')
  store.getState().toggleFilterPin('jav-tag-11')
  store.setState({ javTab: 'studio', javSearchTerm: 'studio', javTags: [] })
  assert.equal(store.getState().javSearchTerm, 'studio')
  assert.deepEqual(store.getState().javTags, [])
  store.getState().toggleFilterPin('jav-search')
  store.setState({ javSearchTerm: '' })
  assert.equal(store.getState().javSearchTerm, '')
  store.setState({ javTab: 'list', javSearchTerm: '', javTags: [] })
  assert.equal(store.getState().javSearchTerm, 'works')
  assert.deepEqual(store.getState().javTags, [11])
  const tags = store.getState().javTags
  store.setState({ javLoading: true })
  assert.equal(store.getState().javTags, tags)
  store.setState({ viewMode: 'video', searchTerm: 'file', videoTagIds: [7, 8] })
  store.getState().toggleFilterPin('video-tag-7')
  store.getState().toggleFilterPin('video-search')
  store.getState().setVideoDirectoryFilter({ directory_id: 3, path: '/folder' })
  assert.equal(store.getState().searchTerm, 'file')
  assert.deepEqual(store.getState().videoTagIds, [7])
  assert.equal(store.getState().videoDirectoryId, 3)
})

test('links and restored history include pins, reset obsolete pages and stay stable once applied', async (t) => {
  const [{ createAppState }, { applyPinnedFilterRoute }, urls, links] = await loadModules(t, [
    'store.js',
    'navigation/pinnedFilterRoutes.js',
    'utils/urlState.js',
    'navigation/queryLinks.js',
  ])
  const store = createStore(createAppState)
  store.setState({ viewMode: 'jav', javTags: [11], javStudioId: 0 })
  store.getState().toggleFilterPin('jav-tag-11')
  store.getState().toggleFilterPin('jav-studio')
  const route = urls.parseUrlState('?view=jav&tag_ids=12&page=5')
  const pinned = applyPinnedFilterRoute(route, store.getState())
  assert.deepEqual(pinned.jav.tagIds, [12, 11])
  assert.equal(pinned.jav.studioId, 0)
  assert.equal(pinned.jav.page, 1)
  assert.equal(applyPinnedFilterRoute(pinned, store.getState()), pinned)
  const link = links.buildJavQueryLink(store.getState(), { tagIds: [], studioId: null }, '/')
  const parsed = urls.parseUrlState(new URL(link, 'http://localhost').search)
  assert.deepEqual(parsed.jav.tagIds, [11])
  assert.equal(parsed.jav.studioId, 0)
  const idolRoute = urls.parseUrlState('?view=jav&tab=idol')
  assert.equal(applyPinnedFilterRoute(idolRoute, store.getState()), idolRoute)
  store.setState({ viewMode: 'video', tags: [{ id: 7, name: 'a' }], videoTagIds: [7] })
  store.getState().toggleFilterPin('video-tag-7')
  const video = applyPinnedFilterRoute(
    urls.parseUrlState('?view=video&tag_ids=8'),
    store.getState()
  )
  assert.deepEqual(video.video.tagIds, [8, 7])
})

test('obsolete catalog pins are discarded on commands and history restoration', async (t) => {
  const [{ createAppState }, { applyPinnedFilterRoute }, { parseUrlState }] = await loadModules(t, [
    'store.js',
    'navigation/pinnedFilterRoutes.js',
    'utils/urlState.js',
  ])
  const store = createStore(createAppState)
  const supported = {
    video: { 'video-search': { searchTerm: 'video' } },
    'jav-list': { 'jav-prefix': { javPrefix: 'ABC' } },
  }
  for (const [tab, field] of [
    ['idol', 'idolFavoriteGroupId'],
    ['studio', 'studioFavoriteGroupId'],
    ['series', 'seriesFavoriteGroupId'],
  ]) {
    const pins = {
      ...supported,
      [`jav-${tab}`]: {
        'jav-search': { javSearchTerm: 'obsolete' },
        'favorite-group': { [field]: 7 },
      },
    }
    const route = parseUrlState(`?view=jav&tab=${tab}&search=current&favorite_group_id=8&page=2`)
    assert.equal(applyPinnedFilterRoute(route, { ...store.getState(), pinnedFilters: pins }), route)
    store.getState().restoreNavigation(route, pins)
    assert.deepEqual(store.getState().pinnedFilters, supported)
    assert.equal(store.getState().javSearchTerm, 'current')
    assert.equal(store.getState()[field], 8)
    store.getState().updateQuery({ pinnedFilters: pins, javSearchTerm: '' })
    assert.deepEqual(store.getState().pinnedFilters, supported)
    assert.equal(store.getState().javSearchTerm, '')
  }
})
