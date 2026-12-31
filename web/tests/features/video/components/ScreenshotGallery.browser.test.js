import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

for (const scenario of ['video', 'jav', 'jav detail']) {
  const nested = scenario === 'jav detail'
  const view = nested ? 'jav' : scenario
  test(
    `${scenario} cover screenshots open next to the button and stay open while browsing`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Emulation.setDeviceMetricsOverride', {
        width: 1080,
        height: 850,
        deviceScaleFactor: 1,
        mobile: false,
      })
      await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=${view}` })
      await waitFor(
        view === 'jav'
          ? 'document.querySelector(".jav-card")'
          : 'window.requests?.some(r=>r.url.startsWith("/videos?"))'
      )
      await evaluate(`{
        const video = {id:11, location_id:11, filename:'Movie.mp4', path:'Movie.mp4', directory_path:'/videos'}
        const original = window.fetch
        window.fetch = (input,init) => {
          const path = new URL(input,location.origin).pathname
          if (path === '/videos') return Promise.resolve(Response.json({items:[video], total:1}))
          if (path.endsWith('/screenshots')) return Promise.resolve(Response.json({
            items: [{video_id:11,name:'mpv_00-00-10.jpg',url:'data:,shot'}]
          }))
          return original(input,init)
        }
        if ('${view}' === 'video') window.testStore.getState().loadVideos({force:true})
        else window.testStore.setState(state=>({javItems:state.javItems.map(item=>({...item,videos:[video]}))}))
      }`)
      const detail = `document.querySelector('[aria-labelledby="jav-detail-title-1"]')`
      if (nested) await evaluate("document.querySelector('.jav-card button').click()")
      const trigger = `${nested ? detail : 'document'}?.querySelector('button[aria-label="View screenshots"]')`
      const gallery = `document.querySelector('[role="dialog"][aria-label="Video Screenshots"]')`
      const escape = () =>
        command('Input.dispatchKeyEvent', {
          type: 'keyDown',
          key: 'Escape',
          code: 'Escape',
          windowsVirtualKeyCode: 27,
        })
      const hover = async (target) => {
        const point = await evaluate(`(() => {
          const rect = ${target}.getBoundingClientRect()
          return {x: rect.left + rect.width / 2, y: rect.top + rect.height / 2}
        })()`)
        await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
      }
      await waitFor(`${trigger} && !${trigger}.disabled`)
      if (nested) await evaluate(`${trigger}.scrollIntoView({block:'center'})`)
      await hover(trigger)
      await waitFor(`${gallery}?.querySelector('img')`)
      assert.ok(
        await evaluate(`(() => {
        const panel = ${gallery}.getBoundingClientRect()
        const button = ${trigger}.getBoundingClientRect()
        return panel.left >= 0 && panel.right <= innerWidth && panel.top >= 0 && panel.bottom <= innerHeight &&
          Math.min(Math.abs(panel.top-button.bottom), Math.abs(panel.bottom-button.top)) <= 10
      })()`)
      )
      await hover(`${gallery}.querySelector('h2')`)
      await evaluate('new Promise(resolve => setTimeout(resolve, 300))')
      assert.ok(await evaluate(`Boolean(${gallery})`))
      const preview = `document.querySelector('[aria-label="Screenshot preview"]')`
      await evaluate(`${gallery}.querySelector('img').click()`)
      await waitFor(preview)
      await hover(`${preview}.querySelector('button')`)
      await evaluate('new Promise(resolve => setTimeout(resolve, 300))')
      assert.ok(await evaluate(`Boolean(${preview})`))
      await escape()
      await waitFor(`!${preview} && ${gallery}`)
      if (nested) {
        await hover(`${gallery}.querySelector('h2')`)
        await waitFor(`${detail}?.contains(document.activeElement)`)
      } else {
        await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 1 })
        await waitFor(`!${gallery}`)
        await hover(trigger)
        await waitFor(gallery)
      }
      await escape()
      await waitFor(`!${gallery}`)
      if (nested) {
        assert.ok(
          await evaluate(`Boolean(${trigger}?.isConnected)`),
          'Escape must leave the detail dialog open'
        )
        await escape()
        await waitFor(`!${detail}`)
      }
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  )
}
