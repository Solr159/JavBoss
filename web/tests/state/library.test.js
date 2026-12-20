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

test('a renamed location keeps its new path through a late work rating response', async (t) => {
  const video = {
    id: 5,
    location_id: 8,
    filename: 'old.mp4',
    path: 'dir/old.mp4',
    locations: [
      { id: 8, video_id: 5, relative_path: 'dir/old.mp4' },
      { id: 9, video_id: 5, relative_path: 'dir/copy.mp4' },
    ],
  }
  const work = { id: 1, videos: [video], favorite_rating: 0, series }
  let release
  const store = await setup(t, (_, init) => {
    if (init?.method === 'PUT')
      return new Promise((resolve) => {
        release = resolve
      })
    if (init?.method === 'PATCH') return { filename: 'new.mp4', path: 'dir/new.mp4' }
    return { items: [work], total: 1 }
  })
  const state = store.getState()
  state.updateQuery({ viewMode: 'jav', javTab: 'list' })
  await state.loadJavs()
  state.details.remember('jav', work)
  const pending = state.saveJavItem(1, { favorite_rating: 5 })
  await state.renameVideo(video, 'new.mp4')
  state.patchJavSeries(saved)
  function checkPaths(row) {
    assert.equal(row.path, 'dir/new.mp4')
    assert.equal(row.locations[0].relative_path, row.path)
    assert.equal(row.locations[1].relative_path, 'dir/copy.mp4')
  }
  checkPaths(store.getState().javItems[0].videos[0])
  state.updateQuery({ javTab: 'download' })
  release({ ...work, favorite_rating: 5 })
  await pending
  for (const row of [store.getState().javItems[0], state.details.peek('jav', 1)]) {
    checkPaths(row.videos[0])
    assert.equal(row.series.name, saved.name)
    assert.equal(row.favorite_rating, 5)
  }
})

test('a work save cannot populate a different directory scope with the previous files', async (t) => {
  let release
  const store = await setup(t, (url, init) => {
    if (init?.method === 'PUT')
      return new Promise((resolve) => {
        release = resolve
      })
    if (url.pathname === '/directories') return [{ id: 2, enabled: true }]
    return { items: [], total: 0 }
  })
  const state = store.getState()
  const pending = state.saveJavItem(1, { favorite_rating: 5 })
  await state.loadDirectories()
  release({ id: 1, favorite_rating: 5, videos: [{ id: 5, location_id: 8 }] })
  await pending
  assert.equal(state.details.peek('jav', 1), undefined)
  assert.equal(store.getState().entities.location[8], undefined)
})

test('skipping a video clears the link from every known location, including off-page selections', async (t) => {
  const linked = { id: 4, code: 'OLD-004' }
  const copies = [11, 12].map((location_id) => ({
    id: 3,
    location_id,
    jav_id: 4,
    jav: linked,
    filename: String(location_id),
    locations: [{ id: location_id, video_id: 3, jav_id: 4, jav: linked }],
  }))
  const store = await setup(t, (url) =>
    url.pathname === '/videos' ? { items: copies, total: copies.length } : { updated: 1 }
  )
  await store.getState().loadVideos()
  store.setState({ viewMode: 'jav', javTab: 'download' })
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
  const store = await setup(t, (url) => {
    if (url.pathname === '/jav')
      return { items: [{ id: 9, idols: [{ id: 3, name: 'Other' }, idol] }], total: 1 }
    return url.pathname.endsWith('/merge') ? idol : []
  })
  store.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javIdolIds: [3, 5] })
  store.getState().toggleFilterPin('jav-idol-3')
  await store.getState().loadJavs()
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
  store.getState().acceptMediaResponse('jav', [original])
  const state = store.getState()
  state.details.remember('jav', original)
  state.patchJavItem({ id: 2, title: 'Edited' })
  assert.deepEqual(state.details.peek('jav', 2).series, series)
  state.acceptMediaResponse('jav', [{ id: 2, series_id: null }])
  assert.equal(state.details.peek('jav', 2).series, undefined)
  assert.equal(store.getState().javItems[0].idols, undefined)
})

