import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'direct work and studio links retry after directory hydration and ignore the old response',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      plugins: [
        {
          name: 'delay-directory-and-detail',
          enforce: 'pre',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace(
              'createRoot(document',
              `
            const original = window.fetch
            const directories = new Promise(resolve => window.loadDirectories = resolve)
            const firstDetail = new Promise(resolve => window.releaseOldDetail = resolve)
            window.detailCalls = 0
            window.fetch = async (input, init) => {
              const path = new URL(input, location.origin).pathname
              if (path === '/directories') await directories
              if (path === '/jav/items/99' || path === '/jav/studios/99') {
                const first = ++window.detailCalls === 1
                if (first) await firstDetail
                const name = first ? 'Stale' : 'Hydrated'
                return Response.json({id:99, name, title:name, code:'TEST-099', videos:[], series: path.includes('studios') ? [] : null})
              }
              return original(input, init)
            }
            createRoot(document`
            )
          },
        },
      ],
    })
    for (const type of ['jav', 'studio']) {
      await command('Page.navigate', { url: 'about:blank' })
      await waitFor("location.href === 'about:blank'")
      await command('Page.navigate', {
        url: origin + '/tests/fixtures/app.html?view=jav&' + type + '_detail=99',
      })
      await waitFor('window.detailCalls === 1')
      await evaluate('window.loadDirectories()')
      await waitFor(`document.querySelector('[role="dialog"]')?.innerText.includes('Hydrated')`)
      await evaluate(
        'window.releaseOldDetail(); new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))'
      )
      assert.equal(await evaluate('window.detailCalls'), 2)
      assert.equal(
        await evaluate(
          `window.testStore.getState().details.peek('${type}',99).${type === 'jav' ? 'title' : 'name'}`
        ),
        'Hydrated'
      )
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  }
)
