import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'player window moves, resizes and restores its geometry across reopen and reload',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t)
    const resizeViewport = async (width, height) => {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: false,
      })
    }
    await resizeViewport(1280, 900)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/playerWindow.html` })
    const open = async () => {
      await waitFor(`document.querySelector('#root > button')`)
      await evaluate(`document.querySelector('#root > button').click()`)
      await waitFor(`document.querySelector('.video-js')?.player`)
      await evaluate(
        `new Promise(resolve => document.querySelector('.video-js').player.ready(resolve))`
      )
    }
    const box = () =>
      evaluate(`(() => {
      const {x,y,width,height} = document.querySelector('.player-window').getBoundingClientRect();
      return {x,y,width,height};
    })()`)
    const paint = () =>
      evaluate(
        `new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))`
      )
    const drag = async (selector, dx, dy) => {
      // Finish layout/ResizeObserver work before starting the next gesture.
      await paint()
      const start = await evaluate(`(() => {
        const {x,y,width,height} = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();
        return {x:Math.round((Math.max(0,x)+Math.min(innerWidth,x+width))/2),y:y+height/2};
      })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...start })
      await command('Input.dispatchMouseEvent', {
        type: 'mousePressed',
        ...start,
        button: 'left',
        clickCount: 1,
      })
      await command('Input.dispatchMouseEvent', {
        type: 'mouseMoved',
        x: Math.max(0, start.x + dx),
        y: Math.max(0, start.y + dy),
        buttons: 1,
      })
      await command('Input.dispatchMouseEvent', {
        type: 'mouseReleased',
        x: Math.max(0, start.x + dx),
        y: Math.max(0, start.y + dy),
        button: 'left',
        clickCount: 1,
      })
      // CDP acknowledges input before React's update has necessarily been painted.
      await paint()
    }
    await open()
    const initial = await box()
    const requests = await evaluate('window.streamRequests.length')
    await drag('[data-player-resize="se"]', 800 - initial.width, 480 - initial.height)
    assert.deepEqual(await box(), { ...initial, width: 800, height: 480 })
    await drag('.player-window h2', 180 - initial.x, 130 - initial.y)
    const saved = { x: 180, y: 130, width: 800, height: 480 }
    assert.deepEqual(await box(), saved)
    assert.equal(await evaluate('window.streamRequests.length'), requests)
    const heights = await evaluate(
      `['.player-shell','#browser-playlist'].map(selector=>document.querySelector(selector).getBoundingClientRect().height)`
    )
    assert.equal(heights[0], heights[1])
    assert.ok(heights[0] < saved.height)

    // The divider resizes only the playlist, keeping the player and source intact.
    const playlistWidth = () =>
      evaluate(`document.querySelector('#browser-playlist').getBoundingClientRect().width`)
    const beforeWidth = await playlistWidth()
    await evaluate(`window.playerBeforeResize = document.querySelector('.video-js').player; void 0`)
    await drag('[data-playlist-resize]', 100, 0)
    assert.equal(await playlistWidth(), beforeWidth + 100)
    await drag('[data-playlist-resize]', -40, 0)
    const savedPlaylistWidth = beforeWidth + 60
    assert.equal(await playlistWidth(), savedPlaylistWidth)
    assert.deepEqual(await box(), saved)
    assert.equal(await evaluate('window.streamRequests.length'), requests)
    assert.equal(
      await evaluate(`window.playerBeforeResize === document.querySelector('.video-js').player`),
      true
    )
    assert.equal(
      await evaluate(`Number(localStorage.getItem('javboss.player.playlistWidth'))`),
      savedPlaylistWidth
    )
    await evaluate(`document.querySelector('button[aria-controls="browser-playlist"]').click()`)
    await waitFor(`!document.querySelector('[data-playlist-resize]')`)
    await evaluate(`document.querySelector('button[aria-controls="browser-playlist"]').click()`)
    await waitFor(`document.querySelector('#browser-playlist')`)
    assert.equal(await playlistWidth(), savedPlaylistWidth)

    // Toolbar buttons must retain their click action without moving the window.
    await evaluate(`document.querySelectorAll('.player-playlist-item')[1].click()`)
    await waitFor(`document.querySelector('.player-window h2').textContent === 'Second video'`)
    assert.deepEqual(await box(), saved)
    await evaluate(`document.querySelector('button[aria-label="Close"]').click()`)
    await waitFor(`!document.querySelector('.player-window')`)
    await open()
    assert.deepEqual(await box(), saved)
    await reloadPage()
    await waitFor(`!document.querySelector('.player-window')`)
    await open()
    assert.deepEqual(await box(), saved)

    assert.equal(await playlistWidth(), savedPlaylistWidth)
    await resizeViewport(390, 320)
    await paint()
    assert.equal((await box()).width, saved.width)
    assert.equal(await playlistWidth(), savedPlaylistWidth)
    assert.ok((await box()).x + savedPlaylistWidth + 8 < 390)
    await resizeViewport(1280, 900)
    await waitFor(`document.querySelector('.player-window').getBoundingClientRect().width === 800`)
    assert.deepEqual(await box(), saved)

    assert.equal(await playlistWidth(), savedPlaylistWidth)
    // Dragging beyond either limit still leaves both panels usable.
    await drag('[data-playlist-resize]', 500, 0)
    assert.equal(
      await playlistWidth(),
      await evaluate(
        `Number(document.querySelector('[data-playlist-resize]').getAttribute('aria-valuemax'))`
      )
    )
    await drag('[data-playlist-resize]', -400, 0)
    assert.equal(await playlistWidth(), 128)

    // Top-left resize moves the origin and preserves the opposite corner.
    await drag('[data-player-resize="nw"]', 40, 30)
    assert.deepEqual(await box(), { x: 220, y: 160, width: 760, height: 450 })
    await drag('.player-window h2', -280, -900)
    assert.deepEqual(await box(), { x: -60, y: 8, width: 760, height: 450 })
    const videoBox = () =>
      evaluate(`(() => {
      const {x,y,width,height} = document.querySelector('.player-shell').getBoundingClientRect();
      return {x,y,width,height};
    })()`)
    const toggleShots = async () => {
      await evaluate(
        `document.querySelector('button[aria-controls="browser-screenshots"]').click()`
      )
      await paint()
    }
    const toggleList = async () => {
      await evaluate(`document.querySelector('button[aria-controls="browser-playlist"]').click()`)
      await paint()
    }
    await toggleList()
    const withoutList = await videoBox()
    await toggleList()
    assert.equal((await box()).x, -60)
    assert.deepEqual(await videoBox(), withoutList)
    const beforeShots = await videoBox()
    await toggleShots()
    assert.deepEqual(await videoBox(), beforeShots)
    const expanded = await box()
    assert.equal(await evaluate("document.querySelector('#browser-screenshots').offsetWidth"), 248)
    await drag('[role="separator"][aria-controls="browser-screenshots"]', -80, 0)
    assert.deepEqual(await box(), expanded)
    assert.equal((await videoBox()).width, beforeShots.width - 80)
    const reopen = async () => {
      await evaluate(`document.querySelector('button[aria-label="Close"]').click()`)
      await waitFor(`!document.querySelector('.player-window')`)
      await open()
      await paint()
    }
    const resized = await videoBox()
    await reopen()
    assert.deepEqual(await videoBox(), resized)
    assert.equal(await evaluate("document.querySelector('#browser-screenshots').offsetWidth"), 328)
    assert.deepEqual(await box(), expanded)
    await reloadPage()
    await waitFor(`!document.querySelector('.player-window')`)
    await open()
    assert.deepEqual(await box(), expanded)
    assert.deepEqual(await videoBox(), resized)
    await drag('.player-window h2', 36, 24)
    const moved = await videoBox()
    await toggleShots()
    assert.deepEqual(await videoBox(), moved)

    // Expand beyond the right edge without moving or shrinking the video.
    await drag('.player-window h2', 420, 0)
    const nearEdge = await box()
    const nearEdgeVideo = await videoBox()
    await toggleShots()
    assert.ok((await box()).width + nearEdge.x > 1280)
    assert.deepEqual(await videoBox(), nearEdgeVideo)
    await toggleShots()
    assert.deepEqual(await box(), nearEdge)

    await toggleShots()
    const constrained = await box()
    const leftWidth = await playlistWidth()
    const constrainedVideo = await videoBox()
    await drag('[role="separator"][aria-controls="browser-screenshots"]', 32, 0)
    assert.deepEqual(await box(), constrained)
    assert.equal(await playlistWidth(), leftWidth)
    assert.equal((await videoBox()).width, constrainedVideo.width + 32)
    // Close both panels after dragging far left, then recover via the visible title.
    await drag('.player-window h2', -2000, 0)
    const offscreen = await videoBox()
    await toggleShots()
    await toggleList()
    assert.deepEqual(await videoBox(), offscreen)
    const clipped = await box()
    assert.ok(clipped.x < 0)
    await drag('.player-window h2', 120 - clipped.x, 0)
    assert.deepEqual(await box(), { ...clipped, x: 120 })
    assert.deepEqual(await evaluate('window.appErrors'), [])

    const collapsed = await videoBox()
    await reopen()
    assert.equal(await playlistWidth(), leftWidth)
    assert.deepEqual(await videoBox(), collapsed)
    await drag('.player-window h2', 35, 10)
    const withPlaylist = await videoBox()
    await command('Page.navigate', { url: `${origin}/tests/fixtures/playerWindow.html?single` })
    await waitFor(`location.search === '?single' && !document.querySelector('.player-window')`)
    await open()
    assert.equal(await evaluate(`!!document.querySelector('#browser-playlist')`), false)
    assert.deepEqual(await videoBox(), withPlaylist)

    await evaluate(`localStorage.setItem('javboss.player.window', '{broken json')`)
    await reloadPage()
    await waitFor(`!document.querySelector('.player-window')`)
    await open()
    assert.deepEqual(await box(), initial)
  }
)