test('select all commits fresh links by location, including removals, in one update', async (t) => {
  const rows = [
    { id: 8, location_id: 88, jav_id: 22, jav: { id: 22, code: 'NEW' } },
    { id: 8, location_id: 89, jav_id: null },
  ]
  const store = await setup(t, () => ({ items: rows, total: 2 }))
  const stale = rows.map((row) => ({ ...row, jav_id: 11, jav: { id: 11, code: 'OLD' } }))
  store.setState({ videos: stale, total: 2 })
  store.getState().acceptMediaResponse('video', stale)
  store.getState().selectVideoPage()
  store.setState({ videos: [] })
  const updates = []
  const stop = store.subscribe((state) =>
    updates.push([
      state.entities.location[88].jav_id,
      state.selectedVideoMeta['loc:88'].jav_id,
      state.entities.location[89].jav_id,
      state.selectedVideoMeta['loc:89'].jav_id,
    ])
  )
  await store.getState().selectAllVideos()
  stop()
  assert.deepEqual(updates, [[22, 22, null, null]])
  assert.equal(store.getState().selectedVideoMeta['loc:88'].jav_code, 'NEW')
})

test('select all rejects a superseded query and respects a newer local link', async (t) => {
  let release
  const store = await setup(
    t,
    () =>
      new Promise((resolve) => {
        release = resolve
      })
  )
  const row = { id: 2, location_id: 3, jav_id: 4 }
  store.setState({ videos: [row], total: 1 })
  store.getState().acceptMediaResponse('video', [row])
  const pending = store.getState().selectAllVideos()
  store.getState().updateQuery({ searchTerm: 'new' })
  release({ items: [{ ...row, jav_id: 5 }], total: 1 })
  await pending
  assert.equal(store.getState().selectedVideoIds.size, 0)
  assert.equal(store.getState().entities.location[3].jav_id, 4)
  const next = store.getState().selectAllVideos()
  store.getState().acceptMediaResponse('video', [{ ...row, jav_id: 6 }])
  release({ items: [{ ...row, jav_id: 5 }], total: 1 })
  await next
  assert.equal(store.getState().selectedVideoMeta['loc:3'].jav_id, 6)
})

test('idol label responses cannot claim unqueried profile or cover fields before the list arrives', async (t) => {
  const [{ resolveJavIdols }] = await loadModules(t, ['features/jav/api.js'])
  let release
  const label = { id: 4, name: 'Name', aliases: ['Alias'] }
  const store = await setup(t, (url) =>
    url.pathname.endsWith('/resolve')
      ? { items: [{ ...label, chinese_name: '', roman_name: '', height_cm: null, cover_code: '' }] }
      : new Promise((resolve) => {
          release = resolve
        })
  )
  store.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javIdolIds: [4] })
  const state = store.getState()
  const pending = state.loadJavs()
  const labels = await resolveJavIdols([4])
  state.acceptMediaResponse('idol', labels, state.entities)
  assert.deepEqual(store.getState().entities.idol[4], label)
  const profile = {
    ...label,
    chinese_name: '中文',
    roman_name: 'Real',
    height_cm: 168,
    cover_code: 'ABC-001',
  }
  release({ items: [{ id: 1, idols: [profile] }], total: 1 })
  await pending
  assert.deepEqual(store.getState().javItems[0].idols[0], profile)
})

test('uncategorized JAV tag options do not inherit a previous category from embedded tags', async (t) => {
  const tag = { id: 5, name: 'Tag' }
  const store = await setup(t, () => [tag])
  const categorized = { ...tag, category_id: 10 }
  store.setState({ javTagOptions: [categorized], javItems: [{ id: 1, tags: [categorized] }] })
  await store.getState().loadJavTags({ force: true })
  assert.deepEqual(store.getState().javTagOptions, [tag])
  store.setState({ javItems: [{ id: 2, tags: [categorized] }] })
  assert.deepEqual(store.getState().javTagOptions, [tag])
})

