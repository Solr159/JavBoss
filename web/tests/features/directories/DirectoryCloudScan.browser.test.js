import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'directory creation confirms scan settings, preserves canceled input, and supports retry and editing',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(`${settings} && window.testStore.getState().config.video_page_size`)
    await evaluate(`{
      window.cloudDirectories = [{ id: 1, path: '/videos', enabled: true, cloud_scan_mode: false, auto_scan_enabled: true }];
      window.cloudRequests = [];
      const originalFetch = window.fetch;
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname;
        const payload = init.body ? JSON.parse(init.body) : null;
        if (path === '/tools') return Response.json({ ffmpeg: { installed: true } });
        if (path === '/directories/browse') {
          if (new URL(input, location.origin).searchParams.get('path') === '/cloud')
            return Response.json({ path: '/cloud', parent: '/', directories: [], roots: [] });
          return Response.json({ path: '/', parent: '', directories: [{name: 'cloud', path: '/cloud'}], partial: true });
        }
        if (path === '/directories' && init.method === 'POST') {
          window.cloudRequests.push(payload);
          if (window.failCloudCreate) return Response.json({ error: 'Create failed' }, { status: 400 });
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
    const pathInput = `document.querySelector('#dir-path-input')`
    const scanModal = `document.querySelector('[aria-labelledby="directory-scan-settings-title"]')`
    const scanSwitch = `document.querySelector('#directory-cloud-scan')`
    await waitFor(pathInput)
    assert.equal(
      await evaluate(`Boolean(document.querySelector('#directory-add-cloud-scan'))`),
      false
    )
    await evaluate(`${button('Choose directory')}.click()`)
    const warning = "document.body.innerText.includes('The list may be incomplete.')"
    const child = `[...document.querySelectorAll('li button')].find(b => b.textContent === 'cloud')`
    await waitFor(`${warning} && ${child}`)
    await evaluate(`${child}.click()`)
    await waitFor(`!${warning} && document.body.innerText.includes('No subdirectories.')`)
    const selectDirectory = `[...document.querySelectorAll('button')].find(b => b.textContent === 'Select this directory')`
    await waitFor(`${selectDirectory} && !${selectDirectory}.disabled`)
    await evaluate(`${selectDirectory}.click()`)
    await waitFor(scanModal)
    assert.equal(await evaluate(`Boolean(${selectDirectory})`), false)
    assert.equal(await evaluate(`document.querySelector('#directory-auto-scan').checked`), false)
    assert.equal(await evaluate(`${scanModal}.contains(document.activeElement)`), true)
    assert.equal(await evaluate('window.cloudRequests.length'), 0)
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    await command('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    await waitFor(`!${scanModal}`)
    assert.equal(await evaluate(`${pathInput}.value`), '/cloud')
    assert.equal(await evaluate('window.cloudRequests.length'), 0)
    await evaluate(`${button('Save')}.click()`)
    await waitFor(scanSwitch)
    assert.equal(await evaluate(`document.querySelector('#directory-auto-scan').checked`), false)
    await evaluate(`document.querySelector('#directory-auto-scan').click()`)
    await waitFor(`${scanModal}.querySelector('input[type="number"]')`)
    await evaluate(`{
      const interval = ${scanModal}.querySelector('input[type="number"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(interval, '30');
      interval.dispatchEvent(new Event('input', { bubbles: true }));
      document.querySelector('#directory-auto-scan').click();
      document.querySelector('label[for="directory-cloud-scan"]').click();
      window.failCloudCreate = true;
    }`)
    await waitFor(
      `${scanSwitch}.checked && !document.querySelector('#directory-auto-scan').checked`
    )
    assert.equal(await evaluate('window.cloudRequests.length'), 0)
    await evaluate(`${scanModal}.querySelector('button[type="submit"]').click()`)
    await waitFor(`${scanModal}.querySelector('[role="alert"]')`)
    assert.equal(await evaluate(`${pathInput}.value`), '/cloud')
    assert.equal(await evaluate(`${scanSwitch}.checked`), true)
    await evaluate(
      `window.failCloudCreate = false; ${scanModal}.querySelector('button[type="submit"]').click()`
    )
    await waitFor(`!${scanModal} && !${pathInput}`)
    assert.equal(await evaluate('window.cloudRequests.length'), 2)
    assert.deepEqual(await evaluate('window.cloudRequests.at(-1)'), {
      path: '/cloud',
      cloud_scan_mode: true,
      auto_scan_enabled: false,
      auto_scan_interval_minutes: 30,
    })
    const edit = `document.querySelector('button[aria-label="Edit scan settings"]')`
    for (const expected of [true, false]) {
      await evaluate(`${edit}.click()`)
      await waitFor(scanSwitch)
      assert.equal(await evaluate(`${scanSwitch}.checked`), !expected)
      assert.equal(await evaluate(`document.querySelector('#directory-auto-scan').checked`), true)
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
