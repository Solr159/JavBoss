import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

for (const view of ['video', 'jav']) {
  test(
    `${view} bulk actions close both dialogs and keep the selection for the next action`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=${view}` })
      const video = view === 'video'
      await waitFor(
        video
          ? `window.testStore && window.requests.some(r=>r.url.startsWith('/videos?')) && !window.testStore.getState().loading`
          : "document.querySelector('.jav-card')"
      )
      await evaluate(`{
      const fallback=window.fetch
      const tags=[{id:5,provider:3,name:'Example'}]
      window.testStore.setState({tags,javTagOptions:tags})
      window.mutations=[]
      window.fetch=async(input,init={})=>{
        const path=new URL(input,location.origin).pathname
        if(path==='/tags'||path==='/jav/tags')return Response.json(tags)
        if(path==='/jav/jav-favorite-groups')return Response.json({items:[{id:9,name:'Watch later'}]})
        if(init.method==='POST' && ['/videos/tags/add','/videos/tags/remove','/jav/tags/add','/jav/items/favorite-groups/add'].includes(path)){
          window.mutations.push([path,JSON.parse(init.body)])
          return Response.json({items:[{id:1,favorite_count:1}]})
        }
        return fallback(input,init)
      }
    }`)
      if (video) {
        await evaluate(`window.testStore.setState({
        selectedVideoIds:new Set(['loc:11','loc:22']),
        selectedVideoMeta:{
          'loc:11':{video_id:1,location_id:11,label:'one.mp4',jav_id:1,jav_code:'ABC-001'},
          'loc:22':{video_id:2,location_id:22,label:'two.mp4',jav_id:2,jav_code:'ABC-002'}
        }
      })`)
      } else {
        await evaluate("document.querySelector('.jav-card [role=checkbox]').click()")
      }
      const click = async (selector) => {
        await waitFor(`${selector} && !(${selector}).disabled`)
        await evaluate(`${selector}.click()`)
      }
      const ops = `document.querySelector('[aria-label="${video ? 'Selected Files' : 'Selected JAV items'}"]')`
      const button = (root, text) =>
        `[...${root}.querySelectorAll('button')].find(el=>el.textContent==='${text}')`
      const actions = video
        ? [
            ['Add Tags', 'Add'],
            ['Remove Tags', 'Remove'],
            ['Add JAV Tags', 'Add'],
          ]
        : [
            ['Add Tags', 'Add'],
            ['Add to favorites', 'Save'],
          ]
      for (const [label, submit] of actions) {
        await click(`document.querySelector('[aria-label="Selection actions"]')`)
        await waitFor(ops)
        await click(button(ops, label))
        await waitFor(`document.querySelectorAll('[role=dialog]').length===2`)
        const dialog = `document.querySelectorAll('[role=dialog]')[1]`
        if (label === 'Add JAV Tags') {
          await click(`${dialog}.querySelector('[aria-label="Add custom tag"]')`)
          await click(
            `[...${dialog}.querySelectorAll('button')].find(el=>el.textContent.startsWith('Example'))`
          )
        } else {
          await click(`${dialog}.querySelector('input[type=checkbox]')`)
        }
        await click(button(dialog, submit))
        await waitFor(`!document.querySelector('[role=dialog]')`)
        assert.equal(
          await evaluate(`document.querySelector('[aria-label="Selection menu"]')?.textContent`),
          video ? '2 selected' : '1 selected'
        )
      }
      assert.deepEqual(
        await evaluate('window.mutations'),
        video
          ? [
              ['/videos/tags/add', { tag_id: 5, video_ids: [1, 2] }],
              ['/videos/tags/remove', { tag_id: 5, video_ids: [1, 2] }],
              ['/jav/tags/add', { tag_id: 5, jav_ids: [1, 2] }],
            ]
          : [
              ['/jav/tags/add', { tag_id: 5, jav_ids: [1] }],
              ['/jav/items/favorite-groups/add', { jav_ids: [1], group_ids: [9] }],
            ]
      )
    }
  )
}
