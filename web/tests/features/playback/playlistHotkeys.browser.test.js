import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'dragging the playlist divider does not take focus or handle keys and preserves playback hotkeys',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    // Leave room for the screenshot panel to open beside the playing video.
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      chromeArgs: ['--window-size=1728,800'],
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/playerWindow.html` })
    await waitFor(`document.querySelector('#root > button')`)
    await evaluate(`{
      const wav = new Uint8Array(44 + 8000 * 60).fill(128);
      const header = new DataView(wav.buffer);
      const text = (at, value) => [...value].forEach((letter, i) => wav[at + i] = letter.charCodeAt(0));
      text(0, 'RIFF'); header.setUint32(4, wav.length - 8, true); text(8, 'WAVEfmt ');
      header.setUint32(16, 16, true); header.setUint16(20, 1, true); header.setUint16(22, 1, true);
      header.setUint32(24, 8000, true); header.setUint32(28, 8000, true);
      header.setUint16(32, 1, true); header.setUint16(34, 8, true);
      text(36, 'data'); header.setUint32(40, wav.length - 44, true);
      const mediaURL = URL.createObjectURL(new Blob([wav], {type:'audio/wav'}));
      window.screenshotRequests = []; window.shots=[];
      window.fetch = async (input, init = {}) => {
        const url = new URL(input, location.origin);
        if (url.pathname.endsWith('/streams')) return Response.json({location_id:11,
          preferred_kind:'direct', sources:[{kind:'direct',src:mediaURL,mime_type:'audio/wav'}]});
        if (url.pathname.endsWith('/screenshots')) {
          if(init.method==='POST'){
            const shot=JSON.parse(init.body)
            window.screenshotRequests.push(shot)
            window.shots.unshift({name:'mpv_00-00-'+String(shot.second).padStart(2,'0')+'.000.jpg',url:'data:,'})
          }
          return Response.json({items:window.shots})
        }
        if(init.method==='DELETE')window.shots=window.shots.filter(item=>!url.pathname.endsWith('/'+item.name))
        return Response.json({session_id:'test'});
      };
      document.querySelector('#root > button').click();
    }`)
    const player = `document.querySelector('.video-js').player`
    const divider = `document.querySelector('[data-playlist-resize]')`
    const width = () =>
      evaluate(`document.querySelector('#browser-playlist').getBoundingClientRect().width`)
    const press = async (key, modifiers = 0) => {
      await command('Input.dispatchKeyEvent', { type: 'keyDown', key, modifiers })
      await command('Input.dispatchKeyEvent', { type: 'keyUp', key, modifiers })
    }
    await waitFor(`${player}?.readyState() > 0 && !document.querySelector('[data-player-loading]')`)
    await evaluate(`${player}.pause(); ${player}.volume(0.5); ${player}.currentTime(10)`)
    await waitFor(`${player}.currentTime() === 10`)
    const initialWidth = await width()
    const start = await evaluate(`(() => {
      const rect = ${divider}.getBoundingClientRect();
      return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2};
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
      x: start.x + 32,
      y: start.y,
      buttons: 1,
    })
    await command('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      x: start.x + 32,
      y: start.y,
      button: 'left',
      clickCount: 1,
    })
    // CDP acknowledges input before React necessarily commits the resize.
    await waitFor(
      `document.querySelector('#browser-playlist').getBoundingClientRect().width === ${initialWidth + 32}`
    )
    assert.equal(await width(), initialWidth + 32)
    assert.equal(await evaluate(`document.activeElement === ${divider}`), false)

    // Player hotkeys still work without manually refocusing after dragging.
    await press('q')
    assert.equal(await evaluate(`${player}.volume()`), 0.45)
    await press('w')
    assert.equal(await evaluate(`${player}.volume()`), 0.5)
    await press('a')
    await waitFor(`${player}.currentTime() === 9`)
    await press('e')
    await waitFor('window.screenshotRequests.length === 1')
    assert.equal(await evaluate('window.screenshotRequests[0].second'), 9)
    const grid = "document.querySelector('#browser-screenshots')"
    await waitFor(grid + ".querySelector('.player-shot[aria-current]')")
    await evaluate(player + '.currentTime(20)')
    await press('e')
    await waitFor(grid + ".querySelectorAll('.player-shot').length===2")
    await evaluate(`
      window.shots.push({name:'mpv_00-00-40.jpg',url:'data:,'},{name:'mpv_00-60-00.jpg',url:'data:,'})
      window.dispatchEvent(new Event('focus'))
    `)
    await waitFor(grid + ".querySelectorAll('.player-shot').length===3")
    const markers = "document.querySelectorAll('.vjs-progress-holder .player-shot-marker')"
    const currentMarker = "document.querySelector('.player-shot-marker[data-current]')"
    await waitFor(`${markers}.length === 3 && ${markers}[1] === ${currentMarker}`)
    assert.deepEqual(
      await evaluate(`Array.from(${markers}, marker => {
        const bar = marker.parentElement.getBoundingClientRect()
        const rect = marker.getBoundingClientRect()
        return Math.round((rect.x + rect.width / 2 - bar.x) / bar.width * ${player}.duration())
      })`),
      [9, 20, 40]
    )
    assert.equal(await evaluate(`getComputedStyle(${currentMarker}).pointerEvents`), 'none')
    const hoverShot = async (index) => {
      const point = await evaluate(`(() => {
        const rect = ${grid}.querySelectorAll('.player-shot')[${index}].getBoundingClientRect()
        return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2}
      })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    }
    const markerWidth = (index) => `${markers}[${index}].getBoundingClientRect().width`
    assert.equal(await evaluate(markerWidth(0)), 1)
    await hoverShot(0)
    await waitFor(`${markerWidth(0)} === 3 && ${markers}[1] === ${currentMarker}`)
    assert.equal(await evaluate(markerWidth(1)), 3)
    assert.equal(
      await evaluate(`getComputedStyle(${markers}[0]).backgroundColor`),
      'rgb(255, 255, 255)'
    )
    assert.equal(await evaluate(`${player}.currentTime()`), 20)
    await hoverShot(2)
    await waitFor(`${markerWidth(0)} === 1 && ${markerWidth(2)} > 1`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
    await waitFor(`${markerWidth(2)} === 1`)
    // Removing a hovered button can unmount it without firing mouseleave.
    await hoverShot(2)
    await waitFor(`${markerWidth(2)} === 3`)
    await evaluate(
      "window.removedShot = window.shots.splice(2, 1)[0]; window.dispatchEvent(new Event('focus'))"
    )
    await waitFor(`${markers}.length === 2`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
    await evaluate(
      "window.shots.push(window.removedShot); window.dispatchEvent(new Event('focus'))"
    )
    await waitFor(`${markers}.length === 3`)
    assert.equal(await evaluate(markerWidth(2)), 1, 'restoring a screenshot must not restore hover')
    assert.ok(
      await evaluate(`(()=>{
      const shots = ${grid}.querySelectorAll('.player-shot')
      return shots[0].offsetWidth > 0 && shots[0].offsetWidth === shots[2].offsetWidth
    })()`)
    )
    await evaluate(`
      for (let second = 0; second < 40; second++) {
        window.shots.push({name:'mpv_00-01-' + String(second).padStart(2, '0') + '.jpg',url:'data:,'})
      }
      window.dispatchEvent(new Event('focus'))
    `)
    await waitFor(grid + ".querySelectorAll('.player-shot').length===43")
    assert.equal(await evaluate(`${markers}.length`), 4, 'ignore screenshots beyond the duration')
    assert.ok(
      await evaluate(`(() => {
        const list = ${grid}.querySelector('.player-shot-grid')
        const first = list.firstElementChild.getBoundingClientRect()
        const nextRow = Array.from(list.children, shot => shot.getBoundingClientRect())
          .find(rect => rect.top > first.top)
        return list.scrollHeight > list.clientHeight && nextRow?.top > first.bottom
      })()`),
      'many screenshots should scroll without overlapping rows'
    )
    await evaluate("window.shots.splice(2); window.dispatchEvent(new Event('focus'))")
    await waitFor(grid + ".querySelectorAll('.player-shot').length===2")
    await evaluate(player + '.currentTime(23)')
    await press('3')
    await waitFor(player + '.currentTime()===9')
    await press('4')
    await waitFor(player + '.currentTime()===20')
    // A real click leaves focus on the screenshot when the next hotkey fires.
    const firstShot = grid + ".querySelector('.player-shot')"
    await hoverShot(0)
    await waitFor(`${markers}[0].hasAttribute('data-hovered')`)
    await evaluate(`${firstShot}.focus(); ${firstShot}.click()`)
    await waitFor(player + '.currentTime()===9')
    await waitFor(`${firstShot}.matches('[aria-current]')`)
    await waitFor(`${markers}[0] === ${currentMarker}`)
    assert.equal(
      await evaluate(`getComputedStyle(${currentMarker}).backgroundColor`),
      'rgb(26, 128, 255)'
    )
    await press('x')
    await waitFor(player + '.currentTime()===14')
    assert.ok(await evaluate(`${firstShot}.matches('[aria-current]')`))
    assert.equal(await evaluate(`getComputedStyle(${firstShot}).outlineWidth`), '4px')
    await evaluate(
      grid +
        ".querySelector('.player-shot:last-child').dispatchEvent(new MouseEvent('contextmenu',{bubbles:true}))"
    )
    await waitFor(grid + ".querySelectorAll('.player-shot').length===1")
    assert.equal(await evaluate('window.shots[0].name'), 'mpv_00-00-09.000.jpg')
    await hoverShot(0)
    await waitFor(`${currentMarker}.hasAttribute('data-hovered')`)
    await press('2')
    await waitFor('!' + grid)
    assert.equal(await evaluate(`${currentMarker}.hasAttribute('data-hovered')`), false)
    assert.equal(await evaluate(`${markers}.length`), 1)
    await evaluate(player + '.currentTime(0)')
    await waitFor(`!${currentMarker} && ${markers}.length === 1`)
    await evaluate(
      "document.querySelector('.vjs-control-bar [aria-controls=browser-screenshots]').click()"
    )
    await waitFor(grid)
    await press('Tab')
    await waitFor("document.querySelector('.player-hotkey-hint')")
    await press('Tab')
    await waitFor("!document.querySelector('.player-hotkey-hint')")
    await press(' ')
    await waitFor(`!${player}.paused()`)
    await press(' ')
    await waitFor(`${player}.paused()`)
    assert.equal(await evaluate(`document.activeElement === ${divider}`), false)

    await command('Page.bringToFront')
    await command('Runtime.evaluate', {
      expression: "document.querySelector('.video-js').requestFullscreen()",
      userGesture: true,
      awaitPromise: true,
    })
    await waitFor("document.fullscreenElement && !document.querySelector('#browser-screenshots')")
    await press('2')
    await waitFor("document.fullscreenElement.querySelector('#browser-screenshots .player-shot')")
    await evaluate('document.exitFullscreen()')
    await waitFor(
      "!document.fullscreenElement && document.querySelector('#browser-screenshots') && document.querySelector('#browser-playlist')"
    )

    const resizedWidth = await width()
    // The divider must neither resize nor consume any of its former keyboard controls.
    for (const key of ['ArrowLeft', 'ArrowRight', 'Home', 'End']) {
      assert.equal(
        await evaluate(`${divider}.dispatchEvent(new KeyboardEvent('keydown', {
        key: ${JSON.stringify(key)}, bubbles: true, cancelable: true
      }))`),
        true
      )
      assert.equal(await width(), resizedWidth)
    }
    await press('Escape')
    await waitFor(`!document.querySelector('.player-window')`)
    const reopen = async () => {
      await evaluate(`document.querySelector('#root > button').click()`)
      await waitFor(
        `${player}?.readyState() > 0 && !document.querySelector('[data-player-loading]')`
      )
    }
    await reopen()
    await waitFor(grid + "?.querySelector('.player-shot')")
    await press('2')
    await waitFor('!' + grid)
    await press('Escape')
    await waitFor(`!document.querySelector('.player-window')`)
    await evaluate(`window.playerHotkeys = [
      {key:'?',action:'toggle-playlist'}, {key:'j',action:'toggle-playlist'}, {key:'k',action:'toggle-screenshots'},
      {key:'n',action:'previous-screenshot'}, {key:'m',action:'next-screenshot'}
    ]`)
    await reopen()
    await evaluate(`${player}.pause(); ${player}.currentTime(0)`)
    await evaluate(
      `window.shots.push({name:'mpv_00-00-20.jpg',url:'data:,'},{name:'mpv_00-00-20.000.jpg',url:'data:,'});window.dispatchEvent(new Event('focus'))`
    )
    await press('1')
    await press('2')
    await press('4')
    await press('Tab')
    await waitFor("document.querySelector('.player-hotkey-hint')")
    const hint = await evaluate("document.querySelector('.player-hotkey-hint').innerText")
    for (const key of ['J', 'K', 'N', 'M']) assert.match(hint, new RegExp(key + '[:：]'))
    assert.doesNotMatch(hint, /^[1-4][:：]/m)
    assert.equal(await evaluate(player + '.currentTime()'), 0)
    assert.equal(await evaluate('!' + grid), true)
    await press('?', 8)
    await waitFor("!document.querySelector('#browser-playlist')")
    await press('k')
    await waitFor(grid + "?.querySelectorAll('.player-shot').length===3")
    await press('k')
    await waitFor('!' + grid)
    await press('m')
    await waitFor(player + '.currentTime()===9')
    await press('m')
    await waitFor(player + '.currentTime()===20')
    await waitFor(`${markers}.length === 2 && ${markers}[1] === ${currentMarker}`)
    await press('n')
    await waitFor(player + '.currentTime()===9')
    assert.equal(await evaluate('!' + grid), true)
    await press('Escape')
    await waitFor(`!document.querySelector('.player-window')`)
    await evaluate("window.playerHotkeys = [{key:'j',action:'seek',amount:5}]")
    await reopen()
    await evaluate(`${player}.pause(); ${player}.currentTime(0)`)
    await press('1')
    await press('2')
    await press('4')
    await press('j')
    await waitFor(player + '.currentTime()===5')
    assert.equal(await evaluate('!' + grid), true)
    assert.equal(await evaluate("!!document.querySelector('#browser-playlist')"), true)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
