import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'idol solo works preference defaults on and persists independently of navigation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-solo-only',
    })
    const checkbox = `document.querySelector('input[name="idolSoloOnly"]')`
    const lastRequest = `window.requests?.filter(r=>r.url.startsWith('/jav/idols?')).at(-1)?.url`
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=jav&tab=idol&search=Test&page=2`,
    })
    await waitFor(`${checkbox}?.checked && ${lastRequest}?.includes('solo=1')`)
    await evaluate(`${checkbox}.click()`)
    await waitFor(`location.search.includes('page=1') && !${lastRequest}?.includes('solo=1')`)
    assert.equal(await evaluate("location.search.includes('idol_solo')"), false)
    assert.equal(await evaluate("localStorage.getItem('javboss.jav.idolSoloOnly')"), 'false')
    const request = new URL(await evaluate(lastRequest), origin)
    assert.equal(request.searchParams.get('search'), 'Test')
    assert.equal(request.searchParams.get('offset'), '0')
    await evaluate('history.back()')
    await waitFor(`${checkbox}?.checked === false && location.search.includes('page=2')`)
    await evaluate('history.forward()')
    await waitFor(`${checkbox}?.checked === false && location.search.includes('page=1')`)
    await reloadPage()
    await waitFor(
      `${checkbox}?.checked === false && ${lastRequest} && !${lastRequest}.includes('solo=1')`
    )
    await evaluate(`${checkbox}.click()`)
    await waitFor(`!location.search.includes('idol_solo') && ${lastRequest}?.includes('solo=1')`)
    assert.equal(await evaluate("localStorage.getItem('javboss.jav.idolSoloOnly')"), 'true')
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
