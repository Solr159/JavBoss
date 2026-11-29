import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'cloud scan mode is sent on creation and can be enabled and disabled in scan settings',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(`${settings} && window.testStore.getState().config.video_page_size`)
    await evaluate(`{
      window.cloudDirectories = [{ id: 1, path: '/videos', enabled: true, cloud_scan_mode: false }];
      window.cloudRequests = [];
      const originalFetch = window.fetch;
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname;
        const payload = init.body ? JSON.parse(init.body) : null;
        if (path === '/tools') return Response.json({ ffmpeg: { installed: true } });
        if (path === '/directories' && init.method === 'POST') {
          window.cloudRequests.push(payload);
          const dir = { ...payload, id: 2, enabled: true };
          window.cloudDirectories.push(dir);
          return Response.json(dir);
        }
        if (path === '/directories/1' && init.method === 'PATCH') {
          window.cloudRequests.push(payload);
          Object.assign(window.cloudDirectories[0], payload);
          return Response.json(window.cloudDirectories[0]);
        }
        if (path === '/directories') return Response.json(window.cloudDirectories);
        return originalFetch(input, init);
      };
      window.testStore.setState(s => ({ config: { ...s.config, runtime_os: 'linux' } }));
      ${settings}.click();
    }`)
    const modal = `document.querySelector('[aria-labelledby="global-settings-title"]')`
    const button = (label) =>
      `[...${modal}.querySelectorAll('button')].find(b => b.textContent === '${label}')`
    await waitFor(button('Add Directory'))
    await evaluate(`${button('Add Directory')}.click()`)
    const addSwitch = `document.querySelector('#directory-add-cloud-scan')`
    await waitFor(addSwitch)
    assert.equal(await evaluate(`${addSwitch}.checked`), false)
    await evaluate(`{
      const input = document.querySelector('#dir-path-input');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, '/cloud');
      input.dispatchEvent(new Event('input', { bubbles: true }));
      document.querySelector('label[for="directory-add-cloud-scan"]').click();
    }`)
    await waitFor(`${addSwitch}.checked`)
    await evaluate(`${button('Save')}.click()`)
    await waitFor('window.cloudRequests.length === 1')
    assert.deepEqual(await evaluate('window.cloudRequests[0]'), {
      path: '/cloud',
      cloud_scan_mode: true,
    })
    const edit = `document.querySelector('button[aria-label="Edit scan settings"]')`
    const scanModal = `document.querySelector('[aria-labelledby="directory-scan-settings-title"]')`
    const scanSwitch = `document.querySelector('#directory-cloud-scan')`
    for (const expected of [true, false]) {
      await evaluate(`${edit}.click()`)
      await waitFor(scanSwitch)
      assert.equal(await evaluate(`${scanSwitch}.checked`), !expected)
      await evaluate(`${scanSwitch}.focus()`)
      await command('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: ' ',
        code: 'Space',
        windowsVirtualKeyCode: 32,
      })
      await command('Input.dispatchKeyEvent', {
        type: 'keyUp',
        key: ' ',
        code: 'Space',
        windowsVirtualKeyCode: 32,
      })
      await waitFor(`${scanSwitch}.checked === ${expected}`)
      await evaluate(`${scanModal}.querySelector('button[type="submit"]').click()`)
      await waitFor(`!${scanModal}`)
      assert.equal(await evaluate('window.cloudRequests.at(-1).cloud_scan_mode'), expected)
    }
  }
)
