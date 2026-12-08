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
  'JavDB card links assist ordinary clicks using the configured URL and preserve modified clicks',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      plugins: [
        {
          name: 'record-javdb-assist',
          transform(code, id) {
            if (!id.endsWith('/src/utils/javdb.js')) return
            return `export function openJavDBWithAssist(...args) {
            (window.extensionOpenRequests ||= []).push(args);
            return true;
          }`
          },
        },
      ],
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/externalLinkSettings.html` })
    await waitFor(
      `document.querySelector('[data-category="censored"] a[aria-label="Open in JavDB"]')`
    )
    await evaluate(`window.extensionOpenRequests = []; window.scriptOpenRequests = [];
      window.open = (...args) => window.scriptOpenRequests.push(args);`)
    for (const mirror of ['', 'https://mirror.example:8443']) {
      await evaluate(`(async () => {
        const {defaultExternalLinks} = await import('/src/features/jav/externalLinks.js');
        const config = defaultExternalLinks();
        config.sites.find(site => site.id === 'javdb').mirror = ${JSON.stringify(mirror)};
        window.testStore.setState({config: {jav_external_links: JSON.stringify(config)}});
      })()`)
      const expected = `${mirror || 'https://javdb.com'}/search?q=ABC-123&f=all`
      for (const category of ['censored', 'uncensored']) {
        const selector = `[data-category="${category}"] a[aria-label="Open in JavDB"]`
        await waitFor(`document.querySelector('${selector}').href === ${JSON.stringify(expected)}`)
        const results = await evaluate(`(() => {
          const link = document.querySelector('${selector}');
          const href = link.getAttribute('href');
          // Exercise React handlers without opening external network tabs.
          link.removeAttribute('href');
          const allowed = [{}, {ctrlKey: true}, {metaKey: true}, {shiftKey: true}, {button: 1}].map(options => {
            const event = new MouseEvent(options.button ? 'auxclick' : 'click', {
              bubbles: true, cancelable: true, button: 0, ...options,
            });
            return link.dispatchEvent(event);
          });
          link.setAttribute('href', href);
          return {allowed, target: link.target};
        })()`)
        assert.deepEqual(results.allowed, [false, true, true, true, true])
        assert.deepEqual(await evaluate('window.extensionOpenRequests.at(-1)'), [
          expected,
          { target: 'movie', code: 'ABC-123' },
          { useAppURL: true },
        ])
        assert.equal(results.target, '_blank')
      }
    }
    assert.equal(await evaluate('window.extensionOpenRequests.length'), 4)
    assert.deepEqual(await evaluate('window.scriptOpenRequests'), [])
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/externalLinkSettings.html?detail`,
    })
    const detailLink = `document.querySelector('[aria-label="External links"] a[href*="javdb.com"]')`
    await waitFor(detailLink)
    await evaluate(`${detailLink}.click()`)
    assert.deepEqual(await evaluate('window.extensionOpenRequests'), [
      [
        'https://javdb.com/search?q=ABC-123&f=all',
        { target: 'movie', code: 'ABC-123' },
        { useAppURL: true },
      ],
    ])
  }
)

