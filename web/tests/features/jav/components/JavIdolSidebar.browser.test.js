import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'sidebar refreshes counts and ordering after library deletions and rejects stale responses',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-invalidation-test',
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javIdolSidebarRendering.html`,
    })
    const list = `document.querySelector('.jav-idol-sidebar [aria-busy]')`
    const firstRow = `${list}.querySelector('li:first-child a')`
    const count = `${firstRow}.querySelector('.jav-idol-sidebar-count').firstChild.textContent`
    await waitFor(`${list}?.getAttribute('aria-busy') === 'false'`)
    assert.equal(await evaluate(count), '120')
    await evaluate(`window.testStore.getState().updateQuery({ javIdolIds: [] })`)
    const initialRequests = await evaluate('window.sidebarRequests.length')
    for (const [index, action] of [
      'removeJavVideos(1, [1])',
      "removeVideoLocations(['loc:2'])",
    ].entries()) {
      await evaluate(`(async () => {
        window.sidebarItems = [
          { id: 2, name: 'Idol 2', work_count: ${130 + index} },
          { id: 1, name: 'Idol 1', work_count: 0 },
        ];
        await window.libraryApi.${index === 0 ? 'deleteJavVideos(1)' : 'deleteVideoLocation(2, 2)'};
        return window.testStore.getState().${action};
      })()`)
      await waitFor(`${count} === '${130 + index}'`)
      assert.equal(await evaluate(`${firstRow}.title`), 'Idol 2')
      assert.equal(await evaluate(`Boolean(document.querySelector('a[title="Idol 1"]'))`), false)
      assert.equal(await evaluate('window.sidebarRequests.length'), initialRequests + index + 1)
    }

    await evaluate(`window.deferSidebarRequests = true;
      window.libraryApi.deleteJavVideos(3)`)
    await waitFor('window.pendingSidebarRequests.length === 1')
    await evaluate(`window.sidebarItems = [{ id: 1, name: 'Idol 1', work_count: 5 }];
      window.libraryApi.deleteJavVideos(4)`)
    await waitFor('window.pendingSidebarRequests.length === 2')
    assert.equal(await evaluate('window.pendingSidebarRequests[0].signal.aborted'), true)
    await evaluate('window.pendingSidebarRequests[1].resolve()')
    await waitFor(`${firstRow}.title === 'Idol 1' && ${count} === '5'`)
    await evaluate('window.pendingSidebarRequests[0].resolve()')
    await waitFor(`${list}.getAttribute('aria-busy') === 'false'`)
    assert.equal(await evaluate(`${firstRow}.title`), 'Idol 1')
    assert.equal(await evaluate(count), '5')

    await evaluate(`window.deferSidebarRequests = false;
      window.sidebarItems = [{ id: 1, name: 'Renamed idol', work_count: 5 }];
      window.libraryApi.updateJavIdol(1, { name: 'Renamed idol' })`)
    await waitFor(`${firstRow}.title === 'Renamed idol'`)
    await evaluate(`window.sidebarItems = [{ id: 1, name: 'Renamed idol', work_count: 9 }];
      document.querySelector('button[aria-label="Refresh library"]').click()`)
    await waitFor(`${count} === '9'`)
  }
)

test(
  'sidebar keeps visible selections in place and centers offscreen selections',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-expand-test',
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 800,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javIdolSidebarRendering.html?count=3000`,
    })
    const toggle = `document.querySelector('.jav-idol-sidebar button[aria-expanded]:not([aria-haspopup])')`
    const list = `document.querySelector('.jav-idol-sidebar [aria-busy]')`
    await waitFor(`document.querySelector('li[aria-setsize="3000"]')`)
    const requests = await evaluate('window.sidebarRequests.length')
    const assertPosition = async (id, centered = false) => {
      await waitFor(`(() => {
        const row = document.querySelector('a[title="Idol ${id}"][aria-current="true"]');
        if (!row || !${list}.clientHeight) return false;
        const bounds = row.getBoundingClientRect();
        const viewport = ${list}.getBoundingClientRect();
        const fullyVisible = bounds.top >= viewport.top && bounds.bottom <= viewport.bottom;
        // Allow the list's 4px inset and integer scroll-offset rounding.
        const aligned = !${centered} || Math.abs((bounds.top + bounds.bottom - viewport.top - viewport.bottom) / 2) <= 5;
        return fullyVisible && aligned;
      })()`)
      assert.equal(await evaluate('window.scrollY'), 0)
    }
    const clickWithoutScrolling = async (id) => {
      const row = `document.querySelector('a[title="Idol ${id}"]')`
      const before = await evaluate(`[${list}.scrollTop, ${row}.getBoundingClientRect().top]`)
      await evaluate(`${row}.click()`)
      await assertPosition(id)
      assert.deepEqual(
        await evaluate(`[${list}.scrollTop, ${row}.getBoundingClientRect().top]`),
        before,
        'clicking a visible row must preserve both scroll offset and row position'
      )
    }
    for (const id of [10, 5, 12]) await clickWithoutScrolling(id)
    await evaluate(`${list}.scrollTop = 20000`)
    await waitFor(`document.querySelector('a[title="Idol 460"]')`)
    for (const id of [460, 463, 466]) await clickWithoutScrolling(id)
    await evaluate(`window.testStore.getState().updateQuery({ javIdolIds: [1500] })`)
    await assertPosition(1500, true)
    await evaluate(`window.testStore.getState().updateQuery({ javIdolIds: [700] })`)
    await assertPosition(700, true)
    for (const id of [2900, 1500, 1, 3000]) {
      await evaluate(`${toggle}.click()`)
      await waitFor(`${list}.clientHeight === 0`)
      await evaluate(`window.testStore.getState().updateQuery({ javIdolIds: [${id}] })`)
      await waitFor(`window.testStore.getState().javIdolIds[0] === ${id}`)
      await evaluate(`${toggle}.click()`)
      // At the first/last item, centering is clamped by the available scroll range.
      await assertPosition(id, id !== 1 && id !== 3000)
    }
    assert.equal(await evaluate('window.sidebarRequests.length'), requests)
  }
)

