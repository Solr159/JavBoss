import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'catalog details and native links reset filters while JAV details preserve pins',
  { skip: browserUnavailable, timeout: 90000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-catalog-links-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor(`document.querySelector('button[aria-label="Edit filters"]')`)
    await evaluate(`{
      const original = window.fetch;
      const series = { id: 8, name: 'New series', work_count: 1 };
      const studio = { id: 7, name: 'New studio', work_count: 1, code_prefixes: ['NEW'], series: [series] };
      window.fetch = async (input, init) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/jav/studios') return Response.json({ items: [studio], total: 1 });
        if (path === '/jav/studios/7') return Response.json(studio);
        if (path === '/jav') return Response.json({ items: [{ id: 1, code: 'ABC-001', title: 'Test JAV', videos: [], tags: [], idols: [], studio }], total: 1 });
        return original(input, init);
      };
    }`)
    const click = async (selector) => {
      await waitFor(`document.querySelector(${JSON.stringify(selector)})`)
      await evaluate(`document.querySelector(${JSON.stringify(selector)}).click()`)
    }
    const seedPins = async () => {
      await evaluate(`{
        window.testStore.setState({ viewMode: 'jav', javTab: 'list', pinnedFilters: {}, javIdolIds: [],
          javStudioId: 6, javStudioName: 'Old studio', javTags: [11], javSeriesId: null, javSeriesName: '', javPrefix: '' });
        window.testStore.getState().toggleFilterPin('jav-studio');
        window.testStore.getState().toggleFilterPin('jav-tag-11');
      }`)
      await waitFor(
        `new URLSearchParams(location.search).get('studio_id') === '6' && !window.testStore.getState().javLoading`
      )
    }
    const studios = async () => {
      await click('aside button[aria-label="Studios"]')
      await waitFor(
        `window.testStore.getState().javTab === 'studio' && !window.testStore.getState().studioLoading`
      )
    }
    const detail = '[role="dialog"][aria-label="Studio details"]'
    for (const [selector, expected] of [
      [`${detail} a`, { studio_id: '7' }],
      [`${detail} section a`, { series_id: '8' }],
      [`${detail} button[title="Show all NEW works"]`, { studio_id: '7', prefix: 'NEW' }],
    ]) {
      await seedPins()
      await studios()
      await click('main .card-hover-scope[aria-haspopup="dialog"]')
      await waitFor(`document.querySelector('${detail} section a')`)
      const href = new URL(await evaluate(`document.querySelector('${detail} a').href`))
      assert.equal(href.searchParams.get('studio_id'), '7')
      assert.equal(href.searchParams.has('tag_ids'), false)
      assert.equal(href.searchParams.get('reset_filters'), '1')
      await click(selector)
      await waitFor(
        `!document.querySelector('${detail}') && window.testStore.getState().javTab === 'list'`
      )
      const params = new URL(await evaluate('location.href')).searchParams
      for (const key of ['studio_id', 'series_id', 'prefix', 'tag_ids']) {
        assert.equal(params.get(key), expected[key] || null, key)
      }
      assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters['jav-list']`), {})
      await click('aside button[aria-label="Back"]')
      await waitFor(`document.querySelector('${detail} section a')`)
      assert.ok(
        await evaluate(`window.testStore.getState().pinnedFilters['jav-list']['jav-tag-11']`)
      )
      await click('aside button[aria-label="Forward"]')
      await waitFor(`!document.querySelector('${detail}')`)
    }

    // The same detail opened through a JAV card remains within the current search.
    await seedPins()
    await waitFor(`document.querySelector('.jav-card a[title="New studio"]')`)
    await evaluate(
      `document.querySelector('.jav-card a[title="New studio"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`
    )
    await click('[data-popper-placement] [aria-haspopup="dialog"]')
    await waitFor(`document.querySelector('${detail} section a')`)
    const preserved = new URL(await evaluate(`document.querySelector('${detail} a').href`))
    assert.equal(preserved.searchParams.get('studio_id'), '6')
    assert.equal(preserved.searchParams.get('tag_ids'), '11')
    assert.equal(preserved.searchParams.has('reset_filters'), false)
    await click(`${detail} section a`)
    await waitFor(`new URLSearchParams(location.search).get('series_id') === '8'`)
    assert.deepEqual(await evaluate('window.testStore.getState().javTags'), [11])
    assert.equal(await evaluate('window.testStore.getState().javStudioId'), 6)

    // A real new window inherits session storage; its reset link must still win.
    await studios()
    const studioLink = 'main a[title="New studio"]'
    await waitFor(`document.querySelector('${studioLink}')`)
    const href = await evaluate(`document.querySelector('${studioLink}').href`)
    assert.equal(new URL(href).searchParams.get('studio_id'), '7')
    assert.equal(new URL(href).searchParams.has('tag_ids'), false)
    await command('Runtime.evaluate', {
      expression: `window.linkTab = window.open(${JSON.stringify(href)}, '_blank')`,
      userGesture: true,
    })
    await waitFor(
      `window.linkTab?.testStore?.getState().javStudioId === 7 && window.linkTab.document.querySelector('.filter-chip')`
    )
    await waitFor(`!new URLSearchParams(window.linkTab.location.search).has('reset_filters')`)
    assert.deepEqual(await evaluate(`window.linkTab.testStore.getState().javTags`), [])
    assert.deepEqual(
      await evaluate(`window.linkTab.testStore.getState().pinnedFilters['jav-list']`),
      {}
    )
    assert.ok(await evaluate(`window.testStore.getState().pinnedFilters['jav-list']['jav-tag-11']`))
    const childSearch = await evaluate('window.linkTab.location.search')
    await evaluate('window.linkTab.close()')
    await click(studioLink)
    await waitFor(
      `new URLSearchParams(location.search).get('studio_id') === '7' && window.testStore.getState().javTab === 'list'`
    )
    assert.equal(await evaluate('location.search'), childSearch)

    // A copied URL in this tab also consumes reset intent, without an extra entry.
    await seedPins()
    const length = await evaluate('history.length')
    await command('Page.navigate', { url: href })
    await waitFor(
      `document.querySelector('.filter-chip') && window.testStore.getState().javStudioId === 7`
    )
    await waitFor(`!new URLSearchParams(location.search).has('reset_filters')`)
    assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters['jav-list']`), {})
    assert.equal(await evaluate('history.length'), length + 1)
    await click('.filter-chip__toggle')
    await reloadPage()
    await waitFor(`document.querySelector('.filter-chip--pinned')`)
    assert.equal(await evaluate('window.testStore.getState().javStudioId'), 7)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
