import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'editor distinguishes confirmed no series from an unset series after saving',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const picker = `${modal}?.querySelectorAll('[aria-haspopup="listbox"]')[1]`
    await waitFor(edit)
    for (const [before, after, expected] of [
      ['Unknown series', 'No series', true],
      ['No series', 'Unknown series', false],
    ]) {
      await evaluate(`${edit}.click()`)
      await waitFor(`${picker}?.textContent === '${before}' && !${picker}.disabled`)
      await evaluate(`${picker}.click()`)
      await evaluate(
        `[...${modal}.querySelectorAll('[role="listbox"] button')].find(b=>b.textContent==='${after}').click()`
      )
      await waitFor(`${picker}.textContent === '${after}'`)
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(b=>b.textContent==='Save').click()`
      )
      await waitFor(
        `!${modal} && window.testStore.getState().javItems[0]?.no_series === ${expected}`
      )
    }
  }
)

for (const [label, id] of [
  ['Unknown series', -1],
  ['No series', 0],
]) {
  test(
    `${label} filter survives reload and clears independently of regular series`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t)
      await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
      const open = `document.querySelector('button[aria-label="Edit filters"]')`
      const input = `document.querySelector('input[placeholder="Search and choose a series"]')`
      const apply = `[...document.querySelectorAll('.jav-query-editor-modal button')].find(b=>b.textContent==='Apply Query')`
      await waitFor(`document.querySelector('.jav-card') && ${open}`)
      await evaluate(`${open}.click()`)
      await waitFor(input)
      await waitFor("window.requests.some(r=>r.url.startsWith('/jav/filter-options?'))")
      await command('Page.bringToFront')
      await command('Emulation.setFocusEmulationEnabled', { enabled: true })
      await evaluate(`${input}.focus()`)
      const option = `[...document.querySelectorAll('[role="listbox"] [role="option"]')].find(b=>b.textContent.includes('${label}'))`
      await waitFor(option)
      await evaluate(`${option}.click()`)
      await waitFor(
        `window.requests.some(r=>r.url.startsWith('/jav/filter-options?') && r.url.includes('series_id=${id}'))`
      )
      await evaluate(`${apply}.click()`)
      const selected = `window.testStore?.getState().javSeriesId === ${id} && window.requests.some(r=>r.url.startsWith('/jav?') && r.url.includes('series_id=${id}'))`
      await waitFor(selected)
      assert.equal(
        await evaluate("new URLSearchParams(location.search).get('series_id')"),
        String(id)
      )
      await reloadPage()
      await waitFor(selected)
      await waitFor(open)
      await evaluate(`${open}.click()`)
      const remove = `document.querySelector('button[aria-label="Remove series filter"]')`
      await waitFor(remove)
      await evaluate(`${remove}.click()`)
      await evaluate(`${apply}.click()`)
      await waitFor(
        "window.testStore.getState().javSeriesId === null && !location.search.includes('series_id=')"
      )
    }
  )
}
