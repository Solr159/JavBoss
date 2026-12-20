import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'direct work and studio links retry after directory hydration and ignore the old response',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-detail-hydration-test',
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

for (const scenario of ['delete in detail', 'delete in video tab and go back', 'skip scraping']) {
  test(
    'work detail reloads its files while the stale list row is still visible: ' + scenario,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
      await waitFor(
        'document.querySelector(".jav-card button") && window.testStore.getState().directories.length'
      )
      await evaluate(`{
        const original = window.fetch
        window.detailReads = 0
        window.fetch = async (input, init) => {
          const path = new URL(input, location.origin).pathname
          if (path === '/videos/5/jav-scrape') return Response.json({jav_scrape_override: ':skip'})
          if (path === '/jav') {
            await new Promise(resolve => window.finishList = resolve)
            return Response.json({items: [], total: 0})
          }
          if (path === '/jav/items/1') {
            window.detailReads++
            return Response.json({id: 1, code: 'ABC-001', title: 'Updated work', videos: []})
          }
          return original(input, init)
        }
        window.testStore.setState(state => ({javItems: [{...state.javItems[0],
          videos: [{id: 5, location_id: 8, jav_id: 1, filename: 'deleted.mp4', path: '/dir/deleted.mp4'}]
        }]}))
      }`)
      await evaluate("document.querySelector('.jav-card button').click()")
      const dialog = 'document.querySelector("[role=dialog]")'
      await waitFor(dialog + '?.innerText.includes("deleted.mp4")')
      assert.equal(await evaluate('window.detailReads'), 0)
      if (scenario === 'delete in video tab and go back') {
        await evaluate("window.testStore.getState().updateQuery({viewMode:'video'})")
        await waitFor('location.search.includes("view=video") && !' + dialog)
        await evaluate('window.testStore.getState().removeVideoLocations(["loc:8"])')
        await evaluate('history.back()')
      } else if (scenario === 'skip scraping') {
        await evaluate(`window.testStore.getState().saveVideoScrapeSettings(
          window.testStore.getState().javItems[0].videos[0], {mode:'skip'}
        )`)
      } else {
        await evaluate('void window.testStore.getState().removeVideoLocations(["loc:8"])')
      }
      await waitFor('window.finishList && ' + dialog + '?.innerText.includes("Updated work")')
      assert.equal(await evaluate('window.testStore.getState().javItems.length'), 1)
      await evaluate('window.finishList()')
      await waitFor('window.testStore.getState().javItems.length === 0')
      assert.equal(await evaluate('window.detailReads'), 1)
      assert.equal(await evaluate(dialog + '.innerText.includes("deleted.mp4")'), false)
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  )
}
