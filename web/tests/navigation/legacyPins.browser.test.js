import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'legacy pins survive failed migration and retry as stable IDs without extra history',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-legacy-pins-test',
      plugins: [
        {
          name: 'legacy-tag-catalog',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace(
              'createRoot(document',
              `;
          const fixtureFetch = window.fetch;
          window.allowTags = false;
          window.fetch = (input,init) => new URL(input,location.origin).pathname === '/tags'
            ? Promise.resolve(window.allowTags ? Response.json([{id:11,name:'Old'}])
              : Response.json({error_en:'Unavailable'},{status:503})) : fixtureFetch(input,init);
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
        'video-tag-Old':{selectedTags:['Old']}
      }},tagFilterMutations:[]},version:0}));
    `,
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=video&tag_ids=12`,
    })
    await waitFor(`document.querySelector('[role="alert"] button')`)
    assert.equal(await evaluate('window.testStore.getState().navigationReady'), false)
    assert.deepEqual(
      await evaluate(`window.testStore.getState().pinnedFilters.video['video-tag-Old']`),
      { selectedTags: ['Old'] }
    )
    const length = await evaluate('history.length')
    await evaluate(
      `window.allowTags = true; document.querySelector('[role="alert"] button').click()`
    )
    await waitFor(
      `window.testStore.getState().navigationReady && new URLSearchParams(location.search).get('tag_ids') === '11,12'`
    )
    assert.equal(await evaluate('history.length'), length)
    assert.deepEqual(await evaluate('window.testStore.getState().pinnedFilters.video'), {
      'video-tag-11': { videoTagIds: [11] },
    })
    await evaluate(`window.testStore.getState().setSearchTerm('after-migration')`)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'after-migration'`)
    assert.equal(await evaluate('history.length'), length + 1)
    await evaluate('history.back()')
    await waitFor(`window.testStore.getState().searchTerm === ''`)
    assert.deepEqual(await evaluate('window.testStore.getState().videoTagIds'), [11, 12])
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