test(
  'SVG icons upload, render as images and persist while malformed and oversized files are rejected',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/externalLinkSettings.html` })
    await waitFor(`document.querySelector('form')`)
    await evaluate(
      `[...document.querySelectorAll('button')].find(button => button.textContent === 'Add site').click()`
    )
    await waitFor(`document.querySelector('input[type="file"]')`)
    assert.match(
      await evaluate(`document.querySelector('input[type="file"]').accept`),
      /image\/svg\+xml/
    )
    await evaluate(`(() => {
      for (const [selector, value] of [['[name^="name-site-"]', 'Vector site'], ['[name^="template-site-"]', 'https://vector.example/{code}']]) {
        const input = document.querySelector(selector);
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, value);
        input.dispatchEvent(new Event('input', {bubbles: true}));
      }
    })()`)
    const upload = (text, type = 'image/svg+xml') =>
      evaluate(`(() => {
      const transfer = new DataTransfer();
      transfer.items.add(new File([${JSON.stringify(text)}], 'icon.svg', {type: ${JSON.stringify(type)}}));
      const input = document.querySelector('input[type="file"]');
      input.files = transfer.files;
      input.dispatchEvent(new Event('change', {bubbles: true}));
    })()`)
    for (const invalid of [
      '<svg xmlns="http://www.w3.org/2000/svg"><path>',
      '<html/>',
      '<svg/>',
      '<svg xmlns="http://www.w3.org/2000/svg"/>'.padEnd(256 * 1024 + 1, ' '),
    ]) {
      await upload(invalid)
      await waitFor(`document.querySelector('p[role="alert"]')`)
      assert.equal(await evaluate('window.configRequests.length'), 0)
    }
    const svgContent =
      '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24"><title>图标</title><script>window.svgIconScriptRan = true</script><circle cx="12" cy="12" r="10" fill="red"/></svg>'
    const svg = svgContent + ' '.repeat(256 * 1024 - Buffer.byteLength(svgContent))
    for (const type of ['image/svg+xml', '']) {
      await upload(svg, type)
      await waitFor(`(() => {
        const img = document.querySelector('img[alt="Icon preview"]');
        return !document.querySelector('p[role="alert"]') && img.src.startsWith('data:image/svg+xml;base64,') && img.complete && img.naturalWidth === 24;
      })()`)
    }
    const icon = await evaluate(`document.querySelector('img[alt="Icon preview"]').src`)
    assert.match(Buffer.from(icon.split(',')[1], 'base64').toString('utf8'), /图标/)
    const customID = await evaluate(`document.querySelector('tbody tr:last-child').dataset.siteId`)
    await addReference(evaluate, 'censored', customID)
    await evaluate(`document.querySelector('button[type="submit"]').click()`)
    await waitFor(`document.querySelector('p[role="status"]')`)
    assert.equal(
      await evaluate(`window.configRequests[0].jav_external_links.sites.at(-1).icon`),
      icon
    )
    await reloadPage()
    await waitFor(`document.querySelector('img[alt="Icon preview"]')?.complete`)
    assert.equal(await evaluate(`document.querySelector('img[alt="Icon preview"]').src`), icon)
    await waitFor(`(() => {
      const img = document.querySelector('[data-category="censored"] a[aria-label="Open in Vector site"] img');
      return img?.complete && img.naturalWidth === 24;
    })()`)
    assert.equal(await evaluate('Boolean(window.svgIconScriptRan)'), false)
  }
)

test(
  'JAV card settings opens a separate external links dialog and preserves the display draft',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setFocusEmulationEnabled', { enabled: true })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/externalLinkSettings.html?display`,
    })
    const trigger = 'button[aria-label="Configure external links"]'
    const dialog = '[role="dialog"][aria-label="External links"]'
    await waitFor(`document.querySelector('${trigger}')`)
    assert.equal(
      await evaluate(
        `document.querySelector('${trigger}').closest('section').textContent.includes('Card settings')`
      ),
      true
    )
    assert.equal(await evaluate(`document.querySelectorAll('[data-link-group]').length`), 0)
    assert.equal(
      await evaluate(
        `Boolean(document.querySelector('${trigger}').parentElement.previousElementSibling.querySelector('[role="radiogroup"][aria-label="Cover display mode"]'))`
      ),
      true
    )
    await evaluate(`(() => {
      document.querySelector('[role="radiogroup"][aria-label="Cover display mode"] input[value="landscape"]').click();
      const button = document.querySelector('${trigger}');
      button.focus();
      button.click();
    })()`)
    await waitFor(`document.querySelector('${dialog} [name="mirror-javbus"]')`)
    assert.equal(await evaluate(`document.querySelectorAll('[role="dialog"]').length`), 2)
    await evaluate(`(() => {
      const input = document.querySelector('${dialog} [name="mirror-javbus"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'https://mirror.example');
      input.dispatchEvent(new Event('input', {bubbles: true}));
    })()`)
    await evaluate(`document.querySelector('${dialog} button[type="submit"]').click()`)
    await waitFor(`document.querySelector('${dialog} p[role="status"]')`)
    assert.deepEqual(await evaluate('window.configRequests.map(Object.keys)'), [
      ['jav_external_links'],
    ])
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
    await waitFor(`!document.querySelector('${dialog}')`)
    assert.equal(await evaluate(`document.querySelectorAll('[role="dialog"]').length`), 1)
    assert.equal(
      await evaluate(`document.activeElement.matches('${trigger}')`),
      true,
      await evaluate('document.activeElement.outerHTML.slice(0, 500)')
    )
    assert.equal(
      await evaluate(
        `document.querySelector('[role="radiogroup"][aria-label="Cover display mode"] input:checked').value`
      ),
      'landscape'
    )
    await evaluate(`document.querySelector('${trigger}').click()`)
    await waitFor(`document.querySelector('${dialog} [name="mirror-javbus"]')`)
    assert.equal(
      await evaluate(`document.querySelector('${dialog} [name="mirror-javbus"]').value`),
      'https://mirror.example'
    )
    for (const width of [1280, 390]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 720,
        deviceScaleFactor: 1,
        mobile: false,
      })
      assert.equal(
        await evaluate(`(() => {
          const modal = document.querySelector('${dialog}');
          const rect = modal.getBoundingClientRect();
          return rect.left >= 0 && rect.right <= innerWidth && rect.top >= 0 && rect.bottom <= innerHeight;
        })()`),
        true
      )
      const scroll = await evaluate(`(() => {
        const modal = document.querySelector('${dialog}');
        const header = modal.querySelector('header');
        const footer = modal.querySelector('footer');
        const close = modal.querySelector('button[aria-label="Close external link settings"]');
        const fieldset = modal.querySelector('fieldset');
        const scroller = fieldset.parentElement;
        scroller.scrollTop = 0;
        const positions = () => [header, footer, close].map(node => {
          const rect = node.getBoundingClientRect();
          return [rect.top, rect.bottom];
        });
        const before = positions();
        const contentTop = fieldset.getBoundingClientRect().top;
        scroller.scrollTop = scroller.scrollHeight;
        const body = scroller.getBoundingClientRect();
        return {
          before, after: positions(),
          moved: fieldset.getBoundingClientRect().top < contentTop,
          contained: header.getBoundingClientRect().bottom <= body.top &&
            footer.getBoundingClientRect().top >= body.bottom,
        };
      })()`)
      assert.equal(scroll.moved, true)
      assert.equal(scroll.contained, true)
      assert.deepEqual(scroll.after, scroll.before)
    }
    await evaluate(
      `document.querySelector('button[aria-label="Close external link settings"]').click()`
    )
    await waitFor(`!document.querySelector('${dialog}')`)
    assert.equal(await evaluate(`document.querySelectorAll('[role="dialog"]').length`), 1)
  }
)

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
