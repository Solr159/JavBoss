import test from 'node:test'
import assert from 'node:assert/strict'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../helpers/modules.js'

const series = { id: 7, name: '雨', zh_name: '雨天' }
const draft = { source: '雪', translation: '雪天' }
const saved = { id: 7, name: '雪', zh_name: '雪天' }

async function setup(t, request) {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  t.mock.method(globalThis, 'fetch', async (input, init) => {
    const url = new URL(input, 'http://localhost')
    const data =
      init?.method === 'PATCH' && url.pathname === '/jav/series/7'
        ? saved
        : await request(url, init)
    return Response.json(data)
  })
  return store
}

test('series rename revalidates the committed search and loaded waterfall range before append', async (t) => {
  const requests = []
  const store = await setup(t, (url) => {
    requests.push(url.searchParams)
    const items = [
      [series],
      [{ id: 8, name: '雨二' }],
      [
        { id: 8, name: '雨二' },
        { id: 9, name: '雨三' },
      ],
      [{ id: 10, name: '雨四' }],
    ]
    return {
      items: items[requests.length - 1],
      total: requests.length <= 2 ? 4 : 3,
    }
  })
  store.getState().updateQuery({ viewMode: 'jav', javTab: 'series', javSearchTerm: '雨' })
  store.setState({ seriesPageSize: 1, waterfallModes: { series: true } })
  const state = store.getState()
  await state.loadJavSeries()
  await state.loadMoreJavSeries()
  await state.saveJavSeries(series, draft)
  await state.loadMoreJavSeries()
  assert.deepEqual(
    requests.map((q) => [q.get('search'), q.get('limit'), q.get('offset')]),
    [
      ['雨', '1', '0'],
      ['雨', '1', '1'],
      ['雨', '2', '0'],
      ['雨', '1', '2'],
    ]
  )
  assert.deepEqual(
    store.getState().seriesItems.map((item) => item.id),
    [8, 9, 10]
  )
  assert.equal(store.getState().seriesTotal, 3)
  assert.equal(store.getState().navigation, state.navigation)
})

test('inactive series searches are stale after edits from other preview owners', async (t) => {
  let lists = 0,
    previews = 0
  const store = await setup(t, (url) => {
    if (url.pathname.endsWith('/7')) {
      previews++
      return { ...series, work_count: 5 }
    }
    lists++
    return lists === 1 ? { items: [series], total: 1 } : { items: [], total: 0 }
  })
  const { details, updateQuery, loadJavSeries, saveJavSeries } = store.getState()
  updateQuery({ viewMode: 'jav', javTab: 'series', javSearchTerm: '雨' })
  await loadJavSeries()
  updateQuery({ javTab: 'list' })
  store.setState({ javItems: [{ id: 1, series }] })
  await details.load('series', series)
  await saveJavSeries(series, draft)
  assert.equal(lists, 1)
  assert.deepEqual(store.getState().javItems[0].series, saved)
  assert.deepEqual(await details.load('series', series), {
    ...saved,
    work_count: 5,
  })
  assert.equal(previews, 1)
  updateQuery({ javTab: 'series' })
  await loadJavSeries()
  assert.equal(lists, 2)
  assert.equal(store.getState().seriesTotal, 0)
  assert.equal(store.getState().javSearchTerm, '雨')
})

test('late studio previews fill in counts without undoing edits, including in navigation history', async (t) => {
  let release
  const store = await setup(
    t,
    () =>
      new Promise((resolve) => {
        release = resolve
      })
  )
  const { details, saveJavSeries } = store.getState()
  const studio = { id: 4, name: 'Studio', series: [series] }
  details.remember('studio', studio)
  const pending = details.load('studio', studio)
  await saveJavSeries(series, draft)
  release({ ...studio, series: [{ ...series, work_count: 11 }] })
  const loaded = await pending
  assert.deepEqual(loaded.series, [{ ...saved, work_count: 11 }])
  assert.deepEqual(details.peek('studio', 4), loaded)
  store.getState().patchJavSeries({ id: 7, zh_name: '' })
  assert.equal(details.peek('studio', 4).series[0].zh_name, '')
})

