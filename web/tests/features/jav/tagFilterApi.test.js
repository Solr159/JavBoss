import assert from 'node:assert/strict'
import test from 'node:test'
import { loadModules } from '../../helpers/modules.js'

test('tag counts send the same filters as the JAV list without pagination or sorting', async (t) => {
  const [{ fetchJavs, fetchJavTagFilterOptions }] = await loadModules(t, ['features/jav/api.js'])
  const requests = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    requests.push({ url: new URL(url, 'http://localhost'), signal: init.signal })
    return Response.json([])
  })
  const signal = new AbortController().signal
  const query = {
    search: 'test',
    idolIds: [1, 2],
    tagIds: [3, 4],
    studioId: 0,
    seriesId: 5,
    prefix: 'ABC',
    soloOnly: true,
    actorCounts: [0, 2],
    movieType: 'unknown',
    favoriteGroupId: 6,
    favoriteRatings: [2, 4],
    limit: 1,
    offset: 100,
    sort: 'release',
    seed: 99,
    signal,
  }
  await fetchJavs(query)
  await fetchJavTagFilterOptions(query)
  assert.equal(requests[1].url.pathname, '/jav/tag-options')
  assert.equal(requests[1].signal, signal)
  for (const key of ['limit', 'offset', 'sort', 'seed']) {
    assert.equal(requests[1].url.searchParams.has(key), false)
    requests[0].url.searchParams.delete(key)
  }
  assert.deepEqual([...requests[1].url.searchParams], [...requests[0].url.searchParams])
  assert.equal(requests[1].url.searchParams.get('favorite_ratings'), '2,4')
  assert.equal(requests[1].url.searchParams.get('actor_counts'), '0,2')
  assert.equal(requests[1].url.searchParams.has('solo'), false)
})

test('random tag counts carry the same seed and sample size as the list', async (t) => {
  const [{ fetchJavs, fetchJavTagFilterOptions }] = await loadModules(t, ['features/jav/api.js'])
  const requests = []
  t.mock.method(globalThis, 'fetch', async (url) => {
    requests.push(new URL(url, 'http://localhost').searchParams)
    return Response.json([])
  })
  for (const seed of [42, 99]) {
    const query = { sort: 'random', seed, limit: 12, offset: 0, tagIds: [11, 14], search: 'test' }
    await fetchJavs(query)
    await fetchJavTagFilterOptions(query)
    const list = requests.at(-2),
      tags = requests.at(-1)
    list.delete('offset')
    assert.deepEqual(Object.fromEntries(tags), Object.fromEntries(list))
  }
})
