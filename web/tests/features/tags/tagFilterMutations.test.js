import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../../helpers/modules.js'

test('tag mutations atomically reconcile filters, pins and cached items only after success', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  let fail = false
  t.mock.method(globalThis, 'fetch', async () =>
    fail ? Response.json({ error_en: 'Mutation failed' }, { status: 500 }) : Response.json({})
  )
  const store = createStore(createAppState)
  store.setState({
    viewMode: 'video',
    tags: [{ id: 11, name: 'Old' }],
    videoTagIds: [11],
    videos: [{ id: 1, tags: [{ id: 11, name: 'Old' }] }],
    searchTerm: 'Keep',
  })
  store.getState().acceptMediaResponse('video', store.getState().videos)
  store.getState().toggleFilterPin('video-tag-11')
  store.getState().toggleFilterPin('video-search')
  const savedPins = store.getState().pinnedFilters
  const observed = []
  const unsubscribe = store.subscribe((state) => observed.push(state.videoTagIds))
  await store.getState().renameTag(11, 'New')
  unsubscribe()
  assert.deepEqual(observed, [[11]])
  assert.deepEqual(store.getState().pinnedFilters.video, {
    'video-tag-11': { videoTagIds: [11] },
    'video-search': { searchTerm: 'Keep' },
  })
  assert.equal(store.getState().videos[0].tags[0].name, 'New')
  assert.deepEqual(savedPins.video['video-tag-11'], { videoTagIds: [11] })
  fail = true
  const beforeFailure = store.getState()
  await assert.rejects(store.getState().renameTag(11, 'Failed'))
  await assert.rejects(store.getState().deleteTag(11))
  assert.equal(store.getState(), beforeFailure)
  fail = false
  // Editing tags while viewing a different library must also update dormant pins.
  store.setState({
    viewMode: 'jav',
    javTab: 'list',
    javTags: [21],
    javTagOptions: [{ id: 21, name: 'JAV tag' }],
    javItems: [{ id: 1, tags: [{ id: 21 }] }],
  })
  store.getState().acceptMediaResponse('jav', store.getState().javItems)
  store.getState().toggleFilterPin('jav-tag-21')
  await store.getState().deleteTag(11)
  assert.deepEqual(store.getState().videoTagIds, [])
  assert.deepEqual(store.getState().pinnedFilters.video, { 'video-search': { searchTerm: 'Keep' } })
  assert.deepEqual(store.getState().videos[0].tags, [])
  fail = true
  const beforeJavFailure = store.getState()
  await assert.rejects(store.getState().deleteJavTag(21))
  assert.equal(store.getState(), beforeJavFailure)
  fail = false
  await store.getState().deleteJavTag(21)
  assert.deepEqual(store.getState().javTags, [])
  assert.deepEqual(store.getState().pinnedFilters['jav-list'], {})
  assert.deepEqual(store.getState().javItems[0].tags, [])
  assert.equal(store.getState().tagFilterMutations.length, 3)
})

