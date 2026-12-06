import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../helpers/modules.js'

test('committed query is canonical, reversible and independent of data arrival', async (t) => {
  const [
    { createAppState },
    { navigationRoute },
    { parseUrlState, buildUrlFromState },
    { videoQuery },
  ] = await loadModules(t, [
    'store.js',
    'navigation/queryState.js',
    'utils/urlState.js',
    'query/listQueries.js',
  ])
  let rawState
  const store = createStore((set, get, api) => {
    rawState = get
    return createAppState(set, get, api)
  })
  const writes = []
  store.getState().attachNavigation((navigation, options) => writes.push({ navigation, options }))
  store
    .getState()
    .updateQuery({ viewMode: 'video', videoTagIds: [12, 11, 12], searchTerm: ' fixed ' })
  store.getState().toggleFilterPin('video-tag-11')
  store.getState().toggleFilterPin('video-search')
  const committed = store.getState().navigation
  const request = videoQuery(store.getState())
  const count = writes.length
  for (const data of [
    { tags: [] },
    { tags: [{ id: 12, name: 'Other' }] },
    {
      tags: [
        { id: 11, name: 'Renamed' },
        { id: 12, name: 'Other' },
      ],
    },
    { loading: true },
    { error: 'Unavailable' },
    { videos: [{ id: 1 }], loading: false },
  ]) {
    store.setState(data)
    assert.equal(store.getState().navigation, committed)
    assert.deepEqual(videoQuery(store.getState()), request)
    assert.equal(writes.length, count)
  }
  for (const field of [
    'viewMode',
    'videoTagIds',
    'searchTerm',
    'randomMode',
    'javTags',
    'pinnedFilters',
  ]) {
    assert.equal(Object.hasOwn(rawState(), field), false, `${field} must only be a projection`)
  }
  // Exercise combinations of independent commands, not just the original reproducer.
  for (let i = 1; i <= 60; i++) {
    store.getState().updateQuery(
      i % 2
        ? {
            viewMode: 'jav',
            javTab: 'list',
            javTags: [i, 2, i],
            javPrefix: `T${i}`,
            javPage: i,
            javRandomSeed: i % 3 ? null : i,
          }
        : {
            viewMode: 'video',
            videoTagIds: [i, 11, i],
            searchTerm: `query ${i}`,
            page: i,
            randomSeed: i % 3 ? null : i,
          }
    )
    const snapshot = store.getState().navigation
    const route = navigationRoute(snapshot)
    const url = buildUrlFromState(route, '/')
    assert.equal(buildUrlFromState(parseUrlState(new URL(url, 'http://test').search), '/'), url)
    const before = writes.length
    store.getState().updateQuery({})
    assert.equal(store.getState().navigation, snapshot)
    assert.equal(writes.length, before)
    // POP uses the target entry's pins, not the current ones, and never writes history.
    store.getState().restoreNavigation(route, snapshot.pins)
    assert.equal(writes.length, before)
    assert.equal(buildUrlFromState(navigationRoute(store.getState().navigation), '/'), url)
  }
})

test('one navigation transaction emits one history decision and data writes cannot resurrect pins', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  const writes = []
  store.getState().attachNavigation((snapshot, options) => writes.push({ snapshot, options }))
  const observed = []
  const unsubscribe = store.subscribe((state) => observed.push(state.navigation))
  store.getState().runNavigation(() => {
    store.getState().updateQuery({ viewMode: 'jav', javTab: 'list' })
    store.getState().setJavSearchTerm('one intent')
    store.getState().setJavTags([11])
  })
  unsubscribe()
  assert.equal(observed.length, 1)
  assert.equal(observed[0].pages['jav-list'].search, 'one intent')
  assert.equal(writes.length, 1)
  assert.equal(writes[0].options.history, 'push')
  store.getState().toggleFilterPin('jav-tag-11')
  assert.equal(writes.length, 2)
  assert.equal(writes[1].options.history, 'replace')
  store
    .getState()
    .updateQuery({ javTags: [], pinnedFilters: { 'jav-list': {} } }, { history: 'replace' })
  assert.deepEqual(store.getState().javTags, [])
  const query = store.getState().navigation
  store.setState({ javItems: [], javLoading: false })
  assert.equal(store.getState().navigation, query)
  assert.equal(writes.length, 3)
})

test('a failed composite intent publishes no partial query or history', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  store.getState().attachNavigation(() => assert.fail('must not write aborted navigation'))
  store.subscribe(() => assert.fail('must not publish intermediate state'))
  const before = store.getState()
  assert.throws(
    () =>
      store.getState().runNavigation(() => {
        store.getState().setSearchTerm('intermediate')
        throw new Error('Cancelled intent')
      }),
    /Cancelled intent/
  )
  assert.equal(store.getState(), before)
})

test('legacy download routes are corrected by replacing the current history entry', async (t) => {
  const [{ createAppState }, { parseUrlState }] = await loadModules(t, [
    'store.js',
    'utils/urlState.js',
  ])
  const store = createStore(createAppState)
  store.getState().restoreNavigation(parseUrlState('?view=jav&tab=download'), {})
  const writes = []
  store.getState().attachNavigation((_, options) => writes.push(options.history))
  store.getState().clearLegacyDownloadTab()
  assert.equal(store.getState().javTab, 'list')
  assert.deepEqual(writes, ['replace'])
})
