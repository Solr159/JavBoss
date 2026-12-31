import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'mpv title bar follows the player OS and restores the native default',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(settings)
    await evaluate(
      `window.testStore.setState(s=>({config:{...s.config,runtime_os:'darwin',runtime_player_os:'linux'}})); ${settings}.click()`
    )
    const modal = `document.querySelector('[aria-labelledby="global-settings-title"]')`
    const button = (text) =>
      `[...${modal}.querySelectorAll('button')].find(b=>b.textContent.includes('${text}'))`
    await waitFor(modal)
    await evaluate(`${button('Player')}.click()`)
    await evaluate(`${button('MPV Player')}.click()`)
    const label = `[...${modal}.querySelectorAll('label')].find(l=>l.textContent.includes('Hide Player Title Bar'))`
    await waitFor(`${modal}.textContent.includes('Keep Player On Top')`)
    assert.equal(await evaluate(`Boolean(${label})`), false)
    await evaluate(
      `fetch('/config',{method:'PATCH',body:JSON.stringify({runtime_os:'linux',runtime_player_os:'darwin'})}).then(r=>r.json()).then(config=>window.testStore.setState({config}))`
    )
    await waitFor(label)
    const box = `${label}.querySelector('input')`
    assert.equal(await evaluate(`${box}.checked`), false)
    await evaluate(`${box}.click(); ${button('Save')}.click()`)
    await waitFor('window.testStore.getState().config.player_hide_title_bar === true')
    await evaluate(`${button('Restore Defaults')}.click()`)
    await waitFor(`!${box}.checked`)
    await evaluate(`${button('Save')}.click()`)
    await waitFor('window.testStore.getState().config.player_hide_title_bar === false')
  }
)
