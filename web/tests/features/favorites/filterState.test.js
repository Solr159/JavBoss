import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../../helpers/modules.js'

test('only JAV list favorites can be pinned through commands, links and restoration', async (t) => {
  const [{ createAppState }, { favoriteGroupFilters }, { buildJavQueryLink }, { parseUrlState }] =
    await loadModules(t, [
      'store.js',
      'features/favorites/filterState.js',
      'navigation/queryLinks.js',
      'utils/urlState.js',
    ])
  const store = createStore(createAppState)
  for (const [tab, { field }] of Object.entries(favoriteGroupFilters)) {
    store.getState().updateQuery({ viewMode: 'jav', javTab: tab, [field]: 7 })
    store.getState().toggleFilterPin('favorite-group')
    const pinnable = tab === 'list'
    assert.deepEqual(
      store.getState().pinnedFilters[`jav-${tab}`]?.['favorite-group'],
      pinnable ? { [field]: 7 } : undefined
    )
    store.getState().updateQuery({ [field]: null, javSearchTerm: 'next' })
    assert.equal(store.getState()[field], pinnable ? 7 : null)
    const url = buildJavQueryLink(store.getState(), { favoriteGroupId: 8 }, '/')
    assert.equal(
      new URL(url, 'http://test').searchParams.get('favorite_group_id'),
      pinnable ? '7' : '8'
    )
    store
      .getState()
      .restoreNavigation(
        parseUrlState(`?view=jav&tab=${tab}&favorite_group_id=8`),
        store.getState().pinnedFilters
      )
    assert.equal(store.getState()[field], pinnable ? 7 : 8)
  }
  for (const [tab, { field }] of Object.entries(favoriteGroupFilters)) {
    store.getState().updateQuery({ javTab: tab })
    store.getState().toggleFilterPin('favorite-group')
    store.getState().updateQuery({ [field]: 8 })
    assert.equal(store.getState()[field], 8)
  }
})

test('only confirmed favorite deletion removes its filters and pins, including history', async (t) => {
  const [{ createAppState }, { favoriteGroupFilters }, { parseUrlState }] = await loadModules(t, [
    'store.js',
    'features/favorites/filterState.js',
    'utils/urlState.js',
  ])
  const store = createStore(createAppState)
  for (const [tab, { field }] of Object.entries(favoriteGroupFilters)) {
    store.getState().updateQuery({ viewMode: 'jav', javTab: tab, [field]: 7 })
    store.getState().toggleFilterPin('favorite-group')
  }
  const historyPins = store.getState().pinnedFilters
  const before = store.getState().navigation
  store.setState({ favoriteGroupsByType: { jav: [], idol: [], studio: [], series: [] } })
  assert.equal(store.getState().navigation, before)
  t.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error_en: 'Failed' }, { status: 500 })
  )
  await assert.rejects(store.getState().deleteFavoriteGroup('jav', 7))
  assert.equal(store.getState().navigation, before)
  t.mock.method(globalThis, 'fetch', async () => Response.json({}))
  const writes = []
  store.getState().attachNavigation((_, options) => writes.push(options.history))
  await store.getState().deleteFavoriteGroup('jav', 7)
  assert.equal(store.getState().javFavoriteGroupId, null)
  assert.equal(store.getState().pinnedFilters['jav-list']['favorite-group'], undefined)
  assert.equal(store.getState().idolFavoriteGroupId, 7)
  assert.equal(store.getState().pinnedFilters['jav-idol'], undefined)
  assert.deepEqual(writes, ['replace'])
  store
    .getState()
    .restoreNavigation(parseUrlState('?view=jav&favorite_group_id=7&page=4'), historyPins)
  assert.equal(store.getState().javFavoriteGroupId, null)
  assert.equal(store.getState().javPage, 1)
  assert.equal(store.getState().pinnedFilters['jav-list']['favorite-group'], undefined)
  assert.equal(historyPins['jav-list']['favorite-group'].javFavoriteGroupId, 7)
  assert.deepEqual(writes, ['replace'])
})
