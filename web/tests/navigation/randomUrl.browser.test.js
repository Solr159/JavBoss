import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'random URLs normalize without extra history and keep synchronizing with persisted pins',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-random-url-test',
    })
    await command('Page.enable')
    await command('Page.addScriptToEvaluateOnNewDocument', {
      source: `
        sessionStorage.setItem('javboss-filter-pins', JSON.stringify({state:{
          pinnedFilters:{'jav-list':{'jav-prefix':{javPrefix:'ABC'}}}, tagFilterMutations:[]
        },version:0}));
        window.historyPushes = 0;
        const push = history.pushState.bind(history);
        history.pushState = (...args) => {window.historyPushes++; return push(...args)};
      `,
    })
    for (const view of ['jav', 'video']) {
      for (const query of ['random=1', 'random=1&seed=bad', 'seed=123', 'random=1&seed=123']) {
        const random = query === 'random=1&seed=123'
        await command('Page.navigate', { url: 'about:blank' })
        await waitFor(`location.href === 'about:blank'`)
        await command('Page.navigate', {
          url: `${origin}/tests/fixtures/app.html?view=${view}&${query}`,
        })
        await waitFor(
          `document.querySelector('.filter-search input') && window.requests.some(r => r.url.startsWith('/${view === 'jav' ? 'jav' : 'videos'}?'))`
        )
        await waitFor(
          `new URLSearchParams(location.search).has('random') === ${random} && new URLSearchParams(location.search).has('seed') === ${random}`
        )
        assert.equal(await evaluate('window.historyPushes'), 0, `${view}: ${query}`)
        assert.equal(
          await evaluate(
            `window.testStore.getState().${view === 'jav' ? 'javRandomMode' : 'randomMode'}`
          ),
          random
        )
        assert.equal(
          await evaluate(
            `window.testStore.getState().${view === 'jav' ? 'javRandomSeed' : 'randomSeed'}`
          ),
          random ? 123 : null
        )
        if (view === 'jav')
          assert.equal(await evaluate(`new URLSearchParams(location.search).get('prefix')`), 'ABC')
        const before = await evaluate('history.length')
        await evaluate(
          `window.testStore.getState().${view === 'jav' ? 'setJavSearchTerm' : 'setSearchTerm'}('review-check')`
        )
        await waitFor(`new URLSearchParams(location.search).get('search') === 'review-check'`)
        assert.equal(await evaluate('history.length'), before + 1)
        await waitFor(
          `window.requests.some(r => r.url.startsWith('/${view === 'jav' ? 'jav' : 'videos'}?') && r.url.includes('review-check'))`
        )
        await evaluate('history.back()')
        await waitFor(`!new URLSearchParams(location.search).has('search')`)
        assert.equal(await evaluate(`new URLSearchParams(location.search).has('random')`), random)
        await evaluate('history.forward()')
        await waitFor(`new URLSearchParams(location.search).get('search') === 'review-check'`)
        assert.equal(await evaluate('history.length'), before + 1)
        if (query === 'random=1') {
          await evaluate(
            `[...document.querySelectorAll('button.filter-action-button')].find(b => b.textContent === 'Random').click()`
          )
          await waitFor(
            `new URLSearchParams(location.search).get('random') === '1' && Number(new URLSearchParams(location.search).get('seed')) > 0`
          )
          assert.equal(
            await evaluate(
              `Number(new URLSearchParams(location.search).get('seed')) === window.testStore.getState().${view === 'jav' ? 'javRandomSeed' : 'randomSeed'}`
            ),
            true
          )
        }
        assert.deepEqual(await evaluate('window.appErrors'), [])
      }
    }
  }
)
