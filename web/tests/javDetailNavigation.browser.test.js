import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from './helpers/browser.js'

test(
  'JAV detail restores after filter links, nested studio details, reload and direct links',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-history-test',
    })
    const modal = `document.querySelector('[role="dialog"][aria-labelledby="jav-detail-title-1"]')`
    const scroll = `${modal}.querySelector('.overflow-y-auto')`
    const fixture = `${origin}/tests/fixtures/javDetailNavigation.html`
    await command('Page.navigate', { url: `${fixture}?view=jav` })
    await waitFor(`document.querySelector('.jav-card button')`)
    const loadId = await evaluate('window.fixtureLoadId')
    await evaluate(`window.scrollTo(0,420); document.querySelector('.jav-card button').click()`)
    await waitFor(modal)
    await waitFor(`document.title === 'ABC-001 Test JAV'`)
    assert.ok((await evaluate('location.search')).includes('jav_detail=1'))
    assert.equal(
      await evaluate('window.javDetailRequests'),
      0,
      'opening a card uses its data immediately'
    )
    await evaluate(`${scroll}.scrollTop = 250`)
    await waitFor('history.state.usr.__javbossJavDetail?.scrollTop === 250')
    for (const [label, param] of [
      ['Test studio', 'studio_id=2'],
      ['Test series', 'series_id=3'],
      ['Test actress', 'idol_ids=4'],
      ['Tag 1', 'tag_ids=1'],
    ]) {
      await evaluate(
        `[...${modal}.querySelectorAll('a')].find(a => a.textContent.trim() === '${label}').click()`
      )
      await waitFor(`!${modal} && !location.search.includes('jav_detail=')`)
      assert.ok((await evaluate('location.search')).includes(param), `filter URL contains ${param}`)
      assert.equal(
        await evaluate('window.fixtureLoadId'),
        loadId,
        'internal links do not reload the page'
      )
      await evaluate('history.back()')
      await waitFor(modal)
      assert.equal(await evaluate(`${scroll}.scrollTop`), 250)
    }
    // Resolved samples must be available before restoring a position below the original content.
    await evaluate('window.releaseSampleImages()')
    await waitFor(`${scroll}.scrollHeight - ${scroll}.clientHeight > 1800`)
    await evaluate(`${scroll}.scrollTop = 1800`)
    await waitFor('history.state.usr.__javbossJavDetail?.scrollTop === 1800')
    await evaluate(
      `[...${modal}.querySelectorAll('a')].find(a => a.textContent.trim() === 'Test actress').click()`
    )
    await waitFor(`!${modal}`)
    await evaluate('history.back()')
    await waitFor(`${modal} && ${scroll}.scrollTop === 1800`)
    // A reload has no image cache; don't overwrite the saved position with the clamped value.
    await reloadPage()
    await waitFor(`${modal} && window.releaseSampleImages`)
    assert.equal(await evaluate('history.state.usr.__javbossJavDetail.scrollTop'), 1800)
    await evaluate('window.releaseSampleImages()')
    await waitFor(`${scroll}.scrollTop === 1800`)
    await evaluate(`${scroll}.scrollTop = 250`)
    await waitFor('history.state.usr.__javbossJavDetail?.scrollTop === 250')
    // A second detail layer must return to JAV details before closing to the list.
    await evaluate(`document.querySelector('#nested-studio').click()`)
    await waitFor('location.search.includes("studio_detail=2")')
    await waitFor(`document.title === 'Test studio'`)
    await evaluate('history.back()')
    await waitFor(`!location.search.includes('studio_detail=') && ${modal}`)
    await waitFor(`document.title === 'ABC-001 Test JAV'`)
    assert.equal(await evaluate(`${scroll}.scrollTop`), 250)
    await evaluate('history.forward()')
    await waitFor('location.search.includes("studio_detail=2")')
    await evaluate(`document.querySelector('[role="dialog"][aria-label] a').click()`)
    await waitFor(`!${modal} && location.search.includes('studio_id=2')`)
    await evaluate('history.back()')
    await waitFor('location.search.includes("studio_detail=2")')
    await evaluate(
      `document.querySelector('[role="dialog"][aria-label] button[aria-label]').click()`
    )
    await waitFor(`!location.search.includes('studio_detail=') && ${modal}`)
    await reloadPage()
    await waitFor(modal)
    assert.equal(await evaluate(`${scroll}.scrollTop`), 250)
    await evaluate(`${modal}.querySelector('button[aria-label]').click()`)
    await waitFor(`!${modal} && !location.search.includes('jav_detail=')`)
    await command('Page.navigate', { url: `${fixture}?view=jav&jav_detail=1` })
    await waitFor(modal)
    await waitFor(`document.title === 'ABC-001 Test JAV'`)
    assert.ok(
      await evaluate('window.javDetailRequests > 0'),
      'direct links load detail without requiring the item in the list'
    )
    await evaluate(`${modal}.querySelector('button[aria-label]').click()`)
    await waitFor(`!${modal} && !location.search.includes('jav_detail=')`)
    // Matching the existing filters still creates a result entry over the modal.
    await command('Page.navigate', { url: `${fixture}?view=jav&studio_id=2&jav_detail=1` })
    await waitFor(modal)
    await evaluate(
      `[...${modal}.querySelectorAll('a')].find(a => a.textContent.trim() === 'Test studio').click()`
    )
    await waitFor(`!${modal} && location.search.includes('studio_id=2')`)
    await evaluate('history.back()')
    await waitFor(modal)
    const star = `${modal}.querySelector(':is(section[aria-label="操作"], section[aria-label="Actions"]) button svg[data-testid="StarRoundedIcon"]')`
    await evaluate(
      `window.testStore.setState({javItems: []}); window.testStore.getState().patchJavFavoriteCount('jav', 1, [7], null)`
    )
    await waitFor(star)
    await waitFor('window.cachedDetail?.favorite_count === 1')
    await evaluate(
      `window.testStore.setState({javItems: [{...window.cachedDetail}], javTotal: 1}); window.testStore.getState().patchJavFavoriteCount('jav', 1, [], 7)`
    )
    await waitFor(`!${star} && window.cachedDetail?.favorite_count === 0`)
    assert.equal(
      await evaluate('window.testStore.getState().javItems.length'),
      0,
      'detail updates even after removal from its list'
    )
    await evaluate(`window.testStore.getState().patchJavFavoriteCount('jav', 1, [7], null)`)
    await waitFor(star)
    await evaluate(`window.testStore.getState().invalidateJavFavoriteCounts('jav')`)
    await waitFor(`!${star} && window.cachedDetail?.favorite_count === 0`)
    const seriesStar = `document.querySelector('#favorite-series svg[data-testid="StarRoundedIcon"]')`
    await evaluate(`window.testStore.getState().patchJavFavoriteCount('series', 3, [7], null)`)
    await waitFor(seriesStar)
    await evaluate(`window.testStore.getState().invalidateJavFavoriteCounts('series')`)
    await waitFor(`!${seriesStar}`)
    // Removing one group must retain the star when another membership remains.
    await evaluate(
      `window.favoriteSelections.series = [9]; window.testStore.getState().invalidateJavFavoriteCounts('series')`
    )
    await waitFor(seriesStar)
    await command('Page.navigate', { url: `${fixture}?view=jav&prefix=ABC&jav_detail=1` })
    await waitFor(modal)
    const idolLink = `[...${modal}.querySelectorAll('a')].find(a => a.textContent.trim() === 'Test actress')`
    assert.ok(!(await evaluate(`${idolLink}.href`)).includes('prefix='))
    await evaluate(`${idolLink}.click()`)
    await waitFor(`!${modal} && location.search.includes('idol_ids=4')`)
    assert.ok(
      !(await evaluate('location.search')).includes('prefix='),
      'ordinary actress clicks clear the same prefix as the anchor URL'
    )
    await command('Page.navigate', { url: `${fixture}?view=jav&jav_detail=99` })
    await waitFor(`document.querySelector('[role="alert"]')`)
    await evaluate(`document.querySelector('[role="dialog"] button').click()`)
    await waitFor(`!document.querySelector('[role="dialog"]')`)
  }
)

