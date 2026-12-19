import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../helpers/modules.js'

test('catalog links reset unrelated filters and bypass pins while ordinary links retain them', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  store.setState({
    viewMode: 'jav',
    javTab: 'list',
    javStudioId: 7,
    javStudioName: 'Old studio',
    javSeriesId: 8,
    javTags: [11],
    javIdolIds: [9],
    javSearchTerm: 'Old query',
    javPrefix: 'OLD',
    javMovieType: 'uncensored',
    javActorCounts: [2],
    javFavoriteGroupId: 3,
    javFavoriteRatingEnabled: true,
    javRandomMode: true,
    javRandomSeed: 42,
  })
  for (const key of ['jav-studio', 'jav-tag-11', 'jav-idol-9', 'jav-search', 'jav-random']) {
    store.getState().toggleFilterPin(key)
  }
  const cases = [
    { idolIds: [10] },
    { studioId: 6, studioName: 'New studio' },
    { seriesId: 5 },
    { tagIds: [12, 13] },
    { prefix: 'NEW', studioId: 0 },
  ]
  for (const selection of cases) {
    const link = links.buildJavQueryLink(store.getState(), {
      tab: 'list',
      reset: true,
      ...selection,
    })
    const params = new URL(link, 'http://localhost').searchParams
    const query = urls.parseUrlState(params.toString()).jav
    assert.equal(params.get('reset_filters'), '1')
    for (const [key, empty] of Object.entries({
      idolIds: [],
      tagIds: [],
      studioId: null,
      seriesId: null,
      prefix: '',
      search: '',
      movieType: '',
      actorCounts: [],
      favoriteGroupId: null,
      favoriteRatingEnabled: false,
      random: false,
      seed: null,
      page: 1,
    })) {
      assert.deepEqual(query[key], selection[key] ?? empty, `${JSON.stringify(selection)}: ${key}`)
    }
  }
  const normal = links.buildJavQueryLink(store.getState(), { studioId: 6 })
  assert.equal(new URL(normal, 'http://localhost').searchParams.get('studio_id'), '7')
  assert.equal(new URL(normal, 'http://localhost').searchParams.has('reset_filters'), false)
  assert.ok(store.getState().pinnedFilters['jav-list']['jav-studio'])
})

test('link overrides and URL state serialization round trip through one query model', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  const parse = (link) => urls.parseUrlState(new URL(link, 'http://localhost').search)
  store.setState({
    tags: [{ id: 9, name: 'tag' }],
    videoTagIds: [9],
    page: 3,
    searchTerm: ' query ',
  })
  const state = store.getState()
  const video = links.buildVideoQueryLink(state, {}, '/library')
  assert.equal(
    video,
    urls.buildUrlFromState(
      {
        view: state.viewMode,
        video: state.navigation.pages.video,
        jav: state.navigation.pages['jav-list'],
      },
      '/library'
    )
  )
  assert.equal(parse(video).video.page, 3)
  assert.deepEqual(parse(video).video.tagIds, [9])
  assert.equal(parse(video).video.search, 'query')
  const random = links.buildVideoQueryLink(
    state,
    { random: true, seed: 123, tempSort: 'recent' },
    '/library'
  )
  assert.equal(parse(random).video.seed, 123)
  assert.equal(new URL(random, 'http://localhost').searchParams.has('page'), false)
  assert.equal(new URL(random, 'http://localhost').searchParams.has('temp_sort'), false)
})

test('JAV links clear explicit relations and keep unknown studio zero distinct from no filter', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  store.setState({
    javStudioId: 5,
    javStudioName: 'Old studio',
    javSeriesId: 3,
    javSeriesName: 'Old series',
    javFavoriteGroupId: 7,
  })
  const query = (options) =>
    urls.parseUrlState(
      new URL(links.buildJavQueryLink(store.getState(), options), 'http://localhost').search
    ).jav
  assert.equal(query({ studioId: 0 }).studioId, 0)
  assert.equal(query({ studioId: 0 }).studioName, '')
  const cleared = query({ studioId: null, seriesId: null, favoriteGroupId: null })
  assert.equal(cleared.studioId, null)
  assert.equal(cleared.seriesId, null)
  assert.equal(cleared.favoriteGroupId, null)
  assert.equal(cleared.studioName, '')
  assert.equal(cleared.seriesName, '')
})