test(
  'virtual sidebar bounds mounted rows and preserves keyboard navigation and search',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-virtual-test',
    })
    await command('Page.bringToFront')
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 800,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javIdolSidebarRendering.html?count=3000`,
    })
    const list = `document.querySelector('.jav-idol-sidebar [aria-busy]')`
    const row = (id) => `document.querySelector('a[title="Idol ${id}"]')`
    const focused = (id) => `document.activeElement === ${row(id)}`
    const key = async (value, code, keyCode, modifiers = 0) => {
      await command('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: value,
        code,
        windowsVirtualKeyCode: keyCode,
        modifiers,
      })
      await command('Input.dispatchKeyEvent', {
        type: 'keyUp',
        key: value,
        code,
        windowsVirtualKeyCode: keyCode,
        modifiers,
      })
    }
    const assertBounded = async () => {
      const count = await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length`)
      assert.ok(count > 0 && count < 60, `mounted ${count} of 3000 rows`)
    }
    await waitFor(`${row(1)} && document.querySelector('li[aria-setsize="3000"]')`)
    await assertBounded()
    const requests = await evaluate('window.sidebarRequests.length')
    await evaluate(`${row(1)}.focus()`)
    await waitFor(focused(1))
    await evaluate(`${list}.scrollTop = ${list}.scrollHeight`)
    await waitFor(`${row(3000)}`)
    assert.equal(await evaluate(focused(1)), true, 'wheel scrolling retains the focused row')
    await assertBounded()
    await key('ArrowDown', 'ArrowDown', 40)
    await waitFor(focused(2))
    assert.ok(await evaluate(`${list}.scrollTop < 100`))

    // Tab across the last mounted row must render the next item, not leave the list.
    const lastMounted = await evaluate(`(() => {
      const last = ${list}.querySelector('li:last-child');
      last.querySelector('a').focus({ preventScroll: true });
      return Number(last.dataset.index) + 1;
    })()`)
    await key('Tab', 'Tab', 9)
    await waitFor(focused(lastMounted + 1))
    await key('Tab', 'Tab', 9, 8)
    await waitFor(focused(lastMounted))
    await key('End', 'End', 35)
    await waitFor(focused(3000))
    await assertBounded()
    await key('Home', 'Home', 36)
    await waitFor(focused(1))
    await key('Tab', 'Tab', 9, 8)
    await waitFor(`document.activeElement?.getAttribute('aria-label') === 'Search idols'`)
    assert.equal(await evaluate('window.scrollY'), 0)
    assert.equal(await evaluate('window.sidebarRequests.length'), requests)

    await evaluate(`window.testStore.getState().updateQuery({ javIdolIds: [2900] })`)
    await waitFor(`${row(2900)}?.getAttribute('aria-current') === 'true'`)
    assert.ok(
      await evaluate(`${list}.scrollTop > 120000`),
      'external selection is brought into view'
    )
    const search = `document.querySelector('input[type="search"]')`
    await evaluate(`${search}.focus()`)
    await command('Input.insertText', { text: 'Idol 2' })
    // The active idol (2900) also matches. Show the first result instead of centering it.
    await waitFor(`${row(2)} && ${list}.scrollTop === 0`)
    await evaluate(`${search}.select()`)
    await command('Input.insertText', { text: 'Idol 1500' })
    await waitFor(`${row(1500)} && document.querySelector('li[aria-setsize="1"]')`)
    assert.equal(await evaluate(`${list}.scrollTop`), 0)
    assert.equal(await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length`), 1)
    await key('Escape', 'Escape', 27)
    await waitFor(`${search}.value === '' && document.querySelector('li[aria-setsize="3000"]')`)
    assert.equal(await evaluate('window.sidebarRequests.length'), requests)
  }
)

test(
  'sidebar preference survives reloads and synchronizes browser windows',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-preference-test',
    })
    const url = `${origin}/tests/fixtures/javIdolSidebarRendering.html`
    const toggle = `document.querySelector('.jav-idol-sidebar button[aria-expanded]:not([aria-haspopup])')`
    const key = 'javboss.jav.idolSidebarCollapsed'
    await command('Page.navigate', { url })
    await waitFor(`${toggle}?.getAttribute('aria-expanded') === 'true'`)
    await evaluate(`${toggle}.click()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'false'`)
    assert.equal(await evaluate(`localStorage.getItem('${key}')`), 'true')
    await reloadPage()
    await waitFor(`${toggle}?.getAttribute('aria-expanded') === 'false'`)

    // A second same-origin document uses the browser's real storage events.
    await evaluate(`(() => {
    const frame = document.createElement('iframe');
    frame.id = 'other-window';
    frame.hidden = true;
    frame.src = ${JSON.stringify(url)};
    document.body.append(frame);
  })()`)
    const other = `document.getElementById('other-window').contentWindow`
    const otherToggle = `${other}.document.querySelector('.jav-idol-sidebar button[aria-expanded]:not([aria-haspopup])')`
    await waitFor(`${otherToggle}?.getAttribute('aria-expanded') === 'false'`)
    await evaluate(`${otherToggle}.click()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'true'`)
    await evaluate(`${toggle}.click()`)
    await waitFor(`${otherToggle}.getAttribute('aria-expanded') === 'false'`)
    assert.deepEqual(await evaluate('window.testStore.getState().javIdolIds'), [1])
    await evaluate(`${other}.localStorage.removeItem('${key}')`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'true'`)
    await evaluate(`document.getElementById('other-window').remove()`)

    await evaluate(`(() => {
    window.originalStorageSet = Storage.prototype.setItem;
    Storage.prototype.setItem = () => { throw new Error('Storage blocked'); };
    ${toggle}.click();
  })()`)
    await waitFor(`${toggle}.getAttribute('aria-expanded') === 'false'`)
    await evaluate('Storage.prototype.setItem = window.originalStorageSet')
  }
)