test('ordinary paging releases previous files and sample images while retaining selection, detail and filter references', async (t) => {
  const store = await setup(t, (url) => {
    if (url.pathname === '/directories') return [{ id: 4, enabled: true }]
    const id = 1 + Number(url.searchParams.get('offset'))
    const item =
      url.pathname === '/videos'
        ? { id, location_id: id, filename: 'f' + id, jav_id: id }
        : {
            id,
            title: 'w' + id,
            sample_images: [{ thumbnail_url: 'url' + id }],
            idols: [{ id, name: 'idol' + id }],
          }
    return { items: [item], total: 100 }
  })
  store.setState({ pageSize: 1, javPageSize: 1, javIdolIds: [4] })
  for (let page = 1; page <= 100; page++) {
    store.setState({ page, javPage: page })
    const state = store.getState()
    await state.loadJavs()
    await state.loadVideos()
    if (page === 1) state.selectVideoPage()
    if (page === 2) state.selectJavs(store.getState().javItems)
    if (page === 3) state.details.remember('jav', store.getState().javItems[0])
  }
  const state = store.getState()
  assert.deepEqual(Object.keys(state.entities.location), ['1', '100'])
  assert.deepEqual(Object.keys(state.entities.jav), ['1', '2', '3', '100'])
  assert.deepEqual(Object.keys(state.entities.idol), ['1', '2', '3', '4', '100'])
  state.clearSelection()
  state.clearJavSelection()
  await state.loadDirectories()
  assert.deepEqual(store.getState().videos, [])
  assert.deepEqual(store.getState().javItems, [])
  assert.equal(state.details.peek('jav', 3), undefined)
  assert.deepEqual(Object.keys(store.getState().entities.location), [])
  assert.deepEqual(Object.keys(store.getState().entities.jav), [])
  assert.deepEqual(Object.keys(store.getState().entities.idol), ['4'])
})

test('detail eviction releases old profiles but keeps a mounted detail until it closes', async (t) => {
  const store = await setup(t, (url) => ({
    id: Number(url.pathname.split('/').pop()),
    name: 'Name',
  }))
  const { details } = store.getState()
  const close = details.retain('idol', { id: 1 })
  for (let id = 1; id <= 132; id++) await details.load('idol', { id })
  assert.equal(details.peek('idol', 1), undefined)
  assert.equal(store.getState().entities.idol[1].name, 'Name')
  assert.equal(store.getState().entities.idol[2], undefined)
  close()
  await details.load('idol', { id: 133 })
  assert.equal(store.getState().entities.idol[1], undefined)
  assert.equal(Object.keys(store.getState().entities.idol).length, 128)
})

test('recent filter references keep edited labels for history without retaining every visited idol', async (t) => {
  const store = await setup(t, (url) => {
    const id = Number(url.searchParams.get('idol_ids'))
    return { items: [{ id, title: 'Work ' + id }], total: 1 }
  })
  store.setState({ viewMode: 'jav', javTab: 'list' })
  for (let id = 1; id <= 100; id++) {
    store.getState().selectJavSidebarIdol({ id, name: 'Idol ' + id })
    await store.getState().loadJavs()
  }
  const { entities } = store.getState()
  assert.equal(entities.idol[1], undefined)
  assert.equal(entities.idol[99].name, 'Idol 99')
  assert.equal(entities.idol[100].name, 'Idol 100')
  assert.equal(Object.keys(entities.idol).length, 65)
  assert.deepEqual(Object.keys(entities.jav), ['100'])
  store.getState().patchJavIdol({ id: 99, name: 'Edited' })
  store.setState({ javIdolIds: [99], javItems: [] })
  assert.equal(store.getState().entities.idol[99].name, 'Edited')
})

