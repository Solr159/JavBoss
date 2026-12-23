import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'random tag counts follow the sample and retain its seed when applied, restored and refreshed',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-random-tag-filter-test',
      plugins: [
        {
          name: 'random-tag-counts',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace(
              'createRoot(document',
              `;
          const fixtureFetch = window.fetch;
          window.fetch = (input,init) => {
            const url = new URL(input,location.origin);
            if (url.pathname !== '/jav/tag-options') return fixtureFetch(input,init);
            window.requests.push({url:url.pathname+url.search});
            const random = url.searchParams.get('sort') === 'random';
            const seed = url.searchParams.get('seed');
            const selected = url.searchParams.get('tag_ids');
            return Promise.resolve(Response.json([
              {id:11,name:'Sample tag',count:random ? selected ? 2 : 3 : 100,provider:1},
              {id:12,name:'Outside sample',count:random && seed === '42' ? 0 : 9,provider:1}
            ]));
          };
          createRoot(document`
            )
          },
        },
      ],
    })
    const trigger = `document.querySelector('.filter-topbar button[aria-label="Tags"][aria-haspopup="dialog"]')`
    const form = `document.querySelector('form[aria-label="Tag filter"]')`
    const ready = () =>
      waitFor(`${form}?.querySelector('button[type="submit"]')?.disabled === false`)
    const open = async () => {
      await waitFor(trigger)
      await evaluate(`${trigger}.click()`)
      await ready()
    }
    const tag = (name) =>
      `[...${form}.querySelectorAll('label')].find(el => el.querySelector('.skeuo-tag-label').textContent === '${name}')`
    const sample = tag('Sample tag'),
      outside = tag('Outside sample')
    const params = async () =>
      new URL(
        await evaluate(
          `window.requests.filter(r=>r.url.startsWith('/jav/tag-options?')).at(-1).url`
        ),
        origin
      ).searchParams
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=jav&random=1&seed=42`,
    })
    await open()
    assert.equal((await params()).get('seed'), '42')
    assert.equal(
      (await params()).get('limit'),
      String(await evaluate('window.testStore.getState().javPageSize'))
    )
    assert.equal(await evaluate(`${outside}.querySelector('input').disabled`), true)
    assert.equal(await evaluate(`${sample}.querySelector('.skeuo-tag-count').textContent`), '3')
    await evaluate(`${sample}.querySelector('input').click()`)
    await ready()
    assert.equal((await params()).get('seed'), '42')
    assert.equal((await params()).get('tag_ids'), '11')
    assert.equal(await evaluate(`${sample}.querySelector('.skeuo-tag-count').textContent`), '2')
    const before = await evaluate('history.length')
    await evaluate(`${form}.querySelector('button[type="submit"]').click()`)
    await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '11'`)
    assert.equal(await evaluate('window.testStore.getState().javRandomSeed'), 42)
    assert.equal(await evaluate('history.length'), before + 1)
    await waitFor(
      `window.requests.some(r=>r.url.startsWith('/jav?') && r.url.includes('seed=42') && r.url.includes('tag_ids=11') && r.url.includes('sort=random'))`
    )
    await evaluate('history.back()')
    await waitFor(`window.testStore.getState().javTags.length === 0`)
    assert.equal(await evaluate('window.testStore.getState().javRandomSeed'), 42)
    await evaluate('history.forward()')
    await waitFor(`window.testStore.getState().javTags[0] === 11`)
    await reloadPage()
    await open()
    assert.equal((await params()).get('seed'), '42')
    assert.equal((await params()).get('tag_ids'), '11')
    // Changing the committed random query while open must invalidate its counts.
    await evaluate('window.testStore.getState().updateQuery({javRandomSeed:99})')
    await waitFor(`${outside}?.querySelector('input').disabled === false`)
    assert.equal((await params()).get('seed'), '99')
    await evaluate('window.testStore.getState().updateQuery({javRandomMode:false})')
    await waitFor(`${sample}?.querySelector('.skeuo-tag-count').textContent === '100'`)
    assert.equal((await params()).has('seed'), false)
    assert.equal((await params()).has('limit'), false)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