test('shared content changes propagate across file locations and preserve query-only fields', async (t) => {
  const store = await setup(t, () => ({}))
  const video = {
    id: 1,
    location_id: 11,
    filename: 'A',
    tags: [{ id: 1, name: 'A' }],
  }
  store.setState({
    videos: [video, { ...video, location_id: 12, filename: 'B' }],
    javItems: [{ id: 1, videos: [video], series: { ...series, work_count: 3 } }],
    seriesItems: [{ ...series, work_count: 9 }],
  })
  store
    .getState()
    .acceptMediaResponse('video', [
      { id: 1, location_id: 12, filename: 'C', tags: [{ id: 2, name: 'B' }] },
    ])
  store.getState().patchJavSeries(saved)
  const { videos, javItems, seriesItems } = store.getState()
  assert.deepEqual(
    videos.map((v) => v.filename),
    ['A', 'C']
  )
  assert.deepEqual(javItems[0].videos[0].tags, [{ id: 2, name: 'B' }])
  assert.deepEqual(javItems[0].series, { ...saved, work_count: 3 })
  assert.deepEqual(seriesItems[0], { ...saved, work_count: 9 })
})

test('skipping a video clears the link from every known location, including off-page selections', async (t) => {
  const store = await setup(t, () => ({ updated: 1 }))
  const linked = { id: 4, code: 'OLD-004' }
  const copies = [11, 12].map((location_id) => ({
    id: 3,
    location_id,
    jav_id: 4,
    jav: linked,
    filename: String(location_id),
    locations: [{ id: location_id, video_id: 3, jav_id: 4, jav: linked }],
  }))
  store.setState({ videos: copies, viewMode: 'jav', javTab: 'download' })
  store.getState().toggleSelectVideo(copies[1])
  store.setState({ videos: copies.slice(0, 1) })
  await store.getState().saveVideoScrapeSettingsBatch([3], 'skip')
  const { entities, videos } = store.getState()
  assert.equal(entities.location[12].jav_id, null)
  assert.equal(entities.location[12].filename, '12')
  assert.equal(videos[0].jav_id, null)
  assert.equal(videos[0].jav, undefined)
  assert.equal(videos[0].locations[0].jav_id, null)
  assert.equal(videos[0].locations[0].jav, undefined)
})

test('an idol merge rewrites work references, active filters and pins without duplicates', async (t) => {
  const idol = { id: 5, name: 'Canonical' }
  const store = await setup(t, (url) => (url.pathname.endsWith('/merge') ? idol : []))
  store.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javIdolIds: [3, 5] })
  store.getState().toggleFilterPin('jav-idol-3')
  store.setState({
    javItems: [{ id: 9, idols: [{ id: 3, name: 'Other' }, idol] }],
  })
  store.getState().updateQuery({ javTab: 'download' })
  await store.getState().mergeJavIdols({ canonicalId: 5, mergeIds: [3] })
  const state = store.getState()
  assert.deepEqual(state.javItems[0].idols, [idol])
  assert.deepEqual(state.javIdolIds, [5])
  assert.deepEqual(state.pinnedFilters['jav-list'], {
    'jav-idol-5': { javIdolIds: [5] },
  })
  assert.equal(state.entities.idol[3], undefined)
})

test('forced tag refresh supersedes a response started before a rename', async (t) => {
  let release
  const store = await setup(t, () =>
    release
      ? [{ id: 2, name: 'new' }]
      : new Promise((resolve) => {
          release = resolve
        })
  )
  store.setState({ videos: [{ id: 7, tags: [{ id: 2, name: 'old' }] }] })
  const { loadTags } = store.getState()
  const first = loadTags()
  await loadTags({ force: true })
  release([{ id: 2, name: 'old' }])
  await first
  assert.equal(store.getState().tags[0].name, 'new')
  assert.equal(store.getState().videos[0].tags[0].name, 'new')
})

test('a late automatic translation cannot overwrite a manual correction', async (t) => {
  const [{ createAppState }] = await loadModules(t, ['store.js'])
  const store = createStore(createAppState)
  let release
  t.mock.method(
    globalThis,
    'fetch',
    () =>
      new Promise((resolve) => {
        release = resolve
      })
  )
  store.setState({ seriesItems: [{ ...series, zh_name: '' }] })
  const pending = store.getState().translateMedia('series', [7], () => {})
  store.getState().patchJavSeries(saved)
  release(new Response(JSON.stringify({ item: series, done: true }) + '\n'))
  await pending
  assert.deepEqual(store.getState().seriesItems, [saved])
})

test('a full work response clears omitted relationships while partial updates preserve them', async (t) => {
  const store = await setup(t, () => ({}))
  const original = {
    id: 2,
    series_id: series.id,
    series,
    idols: [{ id: 8, name: 'A' }],
  }
  store.setState({ javItems: [original] })
  const state = store.getState()
  state.details.remember('jav', original)
  state.patchJavItem({ id: 2, title: 'Edited' })
  assert.deepEqual(state.details.peek('jav', 2).series, series)
  state.acceptMediaResponse('jav', [{ id: 2, series_id: null }])
  assert.equal(state.details.peek('jav', 2).series, undefined)
  assert.equal(store.getState().javItems[0].idols, undefined)
})