test(
  'sidebar only requests nearby thumbnails and loads more on its own scroll',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const requested = new Set()
    let avatarAvailable = false
    let failedAvatarRequests = 0
    let loadedAvatarRequests = 0
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-lazy-test',
      plugins: [
        {
          name: 'avatar-thumbnails',
          configureServer(server) {
            server.middlewares.use((request, response, next) => {
              const url = new URL(request.url, 'http://localhost')
              if (!/^\/jav\/idols\/\d+\/avatar$/.test(url.pathname)) return next()
              requested.add(url.pathname + url.search)
              if (url.pathname.includes('/2/')) failedAvatarRequests += 1
              if (url.pathname.includes('/1/')) loadedAvatarRequests += 1
              const missing = url.pathname.includes('/2/') && !avatarAvailable
              response.writeHead(missing ? 404 : 200, {
                'Content-Type': 'image/png',
                'Cache-Control': 'no-store',
              })
              response.end(
                missing
                  ? ''
                  : Buffer.from(
                      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aZWQAAAAASUVORK5CYII=',
                      'base64'
                    )
              )
            })
          },
        },
      ],
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 800,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javIdolSidebarRendering.html` })
    await waitFor(`document.querySelector('li[aria-setsize="120"]')`)
    assert.ok(await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length < 60`))
    await waitFor(`document.querySelector('a[title="Idol 1"] img')?.naturalWidth > 0`)
    await waitFor(
      `document.querySelector('a[title="Idol 2"] .jav-idol-sidebar-avatar').textContent === 'I'`
    )
    const avatar = `document.querySelector('a[title="Idol 2"] .jav-idol-sidebar-avatar')`
    const refresh = `document.querySelector('button[aria-label="Refresh library"]')`
    await waitFor(`!${avatar}.querySelector('img')`)
    const successfulRequests = loadedAvatarRequests
    const failedRequests = failedAvatarRequests
    await evaluate(`window.avatarErrors = 0;
      document.addEventListener('error', event => {
        if (event.target.closest?.('a[title="Idol 2"]')) window.avatarErrors += 1;
      }, true)`)
    // An unsuccessful retry must not prevent another refresh from trying again.
    await evaluate(`${refresh}.click()`)
    await waitFor(`window.avatarErrors === 1 && !${avatar}.querySelector('img')`)
    assert.equal(failedAvatarRequests, failedRequests + 1)
    avatarAvailable = true
    await evaluate(`${refresh}.click()`)
    await waitFor(`${avatar}.querySelector('img')?.naturalWidth > 0`)
    assert.equal(failedAvatarRequests, failedRequests + 2)
    const sidebarRequests = await evaluate('window.sidebarRequests.length')
    await evaluate(`${refresh}.click()`)
    await waitFor(`window.sidebarRequests.length > ${sidebarRequests} &&
      document.querySelector('.jav-idol-sidebar [aria-busy]').getAttribute('aria-busy') === 'false'`)
    assert.equal(failedAvatarRequests, failedRequests + 2, 'recovered portraits stay loaded')
    assert.equal(loadedAvatarRequests, successfulRequests, 'successful portraits are not retried')
    assert.ok(requested.size < 120, `loaded ${requested.size} of 120 thumbnails initially`)
    assert.ok(
      !requested.has('/jav/idols/120/avatar?thumbnail=1'),
      'distant avatars must not be preloaded'
    )
    const initialRequests = requested.size
    await evaluate(`(() => {
    const list = document.querySelector('.jav-idol-sidebar [aria-busy]');
    list.scrollTop = list.scrollHeight;
  })()`)
    await waitFor(`document.querySelector('a[title="Idol 120"] img')?.naturalWidth > 0`)
    assert.ok(requested.has('/jav/idols/120/avatar?thumbnail=1'))
    assert.ok(requested.size > initialRequests)
    assert.ok([...requested].every((url) => url.endsWith('?thumbnail=1')))
    assert.equal(await evaluate('window.scrollY'), 0)
  }
)

