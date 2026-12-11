import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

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
    await evaluate(`(() => {
      const input = document.querySelector('input[type="search"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Idol 1500');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`)
    await evaluate(`document.querySelector('form').requestSubmit()`)
    await waitFor(`${row(1500)} && document.querySelector('li[aria-setsize="1"]')`)
    assert.equal(await evaluate(`${list}.scrollTop`), 0)
    assert.equal(await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length`), 1)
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
    const toggle = `document.querySelector('.jav-idol-sidebar button[aria-expanded]')`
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
    const otherToggle = `${other}.document.querySelector('.jav-idol-sidebar button[aria-expanded]')`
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
              const missing = url.pathname.includes('/2/')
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
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Draft');
    input.dispatchEvent(new Event('input', { bubbles: true }));
  })()`)
    await waitFor(`document.querySelector('input[type="search"]').value === 'Draft'`)
    assert.deepEqual(
      await evaluate('window.sidebarLinkBuilds'),
      [],
      'loading and search drafts do not rebuild rows'
    )

    await evaluate(
      `window.testStore.getState().updateQuery({ javTags: [7], javSearchTerm: 'current', javPage: 5, javTempSort: 'title' })`
    )
    await waitFor(`new URL(${row(3)}.href).searchParams.get('tag_ids') === '7'`)
    assert.deepEqual(
      await evaluate(`(() => {
    const params = new URL(${row(3)}.href).searchParams;
    return [params.get('search'), params.get('page'), params.get('idol_ids')];
  })()`),
      ['current', '1', '3']
    )
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-idol-2')`)
    await waitFor(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').includes('2')`)
    assert.deepEqual(
      await evaluate(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').sort()`),
      ['2', '3']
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
