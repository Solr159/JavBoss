import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'video directory links reset filters in place without reloading the application',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-video-card-directory-test',
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=video&search=test&page=3`,
    })
    await waitFor(`window.testStore && document.querySelector('aside') &&
      window.requests.some(request => request.url.startsWith('/videos?')) &&
      !window.testStore.getState().loading`)
    const timeOrigin = await evaluate('performance.timeOrigin')
    const initialRequests = await evaluate(`window.requests.filter(request =>
      ['/config', '/auth/status', '/directories'].includes(request.url)).length`)

    for (const directory of ['旅行/100%_fun', '.']) {
      await evaluate(`window.testStore.setState({
        videos: [{id: 1, location_id: 1, directory_id: 1, filename: 'test.mp4',
          path: ${JSON.stringify(directory === '.' ? 'test.mp4' : `${directory}/test.mp4`)},
          tags: []}], total: 1
      })`)
      const link = `document.querySelector('.video-card a')`
      await waitFor(link)
      const href = await evaluate(`${link}.href`)
      const query = new URL(href).searchParams
      assert.equal(query.get('directory_id'), '1')
      assert.equal(query.get('subdirectory'), directory)
      assert.equal(query.has('search'), false)
      assert.equal(query.get('page'), '1')
      assert.deepEqual(
        await evaluate(`['ctrlKey', 'metaKey', 'shiftKey', 'altKey'].map(key => {
          let prevented;
          document.getElementById('root').addEventListener('click', event => {
            prevented = event.defaultPrevented;
            // Observe React's handler, then prevent an actual new tab in the test.
            event.preventDefault();
          }, {once: true});
          ${link}.dispatchEvent(new MouseEvent('click', {
            bubbles: true, cancelable: true, [key]: true
          }));
          return prevented;
        })`),
        [false, false, false, false]
      )
      await evaluate(`${link}.click()`)
      await waitFor(`location.href === ${JSON.stringify(href)} &&
        window.testStore.getState().videoSubdirectory === ${JSON.stringify(directory)} &&
        !window.testStore.getState().loading`)
      assert.equal(await evaluate('performance.timeOrigin'), timeOrigin)
      assert.equal(await evaluate('window.testStore.getState().searchTerm'), '')
      assert.equal(await evaluate(`document.querySelector('.filter-search input').value`), '')
      assert.equal(await evaluate('window.testStore.getState().page'), 1)
      const request = new URL(
        await evaluate(
          `window.requests.filter(request => request.url.startsWith('/videos?')).at(-1).url`
        ),
        origin
      ).searchParams
      assert.equal(request.get('directory_id'), '1')
      assert.equal(request.get('subdirectory'), directory)
      assert.equal(request.has('search'), false)
    }
    assert.equal(
      await evaluate(`window.requests.filter(request =>
        ['/config', '/auth/status', '/directories'].includes(request.url)).length`),
      initialRequests
    )
    await evaluate('history.back()')
    await waitFor(`window.testStore.getState().videoSubdirectory === '旅行/100%_fun'`)
    assert.equal(await evaluate('performance.timeOrigin'), timeOrigin)
  }
)

test(
  'video cards hide unwatched icons and show half-hour progress at the right of the duration row',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-video-card-watch-time-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`window.testStore && document.querySelector('aside') &&
      window.requests.some(request => request.url.startsWith('/videos?')) &&
      !window.testStore.getState().loading`)
    await evaluate(`window.testStore.setState({
      videos: [{id: 1, location_id: 1, filename: 'test.mp4', path: 'test.mp4',
        duration_sec: 2700, size: 1073741824, tags: []}], total: 1
    })`)
    const card = `document.querySelector('.video-card')`
    const indicator = `${card}.querySelector('.watch-time-icons')`
    await waitFor(card)
    assert.equal(await evaluate(`Boolean(${indicator})`), false)
    await evaluate(`window.testStore.setState(state => ({
      videos: state.videos.map(video => ({...video, watched_ms: 2700000}))
    }))`)
    await waitFor(indicator)
    assert.equal(await evaluate(`${indicator}.children.length`), 3)
    assert.equal(await evaluate(`Boolean(${card}.querySelector(':scope > [role="img"]'))`), false)
    assert.deepEqual(
      await evaluate(
        `[...${indicator}.querySelectorAll('svg:last-child')].map(icon => getComputedStyle(icon).clipPath)`
      ),
      ['inset(0px 0% 0px 0px)', 'inset(0px 50% 0px 0px)', 'inset(0px 100% 0px 0px)']
    )
    await evaluate(`${card}.style.width = '240px'`)
    const layout = await evaluate(`(() => {
      const indicator = ${indicator};
      const icons = indicator.getBoundingClientRect();
      const row = indicator.parentElement;
      const bounds = row.getBoundingClientRect();
      return {right: icons.right, rowRight: bounds.right, top: icons.top,
        rowTop: bounds.top, text: row.textContent};
    })()`)
    assert.equal(layout.right, layout.rowRight)
    assert.equal(layout.top, layout.rowTop)
    assert.match(layout.text, /45 (分钟|min)/)
    assert.match(await evaluate(`${indicator}.getAttribute('aria-label')`), /45 (分钟|min)/)
    await evaluate(`window.testStore.setState(state => ({
      config: {...state.config, video_watch_time_icon_minutes: 60},
      videos: state.videos.map(video => ({...video, watched_ms: 2700000}))
    }))`)
    await waitFor(
      `getComputedStyle(${indicator}.querySelector('svg:last-child')).clipPath === 'inset(0px 25% 0px 0px)'`
    )
    await evaluate(`window.testStore.setState(state => ({
      videos: state.videos.map(video => ({...video, watched_ms: 0}))
    }))`)
    await waitFor(`!${indicator}`)
  }
)

test(
  'Ctrl-click toggles video cards without playing and shows the selection menu for every page',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    const { result } = await command('Browser.getVersion')
    await command('Emulation.setUserAgentOverride', {
      userAgent: result.userAgent,
      acceptLanguage: 'zh-CN,zh',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`window.testStore && document.querySelector('aside') &&
      window.requests.some(request => request.url.startsWith('/videos?')) &&
      !window.testStore.getState().loading`)
    await evaluate(`window.testStore.setState({
      videos: [1,2].map(location_id=>({id:1,location_id,filename:'clip.mp4',path:'clip.mp4',tags:[]})),total:2
    })`)
    const card = "document.querySelector('.video-card')"
    const menu = "document.querySelector('button[aria-label=多选菜单]')"
    const hint = "document.querySelector('.filter-topbar__actions kbd')"
    const toggle = async (selector) => {
      await evaluate(
        `${card}.querySelector('${selector}').dispatchEvent(new MouseEvent('click',{bubbles:true,ctrlKey:true}))`
      )
    }
    await waitFor(card)
    await toggle('.video-card-cover')
    await waitFor(`${menu}?.textContent.includes('已选 1 项') && ${hint}?.checkVisibility()`)
    assert.deepEqual(await evaluate(`[...window.testStore.getState().selectedVideoIds]`), ['loc:1'])
    await evaluate(`${menu}.click()`)
    await waitFor("document.querySelector('[role=menuitem]')")
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[role=menuitem]')].map(item=>item.textContent)`
      ),
      ['选中本页面', '取消本页面', '选中全部页面', '取消全部页面']
    )
    await evaluate("document.querySelector('[role=menuitem]').click()")
    await waitFor(
      `!document.querySelector('[role=menu]') && ${menu}?.textContent.includes('已选 2 项')`
    )
    await toggle('button[aria-label=播放]')
    await waitFor(`${menu}?.textContent.includes('已选 1 项')`)
    assert.deepEqual(await evaluate(`[...window.testStore.getState().selectedVideoIds]`), ['loc:2'])
    await toggle('[title="clip.mp4"]')
    await waitFor(`${menu}?.textContent.includes('已选 2 项')`)
    await toggle('.video-select-check')
    await waitFor(`${menu}?.textContent.includes('已选 1 项')`)
    await evaluate("document.querySelectorAll('.video-select-check')[1].click()")
    await waitFor(`!${hint} && !${menu}`)
  }
)
