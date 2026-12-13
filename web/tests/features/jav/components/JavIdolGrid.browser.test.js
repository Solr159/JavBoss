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
    assert.doesNotMatch(await evaluate('document.body.innerText'), /Japanese name|日文名/)
    await evaluate(`(() => {
      window.fetch = async (url, init) => {
        window.savedIdol = JSON.parse(init.body)
        return Response.json({id: 1, ...window.savedIdol})
      }
      document.querySelector('button[type="submit"]').click()
    })()`)
    await waitFor('window.savedIdol')
    const payload = await evaluate('window.savedIdol')
    assert.equal(payload.name, 'Test actress')
    assert.deepEqual(payload.aliases, ['Alias'])
    assert.equal(Object.hasOwn(payload, 'japanese_name'), false)
  }
)
