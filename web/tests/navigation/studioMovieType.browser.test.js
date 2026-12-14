import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'studio movie types filter independently and survive navigation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-studio-movie-type',
    })
    const buttons = `document.querySelectorAll('[aria-label="片商作品类型"] button, [aria-label="Studio movie type"] button')`
    const lastRequest = `window.requests?.filter(r=>r.url.startsWith('/jav/studios?')).at(-1)?.url`
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=jav&tab=studio&search=Test&movie_type=censored&page=2`,
    })
    await waitFor(`${buttons}.length===3 && ${lastRequest}?.includes('movie_type=censored')`)
    assert.equal(await evaluate(`${buttons}[1].getAttribute('aria-pressed')`), 'true')
    await evaluate(`${buttons}[2].click()`)
    await waitFor(
      `location.search.includes('movie_type=uncensored') && ${lastRequest}?.includes('movie_type=uncensored')`
    )
    assert.equal(await evaluate(`document.querySelectorAll(".filter-clear-button").length`), 0)
    const request = new URL(await evaluate(lastRequest), origin)
    assert.equal(request.searchParams.get('search'), 'Test')
    assert.equal(request.searchParams.get('offset'), '0')
    assert.equal(await evaluate('window.testStore.getState().javMovieType'), '')
    await evaluate('history.back()')
    await waitFor(
      `location.search.includes('movie_type=censored') && ${buttons}[1]?.getAttribute('aria-pressed')==='true'`
    )
    await evaluate('history.forward()')
    await waitFor(
      `location.search.includes('movie_type=uncensored') && ${buttons}[2]?.getAttribute('aria-pressed')==='true'`
    )
    await reloadPage()
    await waitFor(
      `${buttons}[2]?.getAttribute('aria-pressed')==='true' && ${lastRequest}?.includes('movie_type=uncensored')`
    )
    await evaluate(`${buttons}[0].click()`)
    await waitFor(
      `!location.search.includes('movie_type') && !${lastRequest}?.includes('movie_type')`
    )
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
