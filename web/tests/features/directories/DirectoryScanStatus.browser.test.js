import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'scan panel follows progress while collapsed and disappears after completion',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 375,
      height: 800,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor('window.testStore?.getState().directories.length')
    const panel = 'document.querySelector("section[aria-label=\'Directory scan progress\']")'
    const button = `${panel}.querySelector('button')`
    assert.equal(await evaluate(`Boolean(${panel})`), false)
    await evaluate(`(async () => {
      const original = window.fetch
      window.scans = [
        {id:1,path:'/videos',is_scanning:true,scanned_file_count:17,scan_elapsed_ms:65000},
        {id:2,path:'/cloud',work_status:'stopping'},
        {id:3,path:'/other',work_status:'organizing'}
      ]
      window.fetch = async (input,init) => {
        const url = new URL(input,location.origin)
        if (url.pathname === '/directories') return Response.json(window.scans)
        if (url.pathname === '/jav/scrape/tasks') {
          window.taskDirectory = url.searchParams.get('directory_id')
          return Response.json({tasks:[],total:0,counts:{}})
        }
        return original(input,init)
      }
      await window.testStore.getState().loadDirectories()
    })()`)
    await waitFor(`${panel}?.textContent.includes('00:01:05')`)
    assert.equal(await evaluate(`${panel}.querySelectorAll('li').length`), 2)
    assert.equal(
      await evaluate(
        `${panel}.getBoundingClientRect().left >= 0 && ${panel}.getBoundingClientRect().right <= innerWidth`
      ),
      true
    )
    assert.ok(
      await evaluate(`(() => {
      const row = ${panel}.querySelector('li')
      const label = row.querySelector('dt')
      const rect = label.getBoundingClientRect()
      const task = row.querySelector('button').getBoundingClientRect()
      return document.elementFromPoint(rect.left+2, rect.top+2) === label &&
        task.left >= row.querySelector('dl').getBoundingClientRect().right &&
        task.top <= rect.bottom && task.bottom >= rect.top
    })()`)
    )
    await evaluate(`${button}.click(); window.scans[0].scanned_file_count=1234`)
    await waitFor('window.testStore.getState().directories[0].scanned_file_count === 1234')
    assert.equal(await evaluate(`${button}.getAttribute('aria-expanded')`), 'false')
    await evaluate(`${button}.click()`)
    await waitFor(`${panel}.textContent.includes('1234')`)
    const settings = `document.querySelector('[aria-labelledby="global-settings-title"]')`
    const manage = `${panel}.querySelector('button:not([aria-expanded])')`
    await evaluate(`${manage}.click()`)
    await waitFor(`${settings}?.querySelector('section')?.textContent.includes('/videos')`)
    await evaluate(`${settings}.querySelectorAll('aside button')[1].click()`)
    await waitFor(`!${settings}.querySelector('section').textContent.includes('/videos')`)
    await evaluate(`${settings}.querySelector('[aria-label="Close global settings"]').click()`)
    await waitFor(`!${settings}`)
    await evaluate(`${manage}.click()`)
    await waitFor(`${settings}?.querySelector('section')?.textContent.includes('/videos')`)
    await evaluate(`${settings}.querySelector('[aria-label="Close global settings"]').click()`)
    await waitFor(`!${settings}`)
    const tasks = `document.querySelector('[aria-labelledby="directory-scrapes-title"]')`
    await evaluate(`${panel}.querySelectorAll('li button')[1].click()`)
    await waitFor(`${tasks}?.textContent.includes('/cloud') && window.taskDirectory === '2'`)
    await evaluate("window.scans.forEach(dir => dir.work_status='idle')")
    await waitFor(`!${panel}`)
    assert.equal(await evaluate(`Boolean(${tasks})`), true)
    await evaluate(`${tasks}.querySelector('[aria-label="Close"]').click()`)
    await waitFor(`!${tasks}`)
  }
)