test(
  'Escape restores JAV play focus without revealing all cover actions, like the detail trigger',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/playerWindow.html?jav` })
    const play = `document.querySelector('.jav-card button[aria-label="Play"]')`
    await waitFor(play)
    const point = await evaluate(`(() => {
      const rect = ${play}.getBoundingClientRect();
      return {x:rect.x + rect.width / 2, y:rect.y + rect.height / 2};
    })()`)
    const opacity = `getComputedStyle(${play}.closest('.card-hover-focus-visible')).opacity`
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor(`${opacity} === '1'`)
    for (const type of ['mousePressed', 'mouseReleased'])
      await command('Input.dispatchMouseEvent', {
        type,
        ...point,
        button: 'left',
        clickCount: 1,
      })
    await waitFor(`document.querySelector('.video-js')?.player`)
    await evaluate(
      `new Promise(resolve => document.querySelector('.video-js').player.ready(resolve))`
    )
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    for (const type of ['keyDown', 'keyUp'])
      await command('Input.dispatchKeyEvent', {
        type,
        key: 'Escape',
        code: 'Escape',
        windowsVirtualKeyCode: 27,
      })
    await waitFor(`!document.querySelector('.player-window')`)
    assert.equal(await evaluate(`document.activeElement === ${play}`), true)
    assert.equal(await evaluate(`${play}.matches(':focus-visible')`), true)
    assert.equal(await evaluate(`${play}.closest('.card-hover-scope').matches(':hover')`), false)
    await waitFor(`${opacity} === '0'`)
    // Real hover and keyboard focus on other cover actions retain their existing behavior.
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor(`${opacity} === '1'`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    for (const type of ['keyDown', 'keyUp'])
      await command('Input.dispatchKeyEvent', {
        type,
        key: 'Tab',
        code: 'Tab',
        windowsVirtualKeyCode: 9,
      })
    await waitFor(`${opacity} === '1'`)
  }
)

for (const width of [390, 1024]) {
  test(
    `first layout keeps video and close button visible at ${width}px with both panels open`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: `${origin}/tests/fixtures/playerWindow.html` })
      await waitFor(`document.querySelector('#root > button')`)
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 800,
        deviceScaleFactor: 1,
        mobile: false,
      })
      await evaluate(`{
        // One minute of silent 8-bit PCM at 8 kHz.
        const header = Uint8Array.from(atob('UklGRiRTBwBXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQBTBwA='), c => c.charCodeAt(0))
        const src = URL.createObjectURL(new Blob([header, new Uint8Array(480000).fill(128)], {type:'audio/wav'}))
        window.fetch = async (input) => {
          const path = new URL(input, location.origin).pathname
          if (path.endsWith('/streams')) return Response.json({
            sources: [{kind:'direct',src,mime_type:'audio/wav'}]
          })
          if (path.endsWith('/screenshots')) return new Promise(resolve => {
            window.sendShots = () => resolve(Response.json({
              items: [{name:'mpv_00-00-10.jpg',url:'data:,'}]
            }))
          })
          return Response.json({})
        }
        document.querySelector('#root > button').click()
      }`)
      await waitFor('window.sendShots')
      const fits = () =>
        evaluate(`['.player-close-button','.player-shell'].every(selector => {
        const rect = document.querySelector(selector).getBoundingClientRect()
        return rect.left >= 0 && rect.right <= innerWidth && rect.width > 0
      })`)
      assert.ok(await fits())
      await waitFor(`document.querySelector('#browser-playlist')`)
      await evaluate('window.sendShots()')
      await waitFor(`document.querySelector('#browser-screenshots')`)
      assert.equal(await evaluate(`document.querySelector('#browser-playlist').offsetWidth`), 240)
      assert.equal(
        await evaluate(`document.querySelector('#browser-screenshots').offsetWidth`),
        248
      )
      const outer = await evaluate(
        `document.querySelector('.player-window').getBoundingClientRect().toJSON()`
      )
      if (width === 390) {
        assert.ok(outer.left < 0 && outer.right > width)
        assert.equal(outer.width, 360 + 240 + 248 + 16)
      } else {
        assert.ok(outer.left >= 0 && outer.right <= width)
      }
      assert.ok(await fits())
    }
  )
}
