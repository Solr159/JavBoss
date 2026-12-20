import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'topbar tag picker preserves filters, refreshes tag availability and applies only on submit',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-tag-filter-test',
    })
    await command('Page.bringToFront')
    // Headless Chrome can activate the tab without sending focus events to the page.
    await command('Emulation.setFocusEmulationEnabled', { enabled: true })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=jav&search=Test&prefix=ABC&studio_id=7&series_id=8&idol_ids=9&actor_counts=1&movie_type=censored&favorite_group_id=4&favorite_rating_min=2&favorite_rating_max=4`,
    })
    const installMock = async () => {
      await waitFor(`document.querySelector('.filter-topbar button[aria-label="Tags"]')`)
      await evaluate(`(() => {
        const original = window.fetch;
        window.fetch = async (input, init) => {
          const url = new URL(input, location.origin);
          if (url.pathname === '/jav/tag-categories') return Response.json([
            { id: 2, name: '角色', sort_order: 2 },
            { id: 3, name: 'Empty category', sort_order: 3 },
            { id: 1, name: '主题', sort_order: 0 },
          ]);
          if (url.pathname !== '/jav/tag-options') return original(input, init);
          window.requests.push({ url: url.pathname + url.search });
          if (window.failTags) return Response.json({ error_en: 'Tag request failed' }, { status: 500 });
          const ids = (url.searchParams.get('tag_ids') || '').split(',');
          const items = [
            { id: 11, name: 'First tag', count: 7, provider: 1, category_id: 1, category: '主题' },
            { id: 12, name: 'Second tag', count: ids.includes('11') ? 0 : 3, provider: 1, category_id: 1, category: '主题' },
            { id: 13, name: 'Empty tag', count: 0, provider: 1, category_id: 3, category: 'Empty category' },
            { id: 14, name: 'Role tag', count: 2, provider: 1, category_id: 2, category: '角色' },
            { id: 15, name: 'Default tag', count: 1, provider: 1 },
          ];
          if (window.holdTags) return new Promise(resolve => {
            window.pendingTags.push(() => resolve(Response.json(items)));
          });
          return Response.json(items);
        };
      })()`)
    }
    const open = async () => {
      await evaluate(
        `document.querySelector('.filter-topbar button[aria-label="Tags"]').focus(); document.querySelector('.filter-topbar button[aria-label="Tags"]').click()`
      )
      await waitFor(
        `document.querySelector('form[aria-label="Tag filter"] input[type="checkbox"]')`
      )
    }
    const click = (id) =>
      evaluate(
        `[...document.querySelectorAll('form[aria-label="Tag filter"] label')].find(label => label.querySelector('.skeuo-tag-label').textContent === ${JSON.stringify({ 11: 'First tag', 12: 'Second tag', 13: 'Empty tag', 14: 'Role tag', 15: 'Default tag' }[id])}).querySelector('input').click()`
      )
    const ready = () =>
      waitFor(
        `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]')?.disabled === false`
      )
    const submit = async () => {
      await ready()
      await evaluate(
        `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]').click()`
      )
    }
    const tagState = (name) =>
      evaluate(`(() => {
      const label = [...document.querySelectorAll('form[aria-label="Tag filter"] label')].find(el => el.querySelector('.skeuo-tag-label').textContent === ${JSON.stringify(name)});
      return { disabled: label.querySelector('input').disabled, count: label.querySelector('.skeuo-tag-count').textContent };
    })()`)
    const selected = () =>
      evaluate(
        `[...document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]:checked')].map(i => i.closest('label').querySelector('.skeuo-tag-label').textContent)`
      )
    await installMock()
    await evaluate(`document.body.style.minHeight = '200vh'`)
    const pageWidth = await evaluate('document.documentElement.clientWidth')
    await open()
    await waitFor(
      `document.querySelector('[role="dialog"][aria-label="Tag filter"]')?.contains(document.activeElement)`
    )
    assert.equal(await evaluate('document.documentElement.clientWidth'), pageWidth)
    assert.equal(
      await evaluate(
        `[document.body, document.documentElement].some(el => ['hidden', 'clip'].includes(getComputedStyle(el).overflowY))`
      ),
      false,
      'opening the picker preserves the page scrollbar'
    )
    const tagLayout = () =>
      evaluate(`(() => {
      const labels = [...document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]')].map(input => input.closest('label').getBoundingClientRect());
      return { sameRow: Math.abs(labels[0].top - labels[1].top) < 1, horizontal: labels[1].left >= labels[0].right, wrapped: labels[1].top >= labels[0].bottom };
    })()`)
    assert.deepEqual(await tagLayout(), { sameRow: true, horizontal: true, wrapped: false })
    await evaluate(`document.querySelector('form[aria-label="Tag filter"]').style.width = '180px'`)
    assert.equal((await tagLayout()).wrapped, true)
    await evaluate(
      `document.querySelector('form[aria-label="Tag filter"]').style.removeProperty('width')`
    )
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]')].map(i => i.closest('label').textContent.trim())`
      ),
      ['First tag7', 'Second tag3', 'Default tag1', 'Role tag2', 'Empty tag0']
    )
    assert.equal(
      await evaluate(
        `Boolean(document.querySelector('form[aria-label="Tag filter"] input[type="search"]'))`
      ),
      false
    )
    assert.equal(
      await evaluate(
        `document.querySelector('form[aria-label="Tag filter"]').textContent.includes('Empty tag')`
      ),
      true
    )
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('form[aria-label="Tag filter"] legend')].map(el => el.textContent)`
      ),
      ['Theme', 'Default', 'Role', 'Empty category']
    )
    const request = await evaluate(
      `window.requests.find(r => r.url.startsWith('/jav/tag-options?')).url`
    )
    const params = new URL(request, origin).searchParams
    for (const [key, value] of Object.entries({
      search: 'Test',
      prefix: 'ABC',
      studio_id: '7',
      series_id: '8',
      idol_ids: '9',
      actor_counts: '1',
      movie_type: 'censored',
      favorite_group_id: '4',
      favorite_rating_min: '2',
      favorite_rating_max: '4',
    })) {
      assert.equal(params.get(key), value, key)
    }
    assert.deepEqual(await tagState('Empty tag'), { disabled: true, count: '0' })
    await click(13)
    assert.deepEqual(await selected(), [])
    await click(11)
    await ready()
    assert.deepEqual(await tagState('Second tag'), { disabled: true, count: '0' })
    assert.equal(
      await evaluate(
        `document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]').length`
      ),
      5
    )
    assert.equal(
      await evaluate(
        `new URL(window.requests.filter(r => r.url.startsWith('/jav/tag-options?')).at(-1).url, location.origin).searchParams.get('tag_ids')`
      ),
      '11'
    )
    await click(12)
    assert.deepEqual(await selected(), ['First tag'])
    await click(11)
    await ready()
    assert.deepEqual(await tagState('Second tag'), { disabled: false, count: '3' })

    // Resolve an older selection after the cancellation response; it must be ignored.
    await evaluate('window.holdTags = true; window.pendingTags = []')
    await click(11)
    await waitFor('window.pendingTags.length === 1')
    assert.equal(
      await evaluate(
        `document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]').length`
      ),
      5
    )
    assert.equal(
      (await tagState('First tag')).disabled,
      false,
      'selected tags remain cancellable during refresh'
    )
    await click(11)
    await waitFor('window.pendingTags.length === 2')
    await evaluate('window.pendingTags[1]()')
    await ready()
    await evaluate('window.pendingTags[0]()')
    assert.deepEqual(await tagState('Second tag'), { disabled: false, count: '3' })
    assert.deepEqual(await selected(), [])
    await evaluate('window.holdTags = false')
    await click(11)
    await ready()
    await click(14)
    assert.deepEqual(await evaluate('window.testStore.getState().javTags'), [])
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    await waitFor(`!document.querySelector('form[aria-label="Tag filter"]')`)
    await waitFor(`!document.querySelector('.MuiPopover-root')`)
    await waitFor(`document.activeElement?.getAttribute('aria-label') === 'Tags'`)
    await open()
    assert.deepEqual(await selected(), [])
    await click(11)
    await ready()
    await click(14)
    await submit()
    await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '11,14'`)
    for (const [key, value] of params) {
      assert.equal(
        await evaluate(`new URLSearchParams(location.search).get(${JSON.stringify(key)})`),
        value,
        key
      )
    }
    await reloadPage()
    await installMock()
    await open()
    assert.deepEqual(await selected(), ['First tag', 'Role tag'])
    assert.equal(
      await evaluate(
        `new URL(window.requests.find(r => r.url.startsWith('/jav/tag-options?')).url, location.origin).searchParams.get('tag_ids')`
      ),
      '11,14'
    )
    await evaluate(
      `[...document.querySelectorAll('form[aria-label="Tag filter"] button')].find(b => b.textContent === 'Clear selection').click()`
    )
    await submit()
    await waitFor(`!new URLSearchParams(location.search).has('tag_ids')`)
    assert.equal(await evaluate('window.testStore.getState().javPrefix'), 'ABC')
    await evaluate('window.failTags = true')
    await evaluate(
      `document.querySelector('.filter-topbar button[aria-label="Tags"]').focus(); document.querySelector('.filter-topbar button[aria-label="Tags"]').click()`
    )
    await waitFor(
      `document.querySelector('[role="alert"]')?.textContent.includes('Tag request failed')`
    )
    await evaluate('window.failTags = false')
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Retry').click()`
    )
    await waitFor(
      `document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]').length === 5`
    )
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
