import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'appending keeps existing cards stable and selecting only updates the chosen card',
  { skip: browserUnavailable, timeout: 90000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-list-rendering',
    })
    for (const [view, items, field, checkbox] of [
      ['video', 'videos', 'duration_sec', '.video-card input[type=checkbox]'],
      ['jav', 'javItems', 'duration_min', '.jav-card [role=checkbox]'],
      ['jav&tab=idol', 'idolItems', 'work_count'],
      ['jav&tab=studio', 'studioItems', 'work_count'],
      ['jav&tab=series', 'seriesItems', 'work_count'],
    ]) {
      await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=${view}` })
      await waitFor(`window.testStore?.getState().${items}Key && !window.cardReads`)
      // Observe a display field so React reusing the same DOM cannot mask a rerender.
      await evaluate(`{
        window.cardReads = new Set()
        window.entry = id => ({
          id, location_id:id, directory:{id:1,path:'/videos'}, filename:'Entry-'+id+'.mp4',
          path:'Entry-'+id+'.mp4',code:'ABC-'+(100+id),title:'Entry-'+id,name:'Entry-'+id,
          tags:[],idols:[],videos:[],
          get ${field}(){window.cardReads.add(id);return 120}
        })
        window.testStore.setState({${items}:[entry(1),entry(2)]})
      }`)
      await waitFor('window.cardReads.size === 2')
      await evaluate(`window.cardReads.clear()
        window.testStore.setState(state=>({${items}:[...state.${items},entry(3)]}))`)
      await waitFor('window.cardReads.has(3)')
      assert.deepEqual(await evaluate('[...window.cardReads]'), [3], view)
      if (view === 'jav') {
        await evaluate(`window.cardReads.clear()
          window.testStore.setState({
            pinnedFilters: {video:{'video-search':{searchTerm:'Other'}}},
            tagFilterMutations: [{kind:'video',id:7,to:null}],
            deletedFavoriteGroups: {idol:[3]}
          })`)
        await waitFor('window.testStore.getState().pinnedFilters.video')
        assert.deepEqual(
          await evaluate('[...window.cardReads]'),
          [],
          'unrelated video and idol filters'
        )
      }
      if (!checkbox) continue
      await evaluate(`window.cardReads.clear();document.querySelector('${checkbox}').click()`)
      await waitFor('window.cardReads.has(1)')
      assert.deepEqual(await evaluate('[...window.cardReads]'), [1], view)
    }
  }
)

test(
  'scan progress updates the panel without revisiting the works grid or reloading the query',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-list-rendering',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor('document.querySelector(".jav-card")')
    const panel = `document.querySelector('[aria-label="Directory scan progress"]')`
    const queries = "window.requests.filter(r => r.url.startsWith('/jav?')).length"
    await evaluate(`{
      const original = window.fetch
      window.directory = {id:1, path:'/videos', enabled:true, work_status:'scanning', scanned_file_count:17}
      window.fetch = (input, init) => new URL(input, location.origin).pathname === '/directories'
        ? Promise.resolve(Response.json([window.directory]))
        : original(input, init)
      void window.testStore.getState().loadDirectories()
    }`)
    await waitFor(`${panel}?.textContent.includes('17')`)
    await evaluate(`{
      // The grid reads the key even if React.memo skips rendering the card.
      window.keyReads = 0
      window.testStore.setState(state => ({
        javItems: [...state.javItems, { ...state.javItems[0], code:"ABC-002", get id(){ window.keyReads++; return 2 } }]
      }))
    }`)
    await waitFor('window.keyReads > 0')
    const initial = await evaluate(queries)
    await evaluate('window.keyReads = 0; window.directory.scanned_file_count = 1234')
    await waitFor(`${panel}?.textContent.includes('1234')`)
    assert.equal(await evaluate('window.keyReads'), 0)
    assert.equal(await evaluate(queries), initial)

    await evaluate(
      `window.directory.enabled = false; void window.testStore.getState().loadDirectories()`
    )
    await waitFor(`${queries} > ${initial}`)
    await evaluate(
      `window.directory.work_status = 'idle'; void window.testStore.getState().loadDirectories()`
    )
    await waitFor(`!${panel}`)
  }
)
