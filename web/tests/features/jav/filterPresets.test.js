import assert from 'node:assert/strict'
import test from 'node:test'
import { loadModules } from '../../helpers/modules.js'

test('saved filters round-trip query constraints independently of browsing state and labels', async (t) => {
  const [{ snapshotJavFilters, resolveJavPresets }, { defaultJavListQuery }] = await loadModules(
    t,
    ['features/jav/filterPresets.js', 'navigation/queryState.js']
  )
  const query = {
    ...defaultJavListQuery,
    search: 'work',
    tagIds: [2, 1, 2],
    idolIds: [4],
    studioId: 0,
    seriesId: -1,
    prefix: 'XYZ',
    movieType: 'unknown',
    soloOnly: true,
    favoriteGroupId: 5,
    page: 8,
    tempSort: 'code',
    seed: 42,
  }
  const filters = snapshotJavFilters(query)
  assert.deepEqual(filters, {
    search: 'work',
    tag_ids: [1, 2],
    idol_ids: [4],
    studio_id: 0,
    series_id: -1,
    prefix: 'XYZ',
    movie_type: 'unknown',
    actor_counts: [1],
    favorite_group_id: 5,
    favorite_ratings: [],
  })
  const list = {
    items: [{ id: 1, name: 'Works', filters }],
    idols: { 4: { id: 4, name: 'New name' } },
    tags: { 1: { id: 1, name: 'Tag 1' }, 2: { id: 2, name: 'Tag 2' } },
    studios: {},
    series: {},
    groups: { 5: { name: 'Favorites' } },
  }
  const [preset] = resolveJavPresets(list, {}, filters)
  assert.equal(preset.active, true)
  assert.equal(preset.query.page, 1)
  assert.equal(preset.query.seed, null)
  assert.equal(preset.query.tempSort, '')
  assert.deepEqual(snapshotJavFilters(preset.query), filters)
  assert.ok(preset.labels.includes('Idol: New name'))
  assert.ok(preset.labels.includes('Series: Unknown series'))
  delete list.groups[5]
  const [missing] = resolveJavPresets(list, {}, filters)
  assert.equal(missing.active, false)
  assert.deepEqual(missing.missing, ['Favorite group #5'])
  assert.equal(missing.query.favoriteGroupId, null)
  assert.equal(filters.favorite_group_id, 5)
  list.items[0].filters = snapshotJavFilters({ ...defaultJavListQuery, favoriteGroupId: 5 })
  assert.equal(resolveJavPresets(list, {}, filters)[0].query, null)
})

test('empty ratings, full range, single values and unsupported disjoint sets remain distinct', async (t) => {
  const [{ snapshotJavFilters, resolveJavPresets }, { defaultJavListQuery }] = await loadModules(
    t,
    ['features/jav/filterPresets.js', 'navigation/queryState.js']
  )
  const query = { ...defaultJavListQuery, search: 'test' }
  const empty = snapshotJavFilters(query)
  const resolve = (filters) =>
    resolveJavPresets(
      { items: [{ filters }], tags: {}, studios: {}, series: {}, groups: {} },
      {},
      empty
    )[0]
  assert.deepEqual(empty.favorite_ratings, [])
  assert.equal(resolve(empty).query.favoriteRatingEnabled, false)
  for (const ratings of [[0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5], [3.5, 4, 4.5], [5]]) {
    const filters = snapshotJavFilters({
      ...query,
      favoriteRatingEnabled: true,
      favoriteRatingMin: ratings[0],
      favoriteRatingMax: ratings.at(-1),
    })
    assert.deepEqual(filters.favorite_ratings, ratings)
    const preset = resolve(filters)
    assert.equal(preset.active, false)
    assert.equal(preset.query.favoriteRatingEnabled, true)
    assert.deepEqual(snapshotJavFilters(preset.query), filters)
  }
  assert.equal(resolve({ ...empty, favorite_ratings: [3, 5] }).query, null)
})
