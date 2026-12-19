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
