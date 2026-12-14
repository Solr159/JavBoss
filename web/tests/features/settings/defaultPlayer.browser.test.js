import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'default player options save on click and follow playback capabilities',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(settings)
    await evaluate(settings + '.click()')
    const player = `[...document.querySelectorAll('aside button')].find(b=>b.textContent.startsWith('Player'))`
    await waitFor(player)
    await evaluate(player + '.click()')
    const group = `document.querySelector('[role="radiogroup"][aria-label="Default Player"]')`
    await waitFor(group)
    for (const value of ['browser', 'system', 'mpv']) {
      const input = `${group}.querySelector('input[value="${value}"]')`
      await evaluate(input + ".closest('label').click()")
      await waitFor(
        `window.testStore.getState().config.default_player === '${value}' && ${input}.checked && !${input}.disabled`
      )
    }
    await evaluate(
      `window.testStore.setState(s=>({config:{...s.config,desktop_integration_enabled:'false'}}))`
    )
    await waitFor(`!${group}.querySelector('input[value="system"]')`)
    await evaluate(
      `window.testStore.setState(s=>({config:{...s.config,browser_playback_only:'true'}}))`
    )
    await waitFor('!' + group)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
