import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from './helpers/browser.js'

test(
  'application initializes and switches list pages without losing detail navigation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`window.requests?.some(r => r.url.startsWith('/videos?'))`)
    await waitFor(`document.querySelector('main')`)
    await waitFor(`document.title === 'Videos'`)
    assert.deepEqual(await evaluate('window.appErrors'), [])
    const display = `document.querySelector('aside button[aria-label="Display"]')`
    const settings = `document.querySelector('[role="dialog"][aria-labelledby="display-settings-title"]')`
    await evaluate(`${display}.click()`)
    await waitFor(settings)
    assert.equal(
      await evaluate(`${settings}.querySelector('[role="tab"][aria-selected="true"]').textContent`),
      'Videos'
    )
    assert.deepEqual(
      await evaluate(`[...${settings}.querySelectorAll('footer button')].map(b => b.textContent)`),
      ['Restore defaults', 'Save']
    )
    assert.equal(
      await evaluate(`${settings}.querySelector('input[type="number"]').matches(':disabled')`),
      false
    )
    await evaluate(`{
      const input = ${settings}.querySelector('input[type="number"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, '40');
      input.dispatchEvent(new Event('input', {bubbles: true}));
    }`)
    await evaluate(`${settings}.querySelector('[aria-label="Close settings"]').click()`)
    await waitFor(`!${settings}`)
    await evaluate(`${display}.click()`)
    await waitFor(settings)
    assert.equal(await evaluate('window.testStore.getState().pageSize'), 25)
    await waitFor(`${settings} && !${settings}.querySelector('fieldset').disabled`)
    assert.equal(await evaluate(`${settings}.querySelector('input[type="number"]').value`), '25')
    assert.equal(
      await evaluate(`${settings}.querySelector('input[type="number"]').matches(':disabled')`),
      false
    )
    await evaluate(`{
      const input = ${settings}.querySelector('input[type="number"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, '40');
      input.dispatchEvent(new Event('input', {bubbles: true}));
    }`)
    await evaluate(
      `Array.from(${settings}.querySelectorAll('button')).find(b => b.textContent === 'Save').click()`
    )
    await waitFor(`!${settings} && window.testStore.getState().pageSize === 40`)
    await evaluate(`document.querySelector('aside button[aria-label="JAV"]').click()`)
    await waitFor(`document.querySelector('.jav-card button')`)
    await waitFor(`document.title === 'JAV'`)
    await evaluate(`document.querySelector('.jav-card button').click()`)
    await waitFor(`document.querySelector('[aria-labelledby="jav-detail-title-1"]')`)
    await waitFor(`document.title === 'ABC-001 Test JAV'`)
    assert.ok((await evaluate('location.search')).includes('jav_detail=1'))
    await evaluate('history.back()')
    await waitFor(`!document.querySelector('[aria-labelledby="jav-detail-title-1"]')`)
    await waitFor(`document.title === 'JAV'`)
    for (const [tab, label] of [
      ['idol', 'Idols'],
      ['studio', 'Studios'],
      ['series', 'Series'],
      ['list', 'JAV'],
    ]) {
      await evaluate(`document.querySelector('aside button[aria-label="${label}"]').click()`)
      await waitFor(
        `window.testStore.getState().javTab === '${tab}' && document.querySelector('main')`
      )
      await waitFor(`document.title === '${label}'`)
      await evaluate(`${display}.click()`)
      await waitFor(settings)
      assert.equal(
        await evaluate(
          `${settings}.querySelector('[role="tab"][aria-selected="true"]').textContent`
        ),
        label
      )
      await evaluate(`${settings}.querySelector('[aria-label="Close settings"]').click()`)
      await waitFor(`!${settings}`)
    }
    await evaluate(
      `document.activeElement.blur(); window.dispatchEvent(new KeyboardEvent('keydown', {key: ' ', code: 'Space', bubbles: true}))`
    )
    await waitFor(`document.querySelector('[role="dialog"]')`)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)

test(
  'deleting a screenshot in playback refreshes the gallery that started it',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`window.requests?.some(r => r.url.startsWith('/videos?'))`)
    await evaluate(`{
      const fallback = window.fetch
      let items = [{name:'mpv_00-00-01.jpg',url:'data:,',is_cover:true}]
      window.fetch = async (input, init = {}) => {
        const { pathname } = new URL(input, location.origin)
        if (pathname === '/videos') return Response.json({items:[{id:1,filename:'Clip.mp4',location_id:11,path:'Clip.mp4',directory:{path:'/videos'}}],total:1})
        if (pathname === '/videos/1/screenshots') return Response.json({items})
        if (pathname === '/videos/1/cover') {
          const name = init.method === 'PUT' ? JSON.parse(init.body).screenshot_name : ''
          items = items.map(item => ({...item, is_cover:item.name === name}))
          return Response.json({id:1,cover_screenshot_name:name})
        }
        if (init.method === 'DELETE' && pathname.includes('/screenshots/')) {
          items = []
          return Response.json({})
        }
        if (pathname.endsWith('/streams')) return Response.json({location_id:11,preferred_kind:'direct',sources:[{kind:'direct',src:'data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQAAAAA=',mime_type:'audio/wav'}]})
        return fallback(input, init)
      }
      window.testStore.setState(state=>({config:{...state.config, default_player:'browser'}}))
      window.testStore.getState().loadVideos({force:true})
    }`)
    const gallery = `document.querySelector('[aria-label="View screenshots"]')`
    const play = `document.querySelector('button[aria-label="Play from here"]')`
    const shot = `document.querySelector('#browser-screenshots .player-shot')`
    await waitFor(gallery)
    await evaluate(`${gallery}.click()`)
    await waitFor(play)
    assert.equal(await evaluate(`${play}.offsetWidth`), 32)
    const restore = `document.querySelector('button[aria-label="Restore default cover"]')`
    const setCover = `document.querySelector('button[aria-label="Set as cover"]')`
    await evaluate(`${restore}.click()`)
    await waitFor(`${setCover} && !${setCover}.disabled`)
    assert.equal(await evaluate(`${setCover}.offsetWidth`), 32)
    await evaluate(`${setCover}.click()`)
    await waitFor(restore)
    const remove = `document.querySelector('button[aria-label="Delete screenshot"]')`
    assert.equal(await evaluate(`${remove}.offsetWidth`), 24)
    await evaluate(`${play}.click()`)
    await waitFor(`document.querySelector('.player-shell')`)
    await waitFor(shot)
    await evaluate(
      `${shot}.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true}))`
    )
    await waitFor(`!${shot}`)
    await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape'}))`)
    await waitFor(
      `!document.querySelector('.player-shell') && document.body.innerText.includes('No screenshots yet.')`
    )
    assert.equal(await evaluate(`Boolean(${play})`), false)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
