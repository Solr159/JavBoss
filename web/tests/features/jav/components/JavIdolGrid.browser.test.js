import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'idol editor saves the primary name and aliases without a separate Japanese name',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-edit-test',
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/formFields.html?dialog=idol' })
    await waitFor(`document.querySelector('input[required]')?.value === 'Test actress'`)
    assert.match(
      await evaluate(`document.querySelector('input[required]').labels[0].innerText`),
      /^(Original Japanese name|日文原名)$/
    )
    for (const width of [1024, 375]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 800,
        deviceScaleFactor: 1,
        mobile: false,
      })
      const fields =
        await evaluate(`Array.from(document.querySelectorAll('form .form-field'), el => {
        const { top, left, right } = el.getBoundingClientRect()
        return { top, left, right }
      })`)
      assert.equal(fields.length, 9)
      assert.ok(fields.every(({ left, right }) => left >= 0 && right <= width))
      const rows = fields.map(({ top }) => top)
      assert.equal(new Set(rows).size, width === 1024 ? 3 : 6)
      assert.equal(rows[0] === rows[2], width === 1024)
    }
    await evaluate(`(() => {
      const name = document.querySelector('input[required]')
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(name, 'Renamed')
      name.dispatchEvent(new Event('input', { bubbles: true }))
      window.fetch = async (url, init) => {
        window.savedIdol = JSON.parse(init.body)
        return Response.json({id: 1, ...window.savedIdol})
      }
      document.querySelector('button[type="submit"]').click()
    })()`)
    await waitFor('window.savedIdol')
    const payload = await evaluate('window.savedIdol')
    assert.equal(payload.name, 'Renamed')
    assert.deepEqual(payload.aliases, ['Alias'])
    assert.equal(Object.hasOwn(payload, 'japanese_name'), false)
  }
)
