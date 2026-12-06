import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import { loadModules } from './helpers/modules.js'

const source = fs.readFileSync(new URL('../src/utils/urlState.js', import.meta.url), 'utf8')

test('page URL state no longer parses or serializes directory_ids', () => {
  assert.doesNotMatch(source, /directory_ids/)
})

test('random URLs require a valid seed in both libraries and discard orphan seeds', async (t) => {
  const [{ parseUrlState, buildUrlFromState }] = await loadModules(t, ['utils/urlState.js'])
  for (const view of ['jav', 'video']) {
    for (const query of [
      'random=1',
      'random=1&seed=',
      'random=1&seed=0',
      'random=1&seed=-1',
      'random=1&seed=0.5',
      'random=1&seed=1.5',
      'random=1&seed=NaN',
      'random=1&seed=Infinity',
      'random=1&seed=2147483647',
      'seed=123',
      'random=0&seed=123',
    ]) {
      const state = parseUrlState(`?view=${view}&${query}&search=keep&page=3`)
      assert.equal(state[view].random, false, query)
      assert.equal(state[view].seed, null, query)
      const url = new URL(buildUrlFromState(state, '/'), 'http://localhost')
      assert.equal(url.searchParams.has('random'), false)
      assert.equal(url.searchParams.has('seed'), false)
      assert.equal(url.searchParams.get('search'), 'keep')
      assert.equal(url.searchParams.get('page'), '3')
    }
    for (const seed of [1, 123, 2147483646]) {
      const state = parseUrlState(`?view=${view}&random=1&seed=${seed}`)
      const restored = parseUrlState(
        new URL(buildUrlFromState(state, '/'), 'http://localhost').search
      )
      assert.equal(restored[view].random, true)
      assert.equal(restored[view].seed, seed)
    }
    // Link builders must not emit seedless random URLs even from incomplete state.
    const state = parseUrlState(`?view=${view}`)
    state[view].random = true
    assert.equal(
      new URL(buildUrlFromState(state, '/'), 'http://localhost').searchParams.has('random'),
      false
    )
  }
  const catalog = parseUrlState('?view=jav&tab=idol&random=1&seed=123')
  assert.equal(catalog.jav.random, false)
  assert.equal(catalog.jav.seed, null)
})
