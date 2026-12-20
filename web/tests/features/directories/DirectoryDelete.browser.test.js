import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'directory deletion shows the host path, supports cancellation and retries only the selected directory',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 375,
      height: 720,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(`${settings} && window.testStore.getState().config.video_page_size`)
    const targetPath = '/videos/' + 'long-name-'.repeat(9)
    await evaluate(`{
      window.deletions = []
      window.confirm = () => { throw new Error('Unexpected native confirmation') }
      const directories = [
        {id: 1, path: '/host/keep', enabled: true},
        {id: 7, path: '/host${targetPath}', enabled: true},
      ]
      const originalFetch = window.fetch
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname
        if (path === '/directories') return Response.json(directories)
        if (path.startsWith('/directories/') && init.method === 'PATCH') {
          window.deletions.push([path, JSON.parse(init.body)])
          if (window.deletions.length === 1) {
            await new Promise(resolve => { window.finishDelete = resolve })
            return Response.json({error_en: 'Deletion failed'}, {status: 500})
          }
          directories[1].is_delete = true
          return Response.json(directories[1])
        }
        return originalFetch(input, init)
      }
      window.testStore.setState(s => ({config:{...s.config,host_path_prefix_enabled:'true'}}))
      ${settings}.click()
    }`)
    const manager = `document.querySelector('[aria-labelledby="global-settings-title"]')`
    const remove = `${manager}.querySelectorAll('button[aria-label="Delete"]')[1]`
    const modal = `document.querySelector('[aria-labelledby="directory-delete-title"]')`
    const action = (label) =>
      `[...${modal}.querySelectorAll('button')].find(b => b.textContent === '${label}')`
    const escape = () =>
      command('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: 'Escape',
        code: 'Escape',
        windowsVirtualKeyCode: 27,
      })
    await waitFor(remove)
    await evaluate(`${remove}.click()`)
    await waitFor(modal)
    assert.equal(
      await evaluate(`${modal}.querySelector('#directory-delete-path').textContent`),
      targetPath
    )
    const description = await evaluate(
      `${modal}.querySelector('#directory-delete-description').innerText`
    )
    assert.match(description, /^This only clears some temporary JavBoss data/)
    assert.match(description, /does not remove any of your folders or files/)
    assert.match(description, /keeps each video’s data.*automatically restores.*scans that video/)
    assert.ok(await evaluate(`${modal}.scrollWidth === ${modal}.clientWidth`))
    await evaluate(`${action('Cancel')}.click()`)
    await waitFor(`!${modal} && ${manager}`)
    await evaluate(`${remove}.click()`)
    await waitFor(modal)
    await escape()
    await waitFor(`!${modal} && ${manager}`)
    assert.deepEqual(await evaluate('window.deletions'), [])
    await evaluate(`${remove}.click()`)
    await waitFor(modal)
    await evaluate(`${action('Delete')}.click()`)
    await waitFor(
      `window.finishDelete && ${action('Deleting...')}?.disabled && ${action('Cancel')}.disabled`
    )
    await escape()
    await evaluate(`${action('Deleting...')}.click()`)
    assert.equal(await evaluate('window.deletions.length'), 1)
    await evaluate('window.finishDelete()')
    await waitFor(
      `${modal}.querySelector('[role="alert"]')?.textContent.includes('Deletion failed')`
    )
    await evaluate(`${action('Delete')}.click()`)
    await waitFor(
      `!${modal} && ${manager}.textContent.includes('/keep') && !${manager}.textContent.includes('/videos/')`
    )
    assert.deepEqual(await evaluate('window.deletions'), [
      ['/directories/7', { is_delete: true }],
      ['/directories/7', { is_delete: true }],
    ])
  }
)
