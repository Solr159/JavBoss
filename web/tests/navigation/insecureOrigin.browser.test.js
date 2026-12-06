import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'navigation renders on insecure HTTP and keeps session identifiers stable until reload',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-insecure-navigation-test',
      chromeArgs: ['--host-resolver-rules=MAP javboss.test 127.0.0.1', '--no-proxy-server'],
      plugins: [
        {
          name: 'allow-insecure-test-host',
          config() {
            return { server: { allowedHosts: ['javboss.test'] } }
          },
        },
      ],
    })
    const marker = 'history.state.usr.__javbossNavigationCommit'
    const prefix = `String(${marker}).split(':')[0]`
    for (const insecure of [true, false]) {
      const base = insecure ? origin.replace('127.0.0.1', 'javboss.test') : origin
      await command('Page.navigate', { url: `${base}/tests/fixtures/app.html?view=jav` })
      await waitFor(
        `window.testStore?.getState().navigationReady && document.querySelector('.filter-search input')`
      )
      assert.equal(await evaluate('isSecureContext'), !insecure)
      assert.equal(await evaluate('typeof crypto.randomUUID'), insecure ? 'undefined' : 'function')
      const initialLength = await evaluate('history.length')
      await evaluate(`window.testStore.getState().setJavSearchTerm('first')`)
      await waitFor(`new URLSearchParams(location.search).get('search') === 'first'`)
      const session = await evaluate(prefix)
      assert.match(session, insecure ? /^[0-9a-f]{32}$/ : /^[0-9a-f-]{36}$/)
      await evaluate(`window.testStore.getState().toggleFilterPin('jav-search')`)
      await evaluate(`window.testStore.getState().updateQuery({javPrefix:'ABC'})`)
      await waitFor(`new URLSearchParams(location.search).get('prefix') === 'ABC'`)
      assert.equal(await evaluate(prefix), session)
      assert.equal(await evaluate('history.length'), initialLength + 2)
      await evaluate('history.back()')
      await waitFor(`window.testStore.getState().javPrefix === ''`)
      assert.equal(
        await evaluate(
          `window.testStore.getState().pinnedFilters['jav-list']['jav-search'].javSearchTerm`
        ),
        'first'
      )
      await evaluate('history.forward()')
      await waitFor(`window.testStore.getState().javPrefix === 'ABC'`)
      await reloadPage()
      await waitFor(
        `window.testStore?.getState().navigationReady && window.testStore.getState().javPrefix === 'ABC'`
      )
      await evaluate(`window.testStore.getState().updateQuery({javPrefix:'DEF'})`)
      await waitFor(`new URLSearchParams(location.search).get('prefix') === 'DEF'`)
      assert.notEqual(await evaluate(prefix), session)
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  }
)