test('links to another catalog use its own page, favorites and sorting', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  store.setState({
    javRandomMode: true,
    javRandomSeed: 12,
    javPage: 6,
    idolPage: 3,
    idolFavoriteGroupId: 4,
    javFavoriteGroupId: 7,
  })
  const link = links.buildJavQueryLink(store.getState(), { tab: 'idol', tempSort: '' })
  const query = urls.parseUrlState(new URL(link, 'http://localhost').search).jav
  assert.equal(query.page, 3)
  assert.equal(query.favoriteGroupId, 4)
  assert.equal(query.random, false)
  assert.equal(query.tempSort, '')
})

test('video directory filters survive pagination and random links and can be cleared', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  store.setState({
    videoDirectoryId: 7,
    videoSubdirectory: '旅行/100%_fun & friends',
    searchTerm: 'movie',
  })
  const query = (options) =>
    urls.parseUrlState(
      new URL(links.buildVideoQueryLink(store.getState(), options), 'http://localhost').search
    ).video
  for (const options of [{ page: 3 }, { random: true, seed: 42 }, { search: 'another' }]) {
    assert.equal(query(options).directoryId, 7)
    assert.equal(query(options).subdirectory, '旅行/100%_fun & friends')
  }
  const cleared = query({ directoryId: null, subdirectory: '' })
  assert.equal(cleared.directoryId, null)
  assert.equal(cleared.subdirectory, '')
})

test('JAV pagination retains count/type filters while explicit relation overrides clear them', async (t) => {
  const [links, urls, { createAppState }] = await loadModules(t, [
    'navigation/queryLinks.js',
    'utils/urlState.js',
    'store.js',
  ])
  const store = createStore(createAppState)
  store.setState({ javTab: 'list', javActorCounts: [0, 2], javMovieType: 'uncensored' })
  const query = (options) =>
    urls.parseUrlState(
      new URL(links.buildJavQueryLink(store.getState(), options), 'http://localhost').search
    ).jav
  assert.deepEqual(query({ page: 2 }).actorCounts, [0, 2])
  assert.equal(query({ page: 2 }).movieType, 'uncensored')
  assert.equal(query({ page: 2 }).page, 2)
  assert.deepEqual(query({ actorCounts: [], movieType: '' }).actorCounts, [])
  assert.equal(query({ actorCounts: [], movieType: '' }).movieType, '')
})

test('fresh works links reconcile deleted relations and apply only inherited pins', async (t) => {
  const [{ buildJavListLink }] = await loadModules(t, ['navigation/queryLinks.js'])
  const context = {
    pinnedFilters: {
      video: { 'video-search': { searchTerm: 'unrelated' } },
      'jav-list': {
        'jav-search': { javSearchTerm: 'Test' },
        'jav-tag-9': { javTags: [9] },
        'favorite-group': { javFavoriteGroupId: 4 },
      },
    },
    tagFilterMutations: [{ kind: 'jav', id: 7, to: null }],
    deletedFavoriteGroups: { jav: [4] },
  }
  const filters = { tagIds: [7, 8], favoriteGroupId: 4 }
  const url = new URL(buildJavListLink(context, filters, '/library'), 'http://localhost')
  assert.equal(url.pathname, '/library')
  assert.equal(url.searchParams.get('tag_ids'), '8,9')
  assert.equal(url.searchParams.get('search'), 'Test')
  assert.equal(url.searchParams.has('favorite_group_id'), false)
  assert.equal(url.searchParams.get('page'), '1')
  const reset = new URL(
    buildJavListLink(context, { reset: true, idolIds: [2] }),
    'http://localhost'
  )
  assert.equal(reset.searchParams.get('reset_filters'), '1')
  assert.equal(reset.searchParams.get('idol_ids'), '2')
  assert.equal(reset.searchParams.has('search'), false)
  assert.equal(reset.searchParams.has('tag_ids'), false)
})
