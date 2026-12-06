import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'pinned chips survive clear, editor changes, navigation and reload until unpinned',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-pinned-filters-test',
      chromeArgs: [
        '--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4',
      ],
    })
    await command('Page.bringToFront')
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1600,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor(`document.querySelector('button[aria-label="Edit filters"]')`)
    await evaluate(
      `window.testStore.setState({ javSearchTerm: 'Test', javPrefix: 'ABC', javTags: [11, 12], javMovieType: 'censored' })`
    )
    await waitFor(`new URLSearchParams(location.search).get('prefix') === 'ABC'`)
    const pinButton = `document.querySelector('button[aria-label="Pin filter Search: Test"]')`
    const chip = `${pinButton}.closest('.filter-chip')`
    const pointFor = (element) =>
      evaluate(`(() => {
      const rect = ${element}.getBoundingClientRect();
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
    })()`)
    const clickAt = async (point) => {
      for (const type of ['mousePressed', 'mouseReleased']) {
        await command('Input.dispatchMouseEvent', { type, button: 'left', clickCount: 1, ...point })
      }
    }
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 400 })
    await evaluate('document.activeElement?.blur()')
    const originalWidth = await evaluate(`${chip}.getBoundingClientRect().width`)
    const closePoint = await pointFor(`${chip}.querySelector('.filter-chip__remove')`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...closePoint })
    assert.equal(await evaluate(`document.querySelector('[role="tooltip"]') === null`), true)
    assert.equal(await evaluate(`document.querySelector('.filter-chip__pin') === null`), true)

    const bodyPoint = await pointFor(`${pinButton}.querySelector('.filter-chip__label')`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...bodyPoint })
    assert.equal(await evaluate(`${pinButton}.title`), 'Click to pin')
    assert.equal(await evaluate(`document.querySelector('[role="tooltip"]') === null`), true)
    assert.equal(await evaluate(`${chip}.getBoundingClientRect().width`), originalWidth)
    await clickAt(bodyPoint)
    await waitFor(`${pinButton}.getAttribute('aria-pressed') === 'true'`)
    assert.equal(await evaluate(`${chip}.classList.contains('filter-chip--pinned')`), true)
    assert.equal(
      await evaluate(`${pinButton}.querySelector('[data-testid="PushPinRoundedIcon"]') !== null`),
      true
    )
    assert.equal(await evaluate(`${chip}.querySelector('.filter-chip__remove') === null`), true)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 400 })
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...bodyPoint })
    assert.equal(await evaluate(`${pinButton}.title`), 'Click to unpin')
    await clickAt(bodyPoint)
    await waitFor(`${pinButton}.getAttribute('aria-pressed') === 'false'`)
    assert.equal(await evaluate(`${pinButton}.querySelector('svg') === null`), true)
    assert.equal(await evaluate(`${chip}.getBoundingClientRect().width`), originalWidth)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 400 })
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...bodyPoint })
    assert.equal(await evaluate(`${pinButton}.title`), 'Click to pin')
    assert.equal(await evaluate(`document.querySelector('[role="tooltip"]') === null`), true)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...closePoint })
    await waitFor(`!document.querySelector('[role="tooltip"]')`)
    assert.equal(
      await evaluate(
        `document.elementFromPoint(${closePoint.x}, ${closePoint.y})?.closest('button') === ${chip}.querySelector('.filter-chip__remove')`
      ),
      true
    )
    await clickAt(closePoint)
    await waitFor(`!new URLSearchParams(location.search).has('search')`)
    assert.equal(
      await evaluate(
        `Boolean(window.testStore.getState().pinnedFilters['jav-list']?.['jav-search'])`
      ),
      false
    )
    await evaluate('history.back()')
    await waitFor(`new URLSearchParams(location.search).get('search') === 'Test' && ${pinButton}`)
    const pin = async (label) => {
      await evaluate(
        `document.querySelector('button[aria-label=${JSON.stringify(`Pin filter ${label}`)}]').click()`
      )
    }
    const clear = () =>
      evaluate(
        `[...document.querySelectorAll('.filter-topbar__filter-cluster button')].find(b => b.textContent === 'Clear').click()`
      )
    const chipLabels = () =>
      evaluate(
        `[...document.querySelectorAll('.filter-topbar__conditions .filter-chip__label')].map(el => el.textContent)`
      )
    assert.deepEqual(await chipLabels(), [
      'Search: Test',
      'Tag: #11',
      'Tag: #12',
      'Code: ABC',
      'Movie type: Censored',
    ])
    await evaluate(`document.querySelector('button[aria-label="Pin filter Tag: #11"]').focus()`)
    await pin('Tag: #11')
    assert.deepEqual(await chipLabels(), [
      'Tag: #11',
      'Search: Test',
      'Tag: #12',
      'Code: ABC',
      'Movie type: Censored',
    ])
    assert.equal(
      await evaluate(`document.activeElement?.getAttribute('aria-label')`),
      'Pin filter Tag: #11'
    )
    await pin('Movie type: Censored')
    assert.deepEqual(await chipLabels(), [
      'Tag: #11',
      'Movie type: Censored',
      'Search: Test',
      'Tag: #12',
      'Code: ABC',
    ])
    await pin('Tag: #11')
    assert.deepEqual(await chipLabels(), [
      'Movie type: Censored',
      'Search: Test',
      'Tag: #11',
      'Tag: #12',
      'Code: ABC',
    ])
    await pin('Tag: #11')
    await evaluate(`(() => {
      const input = document.querySelector('.filter-search input');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Unsubmitted draft');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`)
    await pin('Search: Test')
    assert.deepEqual(await chipLabels(), [
      'Search: Test',
      'Tag: #11',
      'Movie type: Censored',
      'Tag: #12',
      'Code: ABC',
    ])
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), 'Test')
    assert.equal(
      await evaluate(
        `document.querySelector('button[aria-label="Pin filter Tag: #11"]').getAttribute('aria-pressed')`
      ),
      'true'
    )
    assert.equal(
      await evaluate(
        `Boolean(document.querySelector('button[aria-label="Remove filter Tag: #11"]'))`
      ),
      false
    )
    await clear()
    await waitFor(
      `!new URLSearchParams(location.search).has('prefix') && new URLSearchParams(location.search).get('tag_ids') === '11'`
    )
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), 'Test')
    assert.equal(await evaluate(`document.querySelector('.filter-search input').readOnly`), true)

    await evaluate(`document.querySelector('button[aria-label="Edit filters"]').click()`)
    await waitFor(`document.querySelector('.jav-query-editor-modal')`)
    assert.equal(
      await evaluate(
        `document.querySelector('button[name="movie_type"][value="uncensored"]').disabled`
      ),
      true
    )
    await evaluate(
      `[...document.querySelectorAll('.jav-query-editor-modal button')].find(b => b.textContent === 'Clear Filters').click()`
    )
    assert.equal(await evaluate(`document.querySelector('#jav-query-keyword').value`), 'Test')
    assert.equal(
      await evaluate(
        `document.querySelector('button[name="movie_type"][value="censored"]').getAttribute('aria-pressed')`
      ),
      'true'
    )
    await evaluate(
      `[...document.querySelectorAll('.jav-query-editor-modal button')].find(b => b.textContent === 'Apply Query').click()`
    )
    await waitFor(`!document.querySelector('.jav-query-editor-modal')`)
    assert.deepEqual(await evaluate('window.testStore.getState().javTags'), [11])

    await evaluate(`window.testStore.getState().selectJavIdol(9)`)
    await waitFor(`new URLSearchParams(location.search).get('idol_ids') === '9'`)
    assert.equal(await evaluate(`new URLSearchParams(location.search).get('tag_ids')`), '11')
    await evaluate('history.back()')
    await waitFor(`!new URLSearchParams(location.search).has('idol_ids')`)
    await evaluate('history.back()')
    await waitFor(`new URLSearchParams(location.search).get('prefix') === 'ABC'`)
    await evaluate('history.back()')
    await waitFor(
      `!new URLSearchParams(location.search).has('prefix') && !new URLSearchParams(location.search).has('tag_ids')`
    )
    assert.equal(await evaluate('window.testStore.getState().javMovieType'), '')
    assert.deepEqual(await evaluate('window.testStore.getState().pinnedFilters'), {})
    await evaluate('history.forward()')
    await waitFor(`new URLSearchParams(location.search).get('prefix') === 'ABC'`)
    await reloadPage()
    await waitFor(
      `document.querySelector('button[aria-label="Pin filter Tag: #11"][aria-pressed="true"]')`
    )
    await evaluate(`(() => {
      const original = window.fetch;
      window.fetch = (input, init) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/jav/jav-favorite-groups') return Promise.resolve(Response.json({ items: [{ id: 3, name: 'Pinned test favorites', count: 3 }] }));
        if (path === '/jav/tag-options') return Promise.resolve(Response.json([
          { id: 11, name: 'Pinned tag', count: 3 }, { id: 12, name: 'Other tag', count: 2 }
        ]));
        if (path === '/jav/tag-categories') return Promise.resolve(Response.json([]));
        return original(input, init);
      };
      document.querySelector('.filter-topbar button[aria-label="Tags"]').click();
    })()`)
    await waitFor(
      `document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]').length === 2`
    )
    assert.equal(
      await evaluate(
        `document.querySelector('form[aria-label="Tag filter"] input[type="checkbox"]').disabled`
      ),
      true
    )
    await evaluate(
      `document.querySelectorAll('form[aria-label="Tag filter"] input[type="checkbox"]')[1].click()`
    )
    await waitFor(
      `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]').disabled === false`
    )
    await evaluate(
      `[...document.querySelectorAll('form[aria-label="Tag filter"] button')].find(b => b.textContent === 'Clear selection').click()`
    )
    await waitFor(
      `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]').disabled === false`
    )
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('form[aria-label="Tag filter"] input:checked')].map(input => input.closest('label').querySelector('.skeuo-tag-label').textContent)`
      ),
      ['Pinned tag']
    )
    await evaluate(
      `document.querySelector('form[aria-label="Tag filter"] button[type="submit"]').click()`
    )
    await waitFor(`!document.querySelector('form[aria-label="Tag filter"]')`)

    await evaluate(`document.querySelector('aside button[aria-label="Studios"]').click()`)
    await waitFor(`new URLSearchParams(location.search).get('tab') === 'studio'`)
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), '')
    await evaluate(`window.testStore.setState({ javSearchTerm: 'Studio' })`)
    await waitFor(`document.querySelector('button[aria-label="Pin filter Search: Studio"]')`)
    await pin('Search: Studio')
    await clear()
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), 'Studio')
    await evaluate(`document.querySelector('aside button[aria-label="JAV"]').click()`)
    await waitFor(
      `!new URLSearchParams(location.search).has('tab') && new URLSearchParams(location.search).get('search') === 'Test'`
    )
    assert.equal(
      await evaluate(
        `document.querySelector('button[aria-label="Pin filter Search: Test"]').getAttribute('aria-pressed')`
      ),
      'true'
    )
    await evaluate(
      `document.querySelector('button[aria-label="Return to current section home"]').click()`
    )
    await waitFor(
      `!new URLSearchParams(location.search).has('prefix') && new URLSearchParams(location.search).get('tag_ids') === '11'`
    )
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), 'Test')
    await evaluate(`window.testStore.getState().loadJavFavoriteGroups('jav', { force: true })`)
    await evaluate(`document.querySelector('button[aria-label="Work favorites"]').click()`)
    await waitFor(`document.querySelector('a[href*="favorite_group_id=3"]')`)
    await evaluate(`document.querySelector('a[href*="favorite_group_id=3"]').click()`)
    await waitFor(`new URLSearchParams(location.search).get('favorite_group_id') === '3'`)
    assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), 'Test')
    assert.equal(await evaluate(`new URLSearchParams(location.search).get('tag_ids')`), '11')
    await clear()
    await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '11'`)
    await evaluate(`document.querySelector('button[aria-label="Pin filter Tag: #11"]').focus()`)
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: ' ',
      code: 'Space',
      windowsVirtualKeyCode: 32,
    })
    await command('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: ' ',
      code: 'Space',
      windowsVirtualKeyCode: 32,
    })
    await waitFor(
      `document.querySelector('button[aria-label="Pin filter Tag: #11"]').getAttribute('aria-pressed') === 'false'`
    )
    await pin('Movie type: Censored')
    await pin('Search: Test')
    await clear()
    await waitFor(
      `!new URLSearchParams(location.search).has('tag_ids') && !new URLSearchParams(location.search).has('search')`
    )
    assert.equal(await evaluate('window.testStore.getState().javMovieType'), '')
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