test(
  'sidebar reuses unchanged rows while keeping links and names current',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-rendering-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javIdolSidebarRendering.html` })
    const row = (id) => `document.querySelector('a[title="Idol ${id}"]')`
    await waitFor(`document.querySelector('li[aria-setsize="120"]') && ${row(3)}`)
    await evaluate('window.sidebarLinkBuilds = []')
    await evaluate(`${row(2)}.click()`)
    await waitFor(`${row(2)}.getAttribute('aria-current') === 'true'`)
    assert.deepEqual(
      await evaluate('[...new Set(window.sidebarLinkBuilds)].sort((a,b) => a-b)'),
      [1, 2]
    )
    assert.ok(
      await evaluate('window.sidebarLinkBuilds.length <= 4'),
      'StrictMode may render each changed row twice'
    )

    await evaluate('window.sidebarLinkBuilds = []; window.testStore.setState({ javLoading: true })')
    await waitFor(`document.querySelector('section').getAttribute('aria-busy') === 'true'`)
    await evaluate('window.testStore.setState({ javLoading: false })')
    await waitFor(`document.querySelector('section').getAttribute('aria-busy') === 'false'`)
    await evaluate(`(() => {
    const input = document.querySelector('input[type="search"]');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'iDoL');
    input.dispatchEvent(new Event('input', { bubbles: true }));
  })()`)
    await waitFor(`document.querySelector('input[type="search"]').value === 'iDoL'`)
    assert.deepEqual(
      await evaluate('window.sidebarLinkBuilds'),
      [],
      'loading and searches matching every item do not rebuild unchanged rows'
    )

    await evaluate(
      `window.testStore.getState().updateQuery({ javTags: [7], javSearchTerm: 'current', javPage: 5, javTempSort: 'title' })`
    )
    assert.equal(await evaluate(`new URL(${row(3)}.href).searchParams.has('tag_ids')`), false)
    assert.deepEqual(
      await evaluate(`(() => {
    const params = new URL(${row(3)}.href).searchParams;
    return [params.get('search'), params.get('page'), params.get('idol_ids')];
  })()`),
      [null, '1', '3']
    )
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-idol-2')`)
    await waitFor(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').includes('2')`)
    assert.deepEqual(
      await evaluate(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').sort()`),
      ['2', '3']
    )
    await evaluate(`${row(3)}.click()`)
    await waitFor(`${row(3)}.getAttribute('aria-current') === 'true'`)
    assert.deepEqual(
      await evaluate(`(() => {
        const state = window.testStore.getState()
        return [state.javIdolIds, state.javTags, state.javSearchTerm, state.javTempSort, state.javPage]
      })()`),
      [[2, 3], [], '', '', 1]
    )
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-idol-2')`)
    await waitFor(`new URL(${row(3)}.href).searchParams.get('idol_ids') === '3'`)

    await evaluate(
      `window.testStore.setState({ config: { jav_idol_prefer_chinese_name: 'true' } })`
    )
    await waitFor(`document.querySelector('a[title="Chinese 3"]')`)
    assert.ok(await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length < 60`))
  }
)

test(
  'sidebar settings toggle solo works independently of the idol page and survive reload',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-preference-test',
    })
    const settings = `document.querySelector('.jav-idol-sidebar button[aria-label="Idol sidebar settings"], .jav-idol-sidebar button[aria-label="女优侧边栏设置"]')`
    const option = `document.querySelector('[role="menuitemcheckbox"]')`
    const lastQuery = 'window.sidebarRequests?.at(-1)'
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javIdolSidebarRendering.html` })
    await waitFor(`${settings} && window.sidebarRequests?.length`)
    await evaluate(`${settings}.click()`)
    await waitFor(`${option}?.getAttribute('aria-checked') === 'true'`)
    await evaluate(`${option}.click()`)
    await waitFor(`!${option} && ${lastQuery}?.includes('solo=0')`)
    await reloadPage()
    await waitFor(`${settings} && ${lastQuery}?.includes('solo=0')`)
    assert.equal(await evaluate('window.testStore.getState().idolSoloOnly'), true)
    await evaluate(`${settings}.click()`)
    await waitFor(`${option}?.getAttribute('aria-checked') === 'false'`)
    await evaluate(`${option}.click()`)
    await waitFor(`!${option} && !${lastQuery}.includes('solo=0')`)
    assert.deepEqual(await evaluate('window.testStore.getState().javIdolIds'), [1])
  }
)
