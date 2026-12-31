import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'idol sidebar resets unpinned JAV filters and restores history',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-test',
      chromeArgs: ['--force-device-scale-factor=1.5'],
    })
    await command('Page.bringToFront')
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1440,
      height: 900,
      deviceScaleFactor: 1.5,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor('window.testStore?.getState().navigationReady')
    await evaluate(`(() => {
    const originalFetch = window.fetch;
    window.sidebarRequests = [];
    window.fetch = async (input, init) => {
      const url = new URL(input, location.origin);
      if (url.pathname === '/jav/idol-favorite-groups') {
        return Response.json({ items: [{ id: 5, name: 'First' }, { id: 9, name: 'Second' }] });
      }
      if (url.pathname !== '/jav/idols/sidebar') return originalFetch(input, init);
      window.sidebarRequests.push(url.search);
      if (window.failSidebar) return Response.json({ error_en: 'Cannot load idols' }, { status: 500 });
      if (window.delaySidebar) await new Promise(resolve => { window.releaseSlowIdols = resolve });
      const all = Array.from({ length: 65 }, (_, index) => ({ id: index + 1, name: 'Idol ' + (index + 1), chinese_name: 'Chinese ' + (index + 1), work_count: index * 17 }));
      all[2].search_terms = ['三上悠亚', '三上悠亜', 'sanshangyouya', 'ssyy', 'Mikami Yua', 'Former Name'];
      const group = url.searchParams.get('favorite_group_id');
      const members = group === '5' ? [2, 3] : group === '9' ? [65] : null;
      const matches = all.filter(item => !members || members.includes(item.id));
      return Response.json({ items: matches.sort((a, b) => b.work_count - a.work_count) });
    };
    window.testStore.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javPage: 3, javTags: [7], javMovieType: 'censored' });
  })()`)
    const sidebar = 'document.querySelector(".jav-idol-sidebar")'
    const item = (id) => `${sidebar}.querySelector('a[title="Idol ${id}"]')`
    const list = `${sidebar}.querySelector('[aria-busy]')`
    const assertContentPadding = async () => {
      await waitFor(`document.querySelector('.jav-list-content .jav-card')`)
      assert.equal(
        await evaluate(`(() => {
          const main = document.querySelector('main').getBoundingClientRect();
          const content = document.querySelector('.jav-list-content').getBoundingClientRect();
          const toolbar = document.querySelector('.jav-list-content .sticky-pagination').getBoundingClientRect();
          const grid = document.querySelector('.jav-list-content .jav-card').parentElement.getBoundingClientRect();
          const leading = document.querySelector('.jav-pagination-toolbar .pagination-waterfall').getBoundingClientRect();
          const sort = document.querySelector('.jav-pagination-toolbar .pagination-sort-group').getBoundingClientRect();
          const left = grid.left - content.left;
          const right = main.right - grid.right;
          return left > 0 && Math.abs(left - right) < 1 &&
            Math.abs(toolbar.left - content.left) < 1 &&
            Math.abs(toolbar.right - main.right) < 1 &&
            Math.abs(leading.left - grid.left) < 1 &&
            Math.abs(sort.right - grid.right) < 1;
        })()`),
        true,
        'pagination fills the width while its controls align with the padded JAV cards'
      )
    }
    const assertToolbarLayout = async () => {
      assert.equal(
        await evaluate(`(() => {
          const toolbar = document.querySelector('.jav-pagination-toolbar');
          const leading = toolbar.querySelector('.pagination-waterfall').getBoundingClientRect();
          const pages = toolbar.querySelector('.pagination-controls').getBoundingClientRect();
          const sort = toolbar.querySelector('.pagination-sort-group').getBoundingClientRect();
          const centerY = rect => (rect.top + rect.bottom) / 2;
          return leading.right <= pages.left && pages.right <= sort.left &&
            Math.abs(centerY(leading) - centerY(pages)) < 1 &&
            Math.abs(centerY(pages) - centerY(sort)) < 1;
        })()`),
        true,
        'leading actions, page controls and sorting share one row without overlap'
      )
    }
    await waitFor(`${item(65)}`)
    assert.equal(
      await evaluate(`window.sidebarRequests.every(query => !/limit=|offset=/.test(query))`),
      true,
      'sidebar fetches all compact rows without pagination'
    )
    const renderedCount = await evaluate(`${sidebar}.querySelectorAll('li').length`)
    assert.ok(renderedCount > 0 && renderedCount < 64)
    assert.equal(
      await evaluate(`${sidebar}.querySelector('li').getAttribute('aria-setsize')`),
      '64'
    )
    assert.deepEqual(
      await evaluate(`[...${sidebar}.querySelectorAll('li a')].map(link => link.title)`),
      Array.from({ length: renderedCount }, (_, index) => `Idol ${65 - index}`)
    )
    assert.equal(await evaluate(`${sidebar}.textContent.includes('Load more')`), false)
    assert.equal(await evaluate(`${sidebar}.getBoundingClientRect().width`), 160)
    assert.equal(
      await evaluate(`${item(65)}.querySelector('.jav-idol-sidebar-count').textContent`),
      '1088 works'
    )
    assert.equal(
      await evaluate(`${item(64)}.querySelector('.jav-idol-sidebar-count').textContent`),
      '1071 works'
    )
    await assertContentPadding()
    await assertToolbarLayout()
    assert.equal(
      await evaluate('document.documentElement.scrollHeight <= innerHeight + 1'),
      true,
      'the long idol list must not create page overflow when JAV content fits the viewport'
    )
    const sidebarTop = await evaluate(`${sidebar}.getBoundingClientRect().top`)
    const searchTop = `${sidebar}.querySelector('input').getBoundingClientRect().top`
    const initialSearchTop = await evaluate(searchTop)
    await evaluate(`(() => {
      window.sidebarOriginalItems = window.testStore.getState().javItems;
      window.testStore.setState({ javItems: Array.from({ length: 40 }, (_, i) => ({
        id: i + 1, code: 'SCROLL-' + (i + 1), title: 'Scroll test', videos: [], tags: [], idols: [],
      })) });
    })()`)
    await waitFor(`document.querySelectorAll('.jav-card').length === 40`)
    assert.equal(
      await evaluate(searchTop),
      initialSearchTop,
      'the idol search stays in place when JAV results make the page scrollable'
    )
    await evaluate('window.scrollTo(0, 500)')
    await waitFor('window.scrollY === 500')
    assert.equal(await evaluate(`${list}.scrollTop`), 0)
    const sidebarX = await evaluate(`${sidebar}.getBoundingClientRect().left + 40`)
    await command('Input.dispatchMouseEvent', {
      type: 'mouseWheel',
      x: sidebarX,
      y: sidebarTop + 200,
      deltaY: 240,
      deltaX: 0,
    })
    await waitFor(`${list}.scrollTop > 0`)
    assert.equal(
      await evaluate('window.scrollY'),
      500,
      'sidebar scrolling leaves the page in place'
    )
    await evaluate('window.scrollTo(0, document.documentElement.scrollHeight)')
    await waitFor(
      'Math.abs(window.scrollY + innerHeight - document.documentElement.scrollHeight) < 1'
    )
    assert.equal(
      await evaluate(`Math.abs(${sidebar}.getBoundingClientRect().top - ${sidebarTop}) < 1 &&
        Math.abs(document.querySelector('.jav-list-content').getBoundingClientRect().bottom - innerHeight) < 1`),
      true,
      'page scrolling ends at the JAV content and keeps the idol sidebar visible'
    )
    await evaluate(
      `window.testStore.setState({ javItems: window.sidebarOriginalItems }); ${list}.scrollTop = 0; window.scrollTo(0, 0)`
    )
    await waitFor(`document.querySelectorAll('.jav-card').length === 1 && window.scrollY === 0`)
    assert.equal(
      await evaluate(`(() => {
    const side = ${sidebar}.getBoundingClientRect();
    const content = document.querySelector('.jav-list-content').getBoundingClientRect();
    const navigation = document.querySelector('.side-tabs').getBoundingClientRect();
    return Math.abs(side.left - navigation.right) < 1 &&
      Math.abs(side.top - navigation.top) < 1 &&
      Math.abs(side.right - content.left) < 1 &&
      Math.abs(side.bottom - innerHeight) < 1;
  })()`),
      true
    )
    await evaluate(`${list}.scrollTop = ${list}.scrollHeight`)
    await waitFor(`${item(2)}`)
    assert.equal(await evaluate(`Boolean(${item(1)})`), false)
    const href = await evaluate(`${item(2)}.href`)
    const idolChip = `[...document.querySelectorAll('.filter-chip__label')]
      .find(node => node.textContent.startsWith('Idol:'))?.textContent`
    const firstLabel = await evaluate(`(async () => {
      ${item(2)}.click()
      await Promise.resolve()
      return ${idolChip}
    })()`)
    assert.equal(firstLabel, 'Idol: Idol 2')
    await waitFor(
      `window.testStore.getState().javIdolIds[0] === 2 && ${item(2)}.getAttribute('aria-current') === 'true'`
    )
    assert.equal(await evaluate('location.href'), href)
    assert.deepEqual(
      await evaluate(
        `(() => { const s = window.testStore.getState(); return [s.javPage, s.javTags, s.javMovieType] })()`
      ),
      [1, [], '']
    )
    await waitFor(
      `window.requests.some(r => r.url.startsWith('/jav?') && new URL(r.url, location.origin).searchParams.get('idol_ids') === '2')`
    )
    await evaluate('history.back()')
    await waitFor(`window.testStore.getState().javMovieType === 'censored'`)
    assert.deepEqual(await evaluate('window.testStore.getState().javTags'), [7])
    await evaluate('history.forward()')
    await waitFor(`${item(2)}?.getAttribute('aria-current') === 'true'`)
    await evaluate(`${item(3)}.click()`)
    await waitFor('window.testStore.getState().javIdolIds[0] === 3')
    await evaluate('history.back()')
    await waitFor(`${item(2)}.getAttribute('aria-current') === 'true'`)
    assert.equal(await evaluate(idolChip), 'Idol: Idol 2')
    await evaluate('history.forward()')
    await waitFor(`${item(3)}.getAttribute('aria-current') === 'true'`)
    assert.equal(await evaluate(idolChip), 'Idol: Idol 3')
    assert.equal(
      await evaluate(`window.requests.some(r => r.url.startsWith('/jav/idols/resolve?'))`),
      false
    )
    const toggle = `${sidebar}.querySelector('button[aria-expanded]:not([aria-haspopup])')`
    const settings = `${sidebar}.querySelector('button[aria-label="Idol sidebar settings"]')`
    const iconWidth = (button) => evaluate(`getComputedStyle(${button}.querySelector('svg')).width`)
    assert.equal(await iconWidth(settings), '15px')
    assert.equal(await iconWidth(toggle), '20px')
    const requestsBeforeToggle = await evaluate('window.sidebarRequests.length')
    const widthBeforeToggle = await evaluate(
      `document.querySelector('.jav-list-content').getBoundingClientRect().width`
    )
    await evaluate(`${list}.scrollTop = 240; ${toggle}.click()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'false'`)
    assert.equal(await evaluate(`${sidebar}.getBoundingClientRect().width`), 40)
    assert.equal(
      await evaluate(`document.getElementById(${toggle}.getAttribute('aria-controls')).hidden`),
      true
    )
    assert.equal(
      await evaluate(`document.querySelector('.jav-list-content').getBoundingClientRect().width`),
      widthBeforeToggle + 120
    )
    assert.deepEqual(await evaluate('window.testStore.getState().javIdolIds'), [3])
    await assertContentPadding()
    await assertToolbarLayout()
    const activateWithSpace = async (button) => {
      await evaluate(`${button}.focus()`)
      for (const type of ['keyDown', 'keyUp']) {
        await command('Input.dispatchKeyEvent', {
          type,
          key: ' ',
          code: 'Space',
          windowsVirtualKeyCode: 32,
        })
      }
    }
    await activateWithSpace(toggle)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'true'`)
    assert.equal(await evaluate(`${sidebar}.getBoundingClientRect().width`), 160)
    assert.equal(await evaluate(`${list}.scrollTop`), 240)
    assert.equal(await evaluate('window.sidebarRequests.length'), requestsBeforeToggle)
    const clickButton = (label) =>
      evaluate(
        `[...${sidebar}.querySelectorAll('button')].find(b => b.textContent.trim() === '${label}').click()`
      )
    assert.equal(
      await evaluate(
        `[...${sidebar}.querySelectorAll('button')].some(b => b.textContent.trim() === 'Clear')`
      ),
      false
    )
    assert.deepEqual(await evaluate('window.testStore.getState().javTags'), [])
    assert.equal(await evaluate('window.testStore.getState().idolPage'), 1)

    const search = async (value) => {
      await evaluate(`(() => {
      const input = ${sidebar}.querySelector('input');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, ${JSON.stringify(value)});
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`)
    }
    const favorites = `${sidebar}.querySelector('button[aria-haspopup="menu"]')`
    const groupMenu = `document.querySelector('[role="menu"][aria-label="Idol favorites"]')`
    const chooseGroup = async (name, current) => {
      await activateWithSpace(favorites)
      await waitFor(`${groupMenu}?.querySelectorAll('[role="menuitemradio"]').length === 3`)
      assert.equal(
        await evaluate(`${groupMenu}.querySelector('[aria-checked="true"]').textContent`),
        current
      )
      await evaluate(
        `[...${groupMenu}.querySelectorAll('[role="menuitemradio"]')].find(item => item.textContent === '${name}').click()`
      )
      await waitFor(`!${groupMenu}`)
      assert.equal(await iconWidth(favorites), '17px')
      assert.equal(await evaluate(`${favorites}.offsetHeight`), 26)
      assert.equal(await evaluate(`${favorites}.innerText`), name === 'All idols' ? '' : name)
    }
    const currentUrl = await evaluate('location.href')
    assert.equal(await evaluate(`${favorites}.previousElementSibling.tagName`), 'H2')
    await evaluate('window.delaySidebar = true')
    await chooseGroup('First', 'All idols')
    await waitFor('window.releaseSlowIdols')
    await search('ssy')
    await evaluate('window.delaySidebar = false; window.releaseSlowIdols()')
    await waitFor(`${item(3)} && ${list}.querySelectorAll('li').length === 1`)
    const requestsBeforeSearch = await evaluate('window.sidebarRequests.length')
    const clear = `${sidebar}.querySelector('button[aria-label="Clear search"]')`
    assert.equal(await iconWidth(clear), '16px')
    const background = `getComputedStyle(${clear}).backgroundColor`
    const restingColor = await evaluate(background)
    const point = await evaluate(`(() => {
      const rect = ${clear}.getBoundingClientRect()
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
    })()`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor(`${background} !== '${restingColor}'`)
    for (const type of ['mousePressed', 'mouseReleased']) {
      await command('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 })
    }
    await waitFor(`${item(3)} && ${item(2)} && ${list}.querySelectorAll('li').length === 2`)
    assert.equal(
      await evaluate(`document.activeElement === ${sidebar}.querySelector('input') && !${clear}`),
      true
    )
    for (const term of [
      '三上',
      '悠亜',
      'SAN SHANG',
      'sanshangyouya',
      'mIkAmI',
      'formername',
      'ＳＳＹＹ',
    ]) {
      await search(term)
      await waitFor(`${item(3)} && ${list}.querySelectorAll('li').length === 1`)
    }
    assert.equal(await evaluate('window.sidebarRequests.length'), requestsBeforeSearch)
    await chooseGroup('Second', 'First')
    await waitFor(`${list}.textContent.includes('No matching idols')`)
    await chooseGroup('All idols', 'Second')
    await waitFor(`${item(3)} && ${list}.querySelectorAll('li').length === 1`)
    assert.equal(await evaluate(`${favorites}.title`), 'Idol favorites')
    assert.equal(await evaluate('location.href'), currentUrl)
    assert.deepEqual(await evaluate('window.testStore.getState().javIdolIds'), [3])

    await search('missing')
    await waitFor(`${sidebar}.textContent.includes('No matching idols')`)
    await search('Chinese 65')
    await waitFor(`${item(65)}`)
    await evaluate('window.failSidebar = true')
    await chooseGroup('Second', 'All idols')
    await waitFor(`${sidebar}.querySelector('[role="alert"]')?.textContent === 'Cannot load idols'`)
    await evaluate('window.failSidebar = false')
    await clickButton('Retry')
    await waitFor(`${item(65)}`)
    assert.equal(
      await evaluate("window.sidebarRequests.every(query => !query.includes('search='))"),
      true
    )
    await evaluate(
      `window.testStore.setState({ config: { ...window.testStore.getState().config, jav_idol_prefer_chinese_name: 'true' } })`
    )
    await waitFor(`${sidebar}.querySelector('a[title="Chinese 65"]')`)
    assert.equal(await evaluate(idolChip), 'Idol: Chinese 3')
    await waitFor(`${sidebar}.querySelector('.jav-idol-sidebar-avatar').textContent === 'C'`)
    await evaluate('window.testStore.setState({ javTotal: 2400 })')
    await waitFor(
      `document.querySelectorAll('.jav-pagination-toolbar .pagination-page-button').length === 11`
    )
    await assertToolbarLayout()
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1024,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await assertToolbarLayout()
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 844,
      deviceScaleFactor: 1,
      mobile: false,
    })
    assert.equal(
      await evaluate(`(() => {
    const side = ${sidebar}.getBoundingClientRect();
    const content = document.querySelector('.jav-list-content').getBoundingClientRect();
    return side.bottom <= content.top && content.right <= innerWidth;
  })()`),
      true
    )
    assert.deepEqual(await evaluate('window.appErrors'), [])
    await assertContentPadding()
    await evaluate(`${toggle}.click()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'false'`)
    assert.equal(
      await evaluate(`(() => {
        const side = ${sidebar}.getBoundingClientRect();
        const content = document.querySelector('.jav-list-content').getBoundingClientRect();
        return side.height < 60 && side.bottom <= content.top && content.right <= innerWidth;
      })()`),
      true,
      'collapsed mobile sidebar becomes a compact row above the content'
    )
    await evaluate(`${toggle}.click()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'true'`)
    await assertContentPadding()
  }
)
