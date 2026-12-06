import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'tag latency, failure and empty catalogs cannot change committed IDs or block history',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-query-hydration-test',
      plugins: [
        {
          name: 'delayed-tag-metadata',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace(
              'createRoot(document',
              `;
          const fixtureFetch = window.fetch;
          window.pendingTags = [];
          window.fetch = (input, init) => new URL(input,location.origin).pathname === '/tags'
            ? new Promise(resolve => window.pendingTags.push(resolve)) : fixtureFetch(input,init);
          window.finishTags = mode => {
            const tags = mode === 'empty' ? [] : [{id:11,name:'Loaded pin'},{id:12,name:'Loaded URL tag'}];
            for (const resolve of window.pendingTags.splice(0)) resolve(mode === 'failure'
              ? Response.json({error_en:'Unavailable'},{status:503}) : Response.json(tags));
          };
          createRoot(document`
            )
          },
        },
      ],
    })
    await command('Page.enable')
    await command('Page.addScriptToEvaluateOnNewDocument', {
      source: `
      sessionStorage.setItem('javboss-filter-pins',JSON.stringify({state:{pinnedFilters:{video:{
        'video-search':{searchTerm:'fixed'},'video-tag-11':{videoTagIds:[11]}
      }},tagFilterMutations:[]},version:0}));
    `,
    })
    for (const mode of ['success', 'failure', 'empty']) {
      await command('Page.navigate', { url: 'about:blank' })
      await waitFor(`location.href === 'about:blank'`)
      await command('Page.navigate', {
        url: `${origin}/tests/fixtures/app.html?view=video&search=old&tag_ids=12`,
      })
      await waitFor(`window.pendingTags?.length && window.testStore.getState().navigationReady`)
      await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '11,12'`)
      assert.deepEqual(await evaluate('window.testStore.getState().videoTagIds'), [11, 12])
      assert.deepEqual(await evaluate('window.testStore.getState().tags'), [])
      await waitFor(
        `window.requests.some(r => r.url.startsWith('/videos?') && new URL(r.url,location.origin).searchParams.get('tag_ids') === '11,12')`
      )
      const route = await evaluate('location.href')
      const length = await evaluate('history.length')
      const queries = await evaluate(
        `window.requests.filter(r => r.url.startsWith('/videos?')).length`
      )
      await evaluate(`window.finishTags('${mode}')`)
      await waitFor(
        mode === 'success'
          ? `window.testStore.getState().tags.length === 2`
          : mode === 'failure'
            ? `window.testStore.getState().error === 'Unavailable'`
            : `window.pendingTags.length === 0`
      )
      assert.equal(await evaluate('location.href'), route)
      assert.equal(await evaluate('history.length'), length)
      assert.equal(
        await evaluate(`window.requests.filter(r => r.url.startsWith('/videos?')).length`),
        queries
      )
      // Several commands may reach Router before its next render. Each snapshot
      // remains navigable, and the final committed query cannot be rolled back.
      await evaluate(`{
        const state = window.testStore.getState();
        for (const id of [1,2,3]) state.updateQuery({videoDirectoryId:id});
      }`)
      await waitFor(
        `new URLSearchParams(location.search).get('directory_id') === '3' && window.testStore.getState().videoDirectoryId === 3`
      )
      assert.equal(await evaluate('history.length'), length + 3)
      await evaluate('history.go(-2)')
      await waitFor(`window.testStore.getState().videoDirectoryId === 1`)
      assert.equal(await evaluate(`new URLSearchParams(location.search).get('directory_id')`), '1')
      await evaluate('history.go(2)')
      await waitFor(`window.testStore.getState().videoDirectoryId === 3`)
      assert.equal(await evaluate('history.length'), length + 3)
      if (mode === 'success') {
        await reloadPage()
        await waitFor(`window.testStore?.getState().navigationReady && window.pendingTags?.length`)
        assert.deepEqual(await evaluate('window.testStore.getState().videoTagIds'), [11, 12])
        await evaluate('history.back()')
        await waitFor(`window.testStore.getState().videoDirectoryId === 2`)
        await evaluate(`window.finishTags('success')`)
      }
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  }
)
