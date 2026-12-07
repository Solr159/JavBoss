import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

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
    for (const group of ['censored', 'uncensored']) {
      const selector = `[data-link-group="${group}"] input[name*="site-"]`
      assert.equal(
        await evaluate(`document.querySelector('${selector}').checked`),
        false,
        'new sites must be explicitly referenced'
      )
      await evaluate(`document.querySelector('${selector}').click()`)
    }
    assert.equal(
      await evaluate(`${cardLink('censored', 'JavBus')}.href`),
      'https://www.javbus.com/ABC-123'
    )
    await click('Save settings')
    await waitFor(`document.querySelector('[role="status"]')`)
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
        `document.querySelector('[data-link-group="uncensored"] input[name*="site-"]').checked`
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
      `document.querySelector('[data-link-group="uncensored"] input[name*="site-"]').click()`
    )
    await click('Save settings')
    await waitFor(`document.querySelector('[role="status"]')`)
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
    await evaluate(
      `document.querySelector('[data-link-group="uncensored"] input[name*="site-"]').click()`
    )
    await evaluate(`document.querySelector('button[aria-label="Delete My site"]').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[data-link-group] input[name*="site-"]').length`),
      0
    )
    await click('Save settings')
    await waitFor(`document.querySelector('[role="status"]')`)
    assert.equal(await evaluate(`Boolean(${cardLink('censored', 'My site')})`), false)
    assert.equal(await evaluate(`Boolean(${cardLink('uncensored', 'My site')})`), false)

    await evaluate(
      `document.querySelectorAll('[data-link-group="uncensored"] input:checked').forEach(input => input.click())`
    )
    await click('Save settings')
    await waitFor(`document.querySelector('[role="status"]')`)
    assert.equal(
      await evaluate(
        `document.querySelectorAll('[data-category="uncensored"] a[target="_blank"]').length`
      ),
      0
    )
    await click('Restore all defaults')
    await click('Save settings')
    await waitFor(`document.querySelector('[role="status"]')`)
    assert.equal(
      await evaluate(`${cardLink('uncensored', 'JavBus')}.href`),
      'https://www.javbus.com/ABC-123'
    )
  }
)
