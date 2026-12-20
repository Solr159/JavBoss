import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'a group created after closing the picker is available but unchecked on the next work',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
    const buttons = `document.querySelectorAll('.jav-card button[aria-label="Add to JAV favorite groups"]')`
    await waitFor(buttons + '.length && window.testStore.getState().directories.length')
    await evaluate(`{
      const original = window.fetch
      const groups = [{id:1,name:'Old'}]
      window.fetch = async (input,init) => {
        const path = new URL(input,location.origin).pathname
        if(path === '/jav/jav-favorite-groups'){
          if(init?.method !== 'POST') return Response.json({items:groups})
          await new Promise(resolve => window.finishCreate = resolve)
          const created = {id:2,name:'New'}
          groups.push(created)
          return Response.json(created)
        }
        if(path === '/jav/items/1/favorite-groups') return Response.json({selected_group_ids:[]})
        if(path === '/jav/items/2/favorite-groups') return Response.json({selected_group_ids:[1]})
        return original(input,init)
      }
      window.testStore.setState(s => ({javItems:[...s.javItems,{...s.javItems[0],id:2,code:'ABC-002'}]}))
    }`)
    await evaluate(buttons + '[0].click()')
    const input = 'document.querySelector("[role=dialog] form input")'
    await waitFor(input)
    await evaluate(input + '.focus()')
    await command('Input.insertText', { text: 'New' })
    await evaluate('document.querySelector("[role=dialog] form button").click()')
    await waitFor('window.finishCreate')
    await evaluate(`document.querySelector('[aria-label="Close favorite group picker"]').click()`)
    await waitFor('!' + input)
    await evaluate('window.finishCreate()')
    await waitFor('window.testStore.getState().favoriteGroupsByType.jav.length === 2')
    await evaluate(buttons + '[1].click()')
    const labels = 'document.querySelectorAll("[role=dialog] label")'
    await waitFor(labels + '.length === 2')
    assert.deepEqual(
      await evaluate(
        `Array.from(${labels}, label => [label.querySelector('span').textContent, label.querySelector('input').checked])`
      ),
      [
        ['New', false],
        ['Old', true],
      ]
    )
  }
)
