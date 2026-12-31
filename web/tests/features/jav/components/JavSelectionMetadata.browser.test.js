import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'bulk edit keeps choices after a failure and refreshes the JAV list after retry',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await command('Page.bringToFront')
    await command('Emulation.setFocusEmulationEnabled', { enabled: true })
    const boxes = "document.querySelectorAll('.jav-card [role=checkbox]')"
    await waitFor(`${boxes}.length === 1`)
    await evaluate(`{
    const initial = window.testStore.getState().javItems[0]
    window.testStore.setState({javItems:[initial,{...initial,id:2,code:'ABC-002'}],javTotal:2})
    const fallback=window.fetch
    window.saves=[]
    window.fetch=async(input,init={})=>{
      const path=new URL(input,location.origin).pathname
      if(path==='/jav/studios/options')return Response.json({items:[{id:9,name:'Studio A'}],total:1})
      if(path==='/jav/items' && init.method==='PATCH'){
        window.saves.push(JSON.parse(init.body))
        return window.saves.length===1?Response.json({error_en:'Try again'},{status:400}):Response.json({updated:2})
      }
      if(path==='/jav' && window.saves.length===2) return Response.json({items:[],total:0})
      return fallback(input,init)
    }
  }`)
    await waitFor(`${boxes}.length === 2`)
    const click = async (selector) => {
      await waitFor(selector)
      await evaluate(`${selector}.click()`)
    }
    const button = (label) =>
      `[...document.querySelectorAll('button')].find(el=>el.textContent==='${label}')`
    await click(`${boxes}[0]`)
    await click(`${boxes}[1]`)
    await click(`document.querySelector('button[aria-label="Selection actions"]')`)
    await click(button('Bulk edit'))
    const submit = button('Apply to 2')
    await waitFor(`${submit}?.disabled`)
    const field = (index) =>
      `document.querySelectorAll('[aria-label="Bulk edit"] [role=combobox]')[${index}]`
    const option = (label) =>
      `[...document.querySelectorAll('[role=option]')].find(el=>el.textContent==='${label}')`
    const open = async (index) => {
      await waitFor(`${field(index)} && !${field(index)}.disabled`)
      await evaluate(`${field(index)}.dispatchEvent(new MouseEvent('mousedown',{bubbles:true}))`)
    }
    const checkSize = async (selector, fontSize, minHeight, maxHeight) => {
      await waitFor(selector)
      const size = await evaluate(`(() => {
        const element = ${selector}
        return { font: getComputedStyle(element).fontSize, height: element.offsetHeight }
      })()`)
      assert.equal(size.font, fontSize)
      assert.ok(
        size.height >= minHeight && size.height <= maxHeight,
        `${selector}: ${size.height}px`
      )
    }
    await checkSize(submit, '12px', 28, 32)
    for (const index of [0, 1, 2]) {
      await checkSize(`${field(index)}.parentElement`, '13px', 34, 36)
    }
    await open(1)
    await checkSize(option('No series'), '13px', 30, 32)
    await click(option('No series'))
    await click(submit)
    await waitFor(`document.querySelector('[aria-label="Bulk edit"] [role=alert]')`)
    assert.deepEqual(await evaluate('window.saves[0]'), {
      ids: [1, 2],
      series_id: 0,
      no_series: true,
    })
    await open(0)
    await click(option('Studio A'))
    await open(2)
    await checkSize(option('Censored'), '13px', 30, 32)
    await click(option('Censored'))
    await click(submit)
    await waitFor(`!${submit} && window.testStore.getState().javItems.length===0`)
    const ops = `document.querySelector('[aria-label="Selected JAV items"]')`
    await waitFor(`!document.querySelector('[role=dialog]')`)
    await click(`document.querySelector('button[aria-label="Selection actions"]')`)
    await waitFor(`${ops}?.checkVisibility() && ${ops}.querySelectorAll('li').length === 2`)
    assert.deepEqual(await evaluate('window.saves[1]'), {
      ids: [1, 2],
      studio_id: 9,
      series_id: 0,
      no_series: true,
      is_uncensored: false,
    })
  }
)