test('repeated reads cannot split a location link between two works', async (t) => {
  const video = {
    id: 5,
    location_id: 8,
    jav_id: 11,
    locations: [{ id: 8, video_id: 5, jav_id: 11 }],
  }
  const store = await setup(t, () => ({
    items: [{ ...video, jav: { id: 11, code: 'OLD' } }],
    total: 1,
  }))
  await store.getState().loadVideos()
  const { entities, acceptMediaResponse } = store.getState()
  acceptMediaResponse('jav', [{ id: 11, code: 'OLD', videos: [video] }], entities)
  assert.equal(store.getState().entities.location, entities.location)
  acceptMediaResponse(
    'video',
    [
      {
        ...video,
        jav_id: 22,
        jav: { id: 22, code: 'NEW' },
        locations: [{ id: 8, video_id: 5, jav_id: 22 }],
      },
    ],
    entities
  )
  const [row] = store.getState().videos
  for (const location of [row, row.locations[0]]) {
    assert.equal(location.jav_id, 22)
    assert.deepEqual(location.jav, { id: 22, code: 'NEW' })
  }
  store.getState().selectVideoPage()
  assert.equal(store.getState().selectedVideoMeta['loc:8'].jav_code, 'NEW')
  acceptMediaResponse('video', [{ id: 5, location_id: 8, jav_id: null }])
  assert.equal(store.getState().videos[0].jav, undefined)
})

test('changing a favorite count leaves all entities untouched while work detail is in flight', async (t) => {
  const work = (id) => ({
    id: 10,
    title: 'A',
    series_id: id,
    series: { id, name: 'Series ' + id },
    studio_id: id,
    studio: { id, name: 'Studio ' + id },
    videos: [{ id: 3, location_id: 4, jav_id: 10 }],
  })
  let release
  const store = await setup(t, (url) => {
    if (url.pathname === '/jav') return { items: [work(1)], total: 1 }
    if (url.pathname === '/jav/items/10')
      return new Promise((resolve) => {
        release = resolve
      })
    return { items: [{ id: 2, name: 'New' }] }
  })
  const state = store.getState()
  await state.loadJavs()
  const { entities } = store.getState()
  const pending = state.details.load('jav', { id: 10 })
  await state.saveFavoriteGroups('jav', 10, [2])
  assert.equal(store.getState().entities, entities)
  assert.equal(store.getState().javItems[0].favorite_count, 1)
  release(work(9))
  const result = await pending
  for (const row of [result, store.getState().javItems[0]]) {
    assert.equal(row.series_id, 9)
    assert.equal(row.series.id, 9)
    assert.equal(row.studio_id, 9)
    assert.equal(row.studio.id, 9)
  }
})

test('only full works clear omitted tags from embedded videos', async (t) => {
  const video = { id: 5, location_id: 8, jav_id: 1 }
  const tag = { id: 7, name: 'Old' }
  const work = { id: 1, videos: [video] }
  const store = await setup(t, (url) =>
    url.pathname === '/videos'
      ? { items: [{ ...video, tags: [tag] }], total: 1 }
      : { items: [work], total: 1 }
  )
  const state = store.getState()
  await state.loadVideos()
  state.patchJavItem(work)
  assert.deepEqual(store.getState().videos[0].tags, [tag])
  await state.loadJavs()
  assert.equal(store.getState().videos[0].tags, undefined)
  assert.equal(store.getState().javItems[0].videos[0].tags, undefined)
})

test('creating a favorite group refreshes the full list and supersedes the initial read', async (t) => {
  let release
  const old = { id: 1, name: 'Old' }
  const created = { id: 2, name: 'New' }
  const store = await setup(t, (_, init) => {
    if (init?.method === 'POST') return created
    if (release) return { items: [old, created] }
    return new Promise((resolve) => {
      release = resolve
    })
  })
  const state = store.getState()
  const initial = state.loadJavFavoriteGroups('jav')
  assert.deepEqual(await state.createFavoriteGroup('jav', 'New'), created)
  release({ items: [old] })
  await initial
  assert.deepEqual(store.getState().favoriteGroupsByType.jav, [old, created])
  assert.equal(store.getState().favoriteGroupsLoadingByType.jav, false)
})
