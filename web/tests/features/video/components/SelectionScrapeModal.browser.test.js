import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'bulk scrape settings include off-page videos, deduplicate copies and close both dialogs without clearing selection after retry',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`window.testStore && document.querySelector('aside') &&
      window.requests.some(request => request.url.startsWith('/videos?')) &&
      !window.testStore.getState().loading`)
    await evaluate(`{
    window.batchSaves=[]
    const fallback=window.fetch
    const video={id:1,location_id:11,filename:'ABC-001.mp4',jav_scrape_override:'ABC-002'}
    window.testStore.setState({videos:[video],total:1})
    window.fetch=async(input,init={})=>{
      const path=new URL(input,location.origin).pathname
      if (path==='/videos/jav-scrape' && init.method==='PATCH') {
        const payload=JSON.parse(init.body)
        window.batchSaves.push(payload)
        if(window.batchSaves.length===1) return Response.json({error_en:'Try again'},{status:500})
        video.jav_scrape_override=payload.mode==='skip'?':skip':''
        return Response.json({updated:2})
      }
      if(path==='/videos')return Response.json({items:[video],total:1})
      return fallback(input,init)
    }
  }`)
    const modal = 'document.querySelector(\'[aria-label="Bulk Scrape Settings"]\')'
    const button = (text) =>
      `[...document.querySelectorAll('button')].find(button=>button.textContent==='${text}')`
    const click = async (selector) => {
      await waitFor(selector)
      await evaluate(`${selector}.click()`)
    }
    await evaluate(`window.testStore.setState({
      selectedVideoIds:new Set(['loc:11','loc:12','loc:33']),
      selectedVideoMeta:{
        'loc:11':{video_id:1,location_id:11,label:'ABC-001.mp4'},
        'loc:12':{video_id:1,location_id:12,label:'copy.mp4'},
        'loc:33':{video_id:3,location_id:33,label:'other.mp4',jav_id:42,jav_code:'ABC-042'}
      }
    })`)
    const ops = `document.querySelector('[aria-label="Selected Files"]')`
    for (const mode of ['skip', 'auto']) {
      await click('document.querySelector(\'[aria-label="Selection actions"]\')')
      await waitFor(ops)
      assert.equal(await evaluate(`${button('Add JAV Tags')}.disabled`), mode === 'auto')
      await click(button('Scrape Settings'))
      await waitFor(`${modal}?.querySelector('p')?.textContent === '3 files selected.'`)
      const save = button('Save')
      assert.equal(await evaluate(`${save}.disabled`), true)
      const choice = `${modal}.querySelector('input[value=${mode}]')`
      await click(choice)
      await click(save)
      if (mode === 'skip') {
        await waitFor(`${modal}?.querySelector('[role=alert]')?.textContent.includes('Try again')`)
        assert.equal(await evaluate(`${choice}.checked`), true)
        await click(save)
      }
      await waitFor(`!${modal} && !${ops} &&
      window.testStore.getState().videos[0]?.jav_scrape_override==='${mode === 'skip' ? ':skip' : ''}'`)
      assert.deepEqual(await evaluate('[...window.testStore.getState().selectedVideoIds]'), [
        'loc:11',
        'loc:12',
        'loc:33',
      ])
      assert.deepEqual(await evaluate('window.batchSaves.at(-1)'), { ids: [1, 3], mode })
    }
  }
)