test('historical pins follow chained renames and deletes without corrupting reused names', async (t) => {
  const [{ reconcileTagPins }, { applyPinnedFilterRoute }, { parseUrlState }] = await loadModules(
    t,
    ['features/tags/tagFilterMutations.js', 'navigation/pinnedFilterRoutes.js', 'utils/urlState.js']
  )
  const original = {
    video: { 'video-tag-Old': { selectedTags: ['Old'] } },
    'jav-list': { 'jav-tag-21': { javTags: [21] }, 'jav-studio': { javStudioId: 7 } },
  }
  const mutations = [
    { kind: 'video', id: 11, from: 'Old', to: 'New' },
    { kind: 'video', id: 11, from: 'New', to: 'Newest' },
    { kind: 'video', id: 11, from: 'Newest', to: null },
    { kind: 'jav', id: 21, to: null },
  ]
  assert.deepEqual(reconcileTagPins(original, mutations.slice(0, 2)).video, {
    'video-tag-Newest': { selectedTags: ['Newest'] },
  })
  const restored = reconcileTagPins(original, mutations)
  assert.deepEqual(restored, { video: {}, 'jav-list': { 'jav-studio': { javStudioId: 7 } } })
  const newerSnapshot = { video: { 'video-tag-Old': { selectedTags: ['Old'] } } }
  assert.equal(reconcileTagPins(newerSnapshot, mutations.slice(2)), newerSnapshot)
  for (const [view, removed] of [
    ['video', 11],
    ['jav', 21],
  ]) {
    const route = parseUrlState(`?view=${view}&tag_ids=${removed},99&page=4`)
    const result = applyPinnedFilterRoute(route, {
      pinnedFilters: restored,
      tagFilterMutations: mutations,
    })
    assert.deepEqual(result[view].tagIds, [99])
    assert.equal(result[view].page, 1)
    assert.equal(
      applyPinnedFilterRoute(result, { pinnedFilters: restored, tagFilterMutations: mutations }),
      result
    )
  }
  assert.deepEqual(original.video['video-tag-Old'], { selectedTags: ['Old'] })
})

test('legacy name pins migrate once without confusing numeric names and IDs', async (t) => {
  const [{ hasLegacyTagPins, migrateTagPins, reconcileTagPins }] = await loadModules(t, [
    'features/tags/tagFilterMutations.js',
  ])
  const pins = {
    video: {
      'video-tag-11': { selectedTags: ['11'] },
      'video-tag-Old': { selectedTags: ['Old'] },
      'video-tag-Missing': { selectedTags: ['Missing'] },
      'video-search': { searchTerm: 'Keep' },
    },
  }
  assert.equal(hasLegacyTagPins(pins), true)
  assert.equal(reconcileTagPins(pins, [{ kind: 'video', id: 11, from: 'Other', to: null }]), pins)
  const migrated = migrateTagPins(pins, [
    { id: 12, name: '11' },
    { id: 13, name: 'Old' },
  ])
  assert.deepEqual(migrated.video, {
    'video-tag-12': { videoTagIds: [12] },
    'video-tag-13': { videoTagIds: [13] },
    'video-search': { searchTerm: 'Keep' },
  })
  assert.equal(hasLegacyTagPins(migrated), false)
  assert.deepEqual(migrateTagPins(migrated, []), migrated)
  assert.equal(hasLegacyTagPins(pins), true)
})

test('batch deletion removes only confirmed JAV tags from filters, pins and cached items', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  const tags = [21, 22, 23].map((id) => ({ id, name: String(id) }))
  store.setState({
    viewMode: 'jav',
    javTab: 'list',
    javTags: [21, 22, 23],
    javTagOptions: tags,
    javItems: [{ id: 1, tags }],
    videoTagIds: [21],
  })
  store.getState().acceptMediaResponse('jav', store.getState().javItems)
  for (const tag of tags) store.getState().toggleFilterPin(`jav-tag-${tag.id}`)
  let fail = true
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(new URL(url, 'http://localhost').pathname, '/jav/tags/batch_delete')
    assert.deepEqual(JSON.parse(init.body), { tag_ids: [21, 22] })
    return fail
      ? Response.json({ error_en: 'Mutation failed' }, { status: 500 })
      : Response.json({})
  })
  const before = store.getState()
  await assert.rejects(before.deleteJavTagsBatch([21, 22]))
  assert.equal(store.getState(), before)
  fail = false
  await before.deleteJavTagsBatch([21, 22])
  const state = store.getState()
  assert.deepEqual(state.javTags, [23])
  assert.deepEqual(state.videoTagIds, [21])
  assert.deepEqual(
    state.javTagOptions.map((tag) => tag.id),
    [23]
  )
  assert.deepEqual(
    state.javItems[0].tags.map((tag) => tag.id),
    [23]
  )
  assert.deepEqual(Object.keys(state.pinnedFilters['jav-list']), ['jav-tag-23'])
})
