import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'catalog clicks reset filters without auto-pinning and manual pins restore through history',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-catalog-filter-pins-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor(`document.querySelector('button[aria-label="Edit filters"]')`)
    await evaluate(`(async () => {
      const original = window.fetch;
      const idol = { id: 9, name: 'Catalog Idol', work_count: 1 };
      const studio = { id: 7, name: 'Catalog Studio', work_count: 1 };
      const series = { id: 8, name: 'Catalog Series', work_count: 1, studio_id: 7, studio_name: studio.name };
      const tag = { id: 11, name: 'Catalog Tag', count: 1, provider: 1 };
      window.fetch = async (input, init) => {
        const path = new URL(input, location.origin).pathname;
        const catalogs = { '/jav/idols': idol, '/jav/studios': studio, '/jav/series': series };
        if (catalogs[path]) {
          const items = path === '/jav/idols' ? [idol, { ...idol, id: 10, name: 'Other Idol' }] : [catalogs[path]];
          return Response.json({ items, total: items.length });
        }
        if (path === '/jav/tags' || path === '/jav/tag-options') return Response.json([tag]);
        if (path === '/jav/prefixes') return Response.json([{ prefix: 'XYZ', work_count: 1 }]);
        if (path === '/jav') return Response.json({ items: [{ id: 1, code: 'ABC-001', title: 'Test JAV', videos: [], idols: [idol], tags: [tag], studio, series: [series] }], total: 1 });
        return original(input, init);
      };
      await window.testStore.getState().loadJavTags({ force: true });
    })()`)
    const click = async (selector) => {
      await waitFor(`document.querySelector(${JSON.stringify(selector)})`)
      await evaluate(`document.querySelector(${JSON.stringify(selector)}).click()`)
    }
    const tab = async (label) => {
      await click(`aside button[aria-label="${label}"]`)
      await waitFor(`document.querySelector('aside button[aria-label="${label}"][aria-current="page"]') &&
        !window.testStore.getState().idolLoading && !window.testStore.getState().studioLoading &&
        !window.testStore.getState().seriesLoading && !window.testStore.getState().javLoading`)
    }
    const expectSelection = async (key) => {
      await waitFor(`window.testStore.getState().javTab === 'list' &&
        document.querySelector('.filter-chip__remove') && !document.querySelector('.filter-chip--pinned')`)
      assert.deepEqual(
        await evaluate(`Object.keys(window.testStore.getState().pinnedFilters['jav-list'])`),
        []
      )
      assert.deepEqual(
        await evaluate(`(() => {
          const state = window.testStore.getState();
          return [state.javIdolIds, state.javTags, state.javStudioId, state.javSeriesId,
            state.javPrefix, state.javSearchTerm, state.javFavoriteGroupId, state.javActorCounts,
            state.javSoloOnly, state.javMovieType, state.javFavoriteRatingEnabled, state.javRandomMode];
        })()`),
        [
          key === 'jav-idol-9' ? [9] : [],
          key === 'jav-tag-11' ? [11] : [],
          key === 'jav-studio' ? 7 : null,
          key === 'jav-series' ? 8 : null,
          key === 'jav-prefix' ? 'XYZ' : '',
          '',
          null,
          [],
          false,
          '',
          false,
          false,
        ]
      )
      assert.equal(await evaluate(`document.querySelectorAll('.filter-chip').length`), 1)
    }
    await evaluate(`{
      window.testStore.setState({ javIdolIds: [99], javTags: [99], javStudioId: 99,
        javSeriesId: 99, javPrefix: 'OLD', javSearchTerm: 'Old search', javFavoriteGroupId: 99,
        javActorCounts: [2], javMovieType: 'censored', javFavoriteRatingEnabled: true,
        javRandomMode: true, javRandomSeed: 42 });
      for (const key of ['jav-idol-99', 'jav-tag-99', 'jav-studio', 'jav-series', 'jav-prefix',
        'jav-search', 'jav-actor-counts', 'jav-movie-type', 'jav-favorite-rating', 'jav-random']) {
        window.testStore.getState().toggleFilterPin(key);
      }
    }`)
    await tab('Idols')
    await click('main a.card-hover-scope')
    await expectSelection('jav-idol-9')
    await tab('Studios')
    await click('main a[title="Catalog Studio"]')
    await expectSelection('jav-studio')
    await tab('Series')
    await click('main a.card-hover-scope')
    await expectSelection('jav-series')
    await click('aside button[aria-label="Tags"]')
    await waitFor(
      `[...document.querySelectorAll('[role="dialog"] .skeuo-tag-label')].some(el => el.textContent === 'Catalog Tag')`
    )
    await evaluate(
      `[...document.querySelectorAll('[role="dialog"] .skeuo-tag-label')].find(el => el.textContent === 'Catalog Tag').click()`
    )
    await expectSelection('jav-tag-11')
    await click('aside button[aria-label="JAV codes"]')
    await click('[aria-labelledby="jav-prefix-modal-title"] tbody a')
    await expectSelection('jav-prefix')
    await waitFor(`new URLSearchParams(location.search).get('prefix') === 'XYZ'`)
    assert.equal(await evaluate(`new URLSearchParams(location.search).has('tag_ids')`), false)
    // Selecting an idol after a code also clears the old code condition.
    await tab('Idols')
    await click('main a.card-hover-scope')
    await expectSelection('jav-idol-9')

    await click('.filter-chip__toggle')
    // History restores A's own pins instead of intersecting A with the current B.
    const expectIdolHistory = async (id, pinned = true) => {
      await waitFor(`new URLSearchParams(location.search).get('idol_ids') === '${id}' &&
        window.testStore.getState().javIdolIds.join(',') === '${id}' &&
        document.querySelectorAll('.filter-chip').length === 1 &&
        document.querySelectorAll('.filter-chip--pinned').length === ${pinned ? 1 : 0}`)
      assert.deepEqual(
        await evaluate(`Object.keys(window.testStore.getState().pinnedFilters['jav-list'])`),
        pinned ? [`jav-idol-${id}`] : []
      )
    }
    await tab('Idols')
    await click('main a[href*="idol_ids=10"]')
    await expectIdolHistory(10, false)
    await click('.filter-chip__toggle')
    await expectIdolHistory(10)
    const historyLength = await evaluate('history.length')
    await click('aside button[aria-label="Back"]')
    await waitFor(`window.testStore.getState().javTab === 'idol'`)
    await click('aside button[aria-label="Back"]')
    await expectIdolHistory(9)
    await click('aside button[aria-label="Forward"]')
    await waitFor(`window.testStore.getState().javTab === 'idol'`)
    await click('aside button[aria-label="Forward"]')
    await expectIdolHistory(10)
    // A manual toggle updates only the current history entry, without adding one.
    await click('.filter-chip__toggle')
    await expectIdolHistory(10, false)
    await evaluate('history.go(-2)')
    await expectIdolHistory(9)
    await evaluate('history.go(2)')
    await expectIdolHistory(10, false)
    assert.equal(await evaluate('history.length'), historyLength)

    // Clear test selections, then exercise shared callbacks from the JAV list.
    await evaluate(
      `window.testStore.setState({ pinnedFilters: {}, javIdolIds: [], javTags: [], javStudioId: null, javStudioName: '', javSeriesId: null, javSeriesName: '', javPrefix: '' })`
    )
    await waitFor(`!document.querySelector('.filter-chip')`)
    await click('main a[title="Catalog Studio"]')
    await waitFor(`window.testStore.getState().javStudioId === 7`)
    assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters`), {})
    await click('main a[href*="tag_ids=11"]')
    await waitFor(`window.testStore.getState().javTags.includes(11)`)
    assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters`), {})

    // The topbar picker still creates ordinary, removable conditions.
    await evaluate(`window.testStore.setState({ javTags: [] })`)
    await click('.filter-topbar button[aria-label="Tags"]')
    await click('form[aria-label="Tag filter"] input[type="checkbox"]')
    await waitFor(
      `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]')?.disabled === false`
    )
    await click('form[aria-label="Tag filter"] button[type="submit"]')
    await waitFor(`window.testStore.getState().javTags.includes(11)`)
    assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters`), {})
    assert.equal(await evaluate(`document.querySelector('.filter-chip--pinned') === null`), true)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