test(
  'sample images can be refreshed from empty and survive a failed retry',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-history-test',
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javDetailNavigation.html?view=jav`,
    })
    await waitFor("document.querySelector('.jav-card button')")
    await evaluate(`
    const originalFetch = window.fetch
    window.refreshCalls = 0
    window.fetch = (url, options) => {
      if (url === '/jav/items/1/sample-images') return Promise.resolve(Response.json({sample_images:[]}))
      if (url === '/jav/items/1/sample-images?refresh=1' && options.method === 'POST') {
        window.refreshCalls++
        return new Promise(resolve => { window.finishRefresh = resolve })
      }
      return originalFetch(url, options)
    }
    document.querySelector('.jav-card button').click()
  `)
    const section = `document.querySelector('section[aria-labelledby$="-sample-images"]')`
    const button = `${section}?.querySelector('button')`
    const image = `${section}?.querySelector('img')`
    await waitFor(`${button}?.disabled === false`)
    assert.deepEqual(
      await evaluate(
        `[...${section}.parentElement.querySelectorAll(':scope > section h3')].map(h => h.textContent)`
      ),
      ['Stills', 'Video screenshots', 'Related videos']
    )
    const hint = `document.querySelector('section[aria-labelledby$="-screenshots"] > div')`
    await waitFor(`${hint}?.textContent.includes('No screenshots yet. Press E ')`)
    assert.ok((await evaluate(`${hint}.offsetHeight`)) < 112)
    await evaluate(`window.testStore.setState(({ config }) => ({
      config: { ...config, player_hotkeys: [{ action: 'screenshot', key: 'k', amount: 0 }] }
    }))`)
    await waitFor(
      `${hint}.textContent.includes('Press K while playing with the MPV player or web player')`
    )
    await evaluate(`${button}.click()`)
    await waitFor(`window.refreshCalls === 1 && ${button}.disabled`)
    await evaluate('window.finishRefresh(Response.json({sample_images:[{detail_url:"new.jpg"}]}))')
    await waitFor(`${image}?.src.includes('/thumbnail?v=')`)
    const src = await evaluate(`${image}.src`)
    await evaluate(`${button}.click()`)
    await waitFor(`window.refreshCalls === 2 && ${button}.disabled`)
    assert.equal(await evaluate(`${image}.src`), src)
    await evaluate('window.finishRefresh(Response.json({error_en:"Unavailable"}, {status:502}))')
    await waitFor(`${section}.querySelector('[role="alert"]') && !${button}.disabled`)
    assert.equal(await evaluate(`${image}.src`), src)
    await evaluate(`${button}.click()`)
    await waitFor('window.refreshCalls === 3')
    await evaluate(
      'window.finishRefresh(Response.json({sample_images:[{detail_url:"other.jpg"}]}))'
    )
    await waitFor(
      `${image}.src !== ${JSON.stringify(src)} && !${section}.querySelector('[role="alert"]')`
    )
    await evaluate(`${button}.click()`)
    await waitFor('window.refreshCalls === 4')
    await evaluate('window.finishRefresh(Response.json({sample_images:[{detail_url:"new.jpg"}]}))')
    await waitFor(`${image}.src === ${JSON.stringify(src)}`)

    // Reopening should show the current card immediately and recheck the server.
    await evaluate('history.back()')
    await waitFor(`!${section}`)
    await evaluate(`
      window.testStore.setState(({ javItems }) => ({
        javItems: javItems.map(item => ({...item, sample_images: [{detail_url:'card.jpg'}]}))
      }))
      const previousFetch = window.fetch
      window.stillRequests = 0
      window.fetch = (url, options) => {
        if (url !== '/jav/items/1/sample-images') return previousFetch(url, options)
        window.stillRequests++
        return new Promise(resolve => { window.finishLoad = resolve })
      }
    `)
    await evaluate("document.querySelector('.jav-card button').click()")
    await waitFor(`window.finishLoad && ${image}?.src && ${button}.disabled`)
    assert.notEqual(await evaluate(`${image}.src`), src)
    await evaluate(
      'window.finishLoad(Response.json({sample_images:[{detail_url:"one.jpg"},{detail_url:"two.jpg"}]}))'
    )
    await waitFor(`${section}.querySelectorAll('img').length === 2 && !${button}.disabled`)
    assert.equal(await evaluate('window.stillRequests'), 1)
  }
)
