import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'directory duplicates show cross-directory paths and delete selected copies with partial results',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    const button = (label) =>
      `[...document.querySelectorAll('button')].find(b => b.textContent === ${JSON.stringify(label)})`
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); ${button('Next')}.click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-11')`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      0
    )
    for (const id of [22, 23])
      assert.equal(
        await evaluate(`document.querySelector('#duplicate-location-${id}').disabled`),
        true
      )
    assert.ok(
      await evaluate(
        `document.body.textContent.includes('/backup/copy.mp4') && document.body.textContent.includes('/offline/other.mp4')`
      )
    )
    await evaluate(`${button('Keep one per group')}.click()`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-12', 'duplicate-location-13']
    )
    await evaluate(`${button('Delete selected (2)')}.click()`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [])
    await evaluate(
      `window.confirmDelete = true; window.holdDelete = true; ${button('Delete selected (2)')}.click()`
    )
    await waitFor('window.finishDelete')
    assert.equal(await evaluate(`${button('Back')}.disabled`), true)
    assert.equal(
      await evaluate(`document.querySelector('button[aria-label="Close"]').disabled`),
      true
    )
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    assert.equal(
      await evaluate(`Boolean(document.querySelector('#directory-duplicates-title'))`),
      true
    )
    await evaluate('window.holdDelete = false; window.finishDelete()')
    await waitFor(`document.body.textContent.includes('Deleted 1 files; 1 failed.')`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [
      '/videos/1/locations/12',
      '/videos/1/locations/13',
    ])
    assert.deepEqual(await evaluate('window.reconciledLocations'), ['loc:12'])
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-12') === null`), true)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-11') !== null`), true)
    assert.ok(
      await evaluate(`document.body.textContent.includes('/backup/locked.mp4：File is locked')`)
    )
    assert.equal(await evaluate(`${button('Delete selected (0)')}.disabled`), true)
    await evaluate(`document.querySelector('#duplicate-select-all').click()`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-11', 'duplicate-location-13', 'duplicate-location-21']
    )
    await evaluate(`window.confirmDelete = false; ${button('Delete selected (3)')}.click()`)
    assert.ok(await evaluate(`window.confirmMessage.includes('All locations of 1 groups')`))
    for (const [width, height] of [
      [390, 640],
      [1280, 720],
    ]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: false,
      })
      assert.ok(
        await evaluate(
          `(() => { const rect = document.querySelector('[aria-labelledby="directory-duplicates-title"]').getBoundingClientRect(); return rect.left >= 0 && rect.right <= innerWidth && rect.bottom <= innerHeight; })()`
        )
      )
    }
    await evaluate(`window.failLookup = true; ${button('Refresh')}.click()`)
    await waitFor(`document.querySelector('[role="alert"]')?.textContent === 'Lookup failed'`)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-11') === null`), true)
    await evaluate(`${button('Back')}.click()`)
    await waitFor(`document.querySelector('#directory-process-duplicates')?.checked`)
  }
)
