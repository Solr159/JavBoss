import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

async function addReference(evaluate, group, siteID) {
  await evaluate(`(() => {
    const select = document.querySelector('[data-link-group="${group}"] select');
    Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(select, ${JSON.stringify(siteID)});
    select.dispatchEvent(new Event('change', { bubbles: true }));
  })()`)
  await evaluate(
    `[...document.querySelectorAll('[data-link-group="${group}"] button')].find(button => button.textContent === 'Add').click()`
  )
}

test(
  'one-row catalog edits are shared by independent category references, persist and delete cleanly',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/externalLinkSettings.html` })
    await waitFor(`document.querySelector('input[name="mirror-javbus"]')`)
    const click = (label) =>
      evaluate(
        `[...document.querySelectorAll('form button')].find(button => button.textContent === ${JSON.stringify(label)}).click()`
      )
    const fill = (selector, value) =>
      evaluate(`(() => {
    const input = document.querySelector(${JSON.stringify(selector)});
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, ${JSON.stringify(value)});
    input.dispatchEvent(new Event('input', { bubbles: true }));
  })()`)
    const cardLink = (category, name) =>
      `[...document.querySelectorAll('[data-category="${category}"] a')].find(a => a.getAttribute('aria-label') === 'Open in ${name}')`
    assert.equal(await evaluate(`document.querySelectorAll('tbody tr').length`), 6)
    assert.equal(await evaluate(`document.querySelectorAll('[name="mirror-javbus"]').length`), 1)
    assert.equal(await evaluate(`document.querySelectorAll('[data-link-group]').length`), 2)
    await fill('[name="mirror-javbus"]', 'http://mirror.example:8080')
    await click('Add site')
    await fill('[name^="name-site-"]', 'My site')
    await fill('[name^="template-site-"]', 'https://custom.example/{code}?q={code}')
    await evaluate(`(() => {
    const bytes = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l1sAAAAASUVORK5CYII='), c => c.charCodeAt(0));
    const transfer = new DataTransfer();
    transfer.items.add(new File([bytes], 'icon.png', {type:'image/png'}));
    const input = document.querySelector('input[type="file"]');
    input.files = transfer.files;
    input.dispatchEvent(new Event('change', {bubbles:true}));
  })()`)
    await waitFor(
      `document.querySelector('img[alt="Icon preview"]').src.startsWith('data:image/png;')`
    )
    const customID = await evaluate(`document.querySelector('tbody tr:last-child').dataset.siteId`)
    for (const group of ['censored', 'uncensored']) {
      assert.equal(
        await evaluate(
          `Boolean(document.querySelector('[data-link-group="${group}"] [data-reference-id="${customID}"]'))`
        ),
        false
      )
      await addReference(evaluate, group, customID)
    }
    assert.equal(
      await evaluate(`${cardLink('censored', 'JavBus')}.href`),
      'https://www.javbus.com/ABC-123'
    )
    await click('Save settings')
    await waitFor(`document.querySelector('p[role="status"]')`)
    for (const group of ['censored', 'uncensored']) {
      assert.equal(
        await evaluate(`${cardLink(group, 'JavBus')}.href`),
        'http://mirror.example:8080/ABC-123'
      )
      assert.equal(
        await evaluate(`${cardLink(group, 'My site')}.href`),
        'https://custom.example/ABC-123?q=ABC-123'
      )
      assert.match(
        await evaluate(`${cardLink(group, 'My site')}.querySelector('img').src`),
        /^data:image\/png;base64,/
      )
    }
    await reloadPage()
    await waitFor(`document.querySelector('input[type="file"]')`)
    assert.equal(
      await evaluate(`document.querySelector('[name="mirror-javbus"]').value`),
      'http://mirror.example:8080'
    )
    assert.equal(
      await evaluate(
        `Boolean(document.querySelector('[data-link-group="uncensored"] [data-reference-id="${customID}"]'))`
      ),
      true
    )

    // Keep every website on a single row, including icon upload and deletion.
    assert.equal(
      await evaluate(`(() => {
    const row = document.querySelector('tbody tr:last-child');
    const cells = [...row.children].map(cell => cell.getBoundingClientRect());
    return cells.every(cell => cell.top === cells[0].top && cell.height === cells[0].height);
  })()`),
      true
    )
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 844,
      deviceScaleFactor: 1,
      mobile: false,
    })
    assert.equal(
      await evaluate(`(() => {
    const region = document.querySelector('[role="region"]');
    return region.scrollWidth > region.clientWidth && document.documentElement.scrollWidth <= innerWidth;
  })()`),
      true
    )

    // Removing a reference does not delete the shared site or affect the other category.
    await evaluate(
      `document.querySelector('button[aria-label="Remove My site from Uncensored"]').click()`
    )
    await click('Save settings')
    await waitFor(`document.querySelector('p[role="status"]')`)
    assert.equal(await evaluate(`Boolean(${cardLink('uncensored', 'My site')})`), false)
    assert.equal(await evaluate(`Boolean(${cardLink('censored', 'My site')})`), true)
    assert.equal(await evaluate(`document.querySelectorAll('tbody tr').length`), 7)

    await fill('[name="mirror-javbus"]', 'https://invalid.example/path')
    await click('Save settings')
    await waitFor(`document.querySelector('[role="alert"]')`)
    assert.equal(await evaluate('window.configRequests.length'), 1)
    await fill('[name="mirror-javbus"]', 'https://changed.example')
    await evaluate('window.failSave = true')
    await click('Save settings')
    await waitFor(`document.querySelector('[role="alert"]')?.textContent === 'Save failed'`)
    assert.equal(
      await evaluate(`${cardLink('censored', 'JavBus')}.href`),
      'http://mirror.example:8080/ABC-123'
    )
    assert.equal(
      await evaluate(`document.querySelector('[name="mirror-javbus"]').value`),
      'https://changed.example'
    )
    await evaluate('window.failSave = false')
    await click('Discard changes')
    await addReference(evaluate, 'uncensored', customID)
    await evaluate(`document.querySelector('button[aria-label="Delete My site"]').click()`)
    assert.equal(
      await evaluate(
        `document.querySelectorAll('[data-link-group] [data-reference-id="${customID}"]').length`
      ),
      0
    )
    await click('Save settings')
    await waitFor(`document.querySelector('p[role="status"]')`)
    assert.equal(await evaluate(`Boolean(${cardLink('censored', 'My site')})`), false)
    assert.equal(await evaluate(`Boolean(${cardLink('uncensored', 'My site')})`), false)

    while (
      await evaluate(
        `Boolean(document.querySelector('[data-link-group="uncensored"] button[aria-label^="Remove "]'))`
      )
    ) {
      await evaluate(
        `document.querySelector('[data-link-group="uncensored"] button[aria-label^="Remove "]').click()`
      )
    }
    await click('Save settings')
    await waitFor(`document.querySelector('p[role="status"]')`)
    assert.equal(
      await evaluate(
        `document.querySelectorAll('[data-category="uncensored"] a[target="_blank"]').length`
      ),
      0
    )
    await click('Restore all defaults')
    await click('Save settings')
    await waitFor(`document.querySelector('p[role="status"]')`)
    assert.equal(
      await evaluate(`${cardLink('uncensored', 'JavBus')}.href`),
      'https://www.javbus.com/ABC-123'
    )
  }
)

test(
  'vertical categories support native mouse dragging, cancellation, keyboard moves and persisted independent order',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 1400,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/externalLinkSettings.html` })
    await waitFor(`document.querySelector('[data-link-group="censored"]')`)
    const order = (group) =>
      evaluate(
        `[...document.querySelectorAll('[data-link-group="${group}"] li')].map(li => li.dataset.referenceId)`
      )
    await command('Input.setInterceptDrags', { enabled: true })
    await evaluate(`document.addEventListener('dragenter', event => {
      const group = event.target.closest('[data-link-group]');
      if (group) window.dragEntryFeedback = {
        group: group.dataset.linkGroup,
        accepted: event.defaultPrevented,
        effect: event.dataTransfer.dropEffect,
      };
    })`)
    const drag = async (group, siteID, targetGroup, targetID, after = false, cancel = false) => {
      const points = await evaluate(`(() => {
      const handle = document.querySelector('[data-link-group="${group}"] [data-reference-id="${siteID}"] button[draggable]');
      handle.scrollIntoView({block:'nearest'});
      const source = handle.getBoundingClientRect();
      const target = document.querySelector('[data-link-group="${targetGroup}"] [data-reference-id="${targetID}"]').getBoundingClientRect();
      return {from:{x:source.left + source.width / 2,y:source.top + source.height / 2},to:{x:target.left + target.width / 2,y:target.top + target.height * ${after ? 0.8 : 0.2}}};
    })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...points.from })
      await command('Input.dispatchMouseEvent', {
        type: 'mousePressed',
        ...points.from,
        button: 'left',
        buttons: 1,
        clickCount: 1,
      })
      for (const distance of [5, 15]) {
        await command('Input.dispatchMouseEvent', {
          type: 'mouseMoved',
          x: points.from.x + 2,
          y: points.from.y + distance,
          button: 'left',
          buttons: 1,
        })
      }
      await waitFor(
        `document.querySelector('[data-link-group="${group}"] [data-reference-id="${siteID}"]').classList.contains('opacity-40')`
      )
      const data = { items: [{ mimeType: 'text/plain', data: siteID }], dragOperationsMask: 16 }
      await evaluate('window.dragEntryFeedback = null')
      await command('Input.dispatchDragEvent', { type: 'dragEnter', ...points.to, data })
      const entry = await evaluate('window.dragEntryFeedback')
      assert.equal(entry?.group, targetGroup)
      assert.equal(entry.accepted, group === targetGroup)
      if (group === targetGroup) assert.equal(entry.effect, 'move')
      await command('Input.dispatchDragEvent', { type: 'dragOver', ...points.to, data })
      if (cancel) {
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
        await command('Input.dispatchDragEvent', { type: 'dragCancel', ...points.to, data })
      } else {
        await command('Input.dispatchDragEvent', { type: 'drop', ...points.to, data })
      }
      await command('Input.dispatchMouseEvent', {
        type: 'mouseReleased',
        ...points.to,
        button: 'left',
        buttons: 0,
        clickCount: 1,
      })
    }
    const save = async () => {
      await evaluate(`document.querySelector('button[type="submit"]').click()`)
      await waitFor(`document.querySelector('p[role="status"]')`)
    }
    await drag('censored', 'javdb', 'censored', 'javlibrary')
    await waitFor(
      `document.querySelector('[data-link-group="censored"] li').dataset.referenceId === 'javdb'`
    )
    assert.deepEqual(await order('censored'), [
      'javdb',
      'javlibrary',
      'javbus',
      'javmenu',
      'missav',
    ])
    await drag('censored', 'javdb', 'censored', 'missav', true, true)
    assert.deepEqual(await order('censored'), [
      'javdb',
      'javlibrary',
      'javbus',
      'javmenu',
      'missav',
    ])
    await drag('censored', 'javdb', 'uncensored', 'avsox', true)
    assert.deepEqual(await order('censored'), [
      'javdb',
      'javlibrary',
      'javbus',
      'javmenu',
      'missav',
    ])
    assert.deepEqual(await order('uncensored'), ['javbus', 'javdb', 'avsox'])
    await drag('uncensored', 'javbus', 'uncensored', 'avsox', true)
    await waitFor(
      `document.querySelector('[data-link-group="uncensored"] li:last-child').dataset.referenceId === 'javbus'`
    )
    assert.deepEqual(await order('uncensored'), ['javdb', 'avsox', 'javbus'])
    await evaluate(
      `document.querySelector('button[aria-label="Uncensored: reorder AVSOX"]').focus()`
    )
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'ArrowUp',
      code: 'ArrowUp',
      windowsVirtualKeyCode: 38,
      modifiers: 1,
    })
    await command('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: 'ArrowUp',
      code: 'ArrowUp',
      windowsVirtualKeyCode: 38,
      modifiers: 1,
    })
    assert.deepEqual(await order('uncensored'), ['avsox', 'javdb', 'javbus'])
    assert.equal(
      await evaluate(`document.activeElement.getAttribute('aria-label')`),
      'Uncensored: reorder AVSOX'
    )
    await save()
    await reloadPage()
    await waitFor(`document.querySelector('[data-link-group="censored"]')`)
    assert.deepEqual(await order('censored'), [
      'javdb',
      'javlibrary',
      'javbus',
      'javmenu',
      'missav',
    ])
    assert.deepEqual(await order('uncensored'), ['avsox', 'javdb', 'javbus'])
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[data-category="uncensored"] a[target="_blank"]')].map(a => a.getAttribute('aria-label'))`
      ),
      ['Open in AVSOX', 'Open in JavDB', 'Open in JavBus']
    )
    await evaluate(
      `document.querySelector('button[aria-label="Remove JavBus from Other titles"]').click()`
    )
    await addReference(evaluate, 'censored', 'javbus')
    assert.deepEqual(await order('censored'), [
      'javdb',
      'javlibrary',
      'javmenu',
      'missav',
      'javbus',
    ])
    await evaluate(
      `document.querySelector('button[aria-label="Restore Other titles default references"]').click()`
    )
    assert.deepEqual(await order('censored'), [
      'javlibrary',
      'javbus',
      'javdb',
      'javmenu',
      'missav',
    ])
    assert.deepEqual(await order('uncensored'), ['avsox', 'javdb', 'javbus'])
    for (const width of [1280, 390]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 844,
        deviceScaleFactor: 1,
        mobile: false,
      })
      assert.equal(
        await evaluate(`(() => {
      const vertical = [...document.querySelectorAll('[data-link-group]')].every(group => {
        const rects = [...group.querySelectorAll('li')].map(li => li.getBoundingClientRect());
        return rects.every((rect,index) => index === 0 || rect.top >= rects[index - 1].bottom);
      });
      return vertical && document.documentElement.scrollWidth <= innerWidth;
    })()`),
        true
      )
    }
  }
)
