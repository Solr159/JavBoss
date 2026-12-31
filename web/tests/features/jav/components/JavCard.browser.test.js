import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'high-saturation tags persist through display settings without changing actress colors',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor('document.querySelector(".jav-card")')
    await evaluate(`(async () => {
      const response = await fetch('/jav/items/1', {method: 'PUT', body: JSON.stringify({
        tags: [{id: 1, name: 'Scraped Tag', provider: 1}, {id: 2, name: 'Custom Tag', provider: 3}],
        idols: [{id: 1, name: 'Test Actress'}]
      })});
      window.testStore.getState().patchJavItem(await response.json());
      document.documentElement.classList.remove('dark');
    })()`)
    const tag = (name) =>
      `[...document.querySelectorAll('.jav-card a')].find(node => node.textContent === '${name}')`
    const colors = (name) => `(() => {
      const style = getComputedStyle(${tag(name)});
      return [style.backgroundColor, style.color];
    })()`
    await waitFor(tag('Custom Tag'))
    assert.deepEqual(await evaluate(colors('Scraped Tag')), [
      'rgb(249, 115, 22)',
      'rgb(255, 255, 255)',
    ])
    assert.deepEqual(await evaluate(colors('Custom Tag')), [
      'rgb(16, 185, 129)',
      'rgb(255, 255, 255)',
    ])
    const actressColors = await evaluate(colors('Test Actress'))
    const toggle = `document.querySelector('[role="switch"][aria-label="Use high-saturation tags in light mode"]')`
    const openSettings = async () => {
      await evaluate(`document.querySelector('button[aria-label="Display"]').click()`)
      await waitFor(toggle)
    }
    const save = async () => {
      await evaluate(
        `[...document.querySelectorAll('[role="dialog"] button')].find(node => node.textContent === 'Save').click()`
      )
      await waitFor(`!${toggle}`)
    }
    for (const enabled of [false, true]) {
      await openSettings()
      assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), String(!enabled))
      if (enabled) {
        await evaluate(
          `[...document.querySelectorAll('[role="dialog"] button')].find(node => node.textContent === 'Restore defaults').click()`
        )
        assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), 'true')
      } else {
        await evaluate(`${toggle}.click()`)
      }
      await save()
      await waitFor(`window.testStore.getState().config.jav_high_saturation_tags === ${enabled}`)
      const expected = enabled
        ? {
            'Scraped Tag': ['rgb(249, 115, 22)', 'rgb(255, 255, 255)'],
            'Custom Tag': ['rgb(16, 185, 129)', 'rgb(255, 255, 255)'],
          }
        : {
            'Scraped Tag': ['rgb(254, 215, 170)', 'rgb(194, 65, 12)'],
            'Custom Tag': ['rgb(167, 243, 208)', 'rgb(4, 120, 87)'],
          }
      for (const [name, value] of Object.entries(expected)) {
        await waitFor(`JSON.stringify(${colors(name)}) === '${JSON.stringify(value)}'`)
      }
      assert.deepEqual(await evaluate(colors('Test Actress')), actressColors)
      assert.equal(
        await evaluate(
          `fetch('/config').then(response => response.json()).then(config => config.jav_high_saturation_tags)`
        ),
        enabled
      )
      await openSettings()
      assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), String(enabled))
      await evaluate(`${toggle}.click()`)
      await evaluate(`document.querySelector('[aria-label="Close settings"]').click()`)
      await waitFor(`!${toggle}`)
      assert.equal(
        await evaluate('window.testStore.getState().config.jav_high_saturation_tags'),
        enabled
      )
    }
  }
)

test(
  'portrait cards ignore full rating display and keep selection clickable',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const card = `document.querySelector('.jav-card')`
    const checkbox = `document.querySelector('.jav-card [role="checkbox"]')`
    const rating = `document.querySelector('.jav-card [aria-label="Favorite rating"]')`
    await waitFor(checkbox)
    await evaluate(`window.testStore.setState(state => ({
      config: {...state.config, jav_card_portrait: true, jav_favorite_rating_show_full: true},
      javItems: state.javItems.map(item => ({...item, favorite_rating: 5}))
    }))`)
    await waitFor(`${rating}.textContent.includes('5.0')`)
    await waitFor(`${rating}.firstElementChild.getBoundingClientRect().width === 18`)
    for (const width of [204, 176, 260]) {
      await evaluate(`${card}.style.width = '${width}px'`)
      await evaluate(`${card}.scrollIntoView({block: 'center'})`)
      const controls = await evaluate(`(() => {
          const card = ${card};
          const checkbox = ${checkbox};
          const rect = checkbox.getBoundingClientRect();
          const x = rect.left + rect.width / 2, y = rect.top + rect.height / 2;
          const boxes = [checkbox, ${rating}, card.querySelector('[aria-label="Edit JAV"]'), card.querySelector('[aria-label="Edit custom tags"]'), card.querySelector('[aria-label="Add to JAV favorite groups"]')].map(el => el.getBoundingClientRect());
          return {x, y, hit: checkbox.contains(document.elementFromPoint(x, y)), overlap: boxes.some((a, i) => boxes.slice(i + 1).some(b => a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top))};
        })()`)
      assert.equal(controls.overlap, false, `width=${width}`)
      assert.equal(controls.hit, true, `selection hit target at width=${width}`)
      const before = await evaluate(`${checkbox}.getAttribute('aria-checked')`)
      await command('Input.dispatchMouseEvent', {
        type: 'mousePressed',
        x: controls.x,
        y: controls.y,
        button: 'left',
        clickCount: 1,
      })
      await command('Input.dispatchMouseEvent', {
        type: 'mouseReleased',
        x: controls.x,
        y: controls.y,
        button: 'left',
        clickCount: 1,
      })
      await waitFor(`${checkbox}.getAttribute('aria-checked') !== '${before}'`)
      assert.equal(await evaluate(`Boolean(document.querySelector('[role="dialog"]'))`), false)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1200, y: 850 })
    }
    assert.equal(
      await evaluate(`(() => {
      const top = document.querySelector('.jav-card .card-hover-scope').getBoundingClientRect().top;
      return ['Edit JAV', 'Edit custom tags', 'Add to JAV favorite groups'].every(label =>
        Math.abs(document.querySelector('.jav-card [aria-label="' + label + '"]').getBoundingClientRect().top - top - 8) < 1);
    })()`),
      true
    )
    const ratingPoint = await evaluate(
      `(() => { const r = ${rating}.firstElementChild.getBoundingClientRect(); return {x:r.left+r.width/2, y:r.top+r.height/2} })()`
    )
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...ratingPoint })
    await waitFor(`document.querySelector('.jav-card-rating-editing')`)
    assert.equal(
      await evaluate(
        `[...document.querySelectorAll('.jav-card-rating-editing .jav-card-cover-action')].every(el => getComputedStyle(el).visibility === 'hidden' && getComputedStyle(el).pointerEvents === 'none')`
      ),
      true
    )
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1200, y: 850 })
    await waitFor(`!document.querySelector('.jav-card-rating-editing')`)
    assert.equal(
      await evaluate(
        `getComputedStyle(document.querySelector('.jav-card [aria-label="Edit JAV"]')).visibility`
      ),
      'visible'
    )
    await evaluate(`${rating}.querySelector('input').focus()`)
    await waitFor(`document.querySelector('.jav-card-rating-editing')`)
    await evaluate(`document.activeElement.blur()`)
    await waitFor(`!document.querySelector('.jav-card-rating-editing')`)
    await evaluate(`document.querySelector('button[aria-label="Display"]').click()`)
    const cardMode = `document.querySelector('[role="radiogroup"][aria-label="Card display mode"] input:checked')`
    const fullRating = `document.querySelector('[role="switch"][aria-label="Show full favorite-rating hearts"]')`
    await waitFor(cardMode)
    assert.equal(await evaluate(`Boolean(${fullRating})`), false)
    await evaluate(
      `${cardMode}.closest('[role="radiogroup"]').querySelector('input[value="landscape"]').click()`
    )
    await waitFor(fullRating)
    assert.equal(await evaluate(`${fullRating}.getAttribute('aria-checked')`), 'true')
    await evaluate(`document.querySelector('[aria-label="Close settings"]').click()`)
    await waitFor(`!${cardMode}`)
    await evaluate(`document.querySelector('button[aria-label="Display"]').click()`)
    await waitFor(cardMode)
    await waitFor(`!${cardMode}.matches(':disabled') && ${cardMode}.value === 'portrait'`)
    await evaluate(`document.querySelector('[aria-label="Close settings"]').click()`)
    await waitFor(`!${cardMode}`)
    await evaluate(
      `window.testStore.setState(state => ({config: {...state.config, jav_card_portrait: false}}))`
    )
    await waitFor(`${rating}.firstElementChild.getBoundingClientRect().width === 105`)
  }
)

test(
  'studio visibility persists independently of series in both card orientations',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor('document.querySelector(".jav-card")')
    await evaluate(
      `(async () => {
        const response = await fetch('/jav/items/1', {method: 'PUT', body: JSON.stringify({studio: {id: 1, name: 'Test Studio'}, series: {id: 1, name: 'Test Series'}})});
        window.testStore.getState().patchJavItem(await response.json());
      })()`
    )
    const studio = `document.querySelector('.jav-card a[title="Test Studio"]')`
    const series = `document.querySelector('.jav-card a[title="Test Series"]')`
    const toggle = `document.querySelector('[role="switch"][aria-label="Show studio"]')`
    const openSettings = async () => {
      await evaluate(`document.querySelector('button[aria-label="Display"]').click()`)
      await waitFor(toggle)
    }
    const click = async (label) => {
      await evaluate(
        `[...document.querySelectorAll('[role="dialog"] button')].find(button => button.textContent === '${label}').click()`
      )
    }
    await waitFor(`${studio} && ${series}`)
    for (const portrait of [false, true]) {
      await evaluate(
        `window.testStore.setState(state => ({config: {...state.config, jav_card_portrait: ${portrait}}}))`
      )
      await openSettings()
      assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), 'true')
      await evaluate(`${toggle}.click()`)
      await click('Save')
      await waitFor(`!${toggle} && !${studio}`)
      assert.ok(await evaluate(`Boolean(${series})`))
      assert.equal(await evaluate('window.testStore.getState().config.jav_hide_studio'), true)
      await openSettings()
      assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), 'false')
      await click('Restore defaults')
      await evaluate(`document.querySelector('[aria-label="Close settings"]').click()`)
      await waitFor(`!${toggle}`)
      await openSettings()
      await waitFor(`!${toggle}.matches(':disabled')`)
      assert.equal(await evaluate(`${toggle}.getAttribute('aria-checked')`), 'false')
      assert.equal(await evaluate(`Boolean(${studio})`), false)
      await click('Restore defaults')
      await click('Save')
      await waitFor(`!${toggle} && ${studio}`)
      assert.equal(await evaluate('window.testStore.getState().config.jav_hide_studio'), false)
    }
    await evaluate(
      `window.testStore.setState(state => ({config: {...state.config, jav_card_portrait: true}}))`
    )
    await waitFor(series)
    await evaluate(`${series}.parentElement.parentElement.dataset.testMetadataRow = 'true'`)
    await evaluate(
      `window.testStore.setState(state => ({config: {...state.config, jav_hide_studio: true, jav_hide_series: true}}))`
    )
    await waitFor(`!${studio} && !${series}`)
    assert.equal(
      await evaluate(`Boolean(document.querySelector('[data-test-metadata-row]'))`),
      false
    )
  }
)

test(
  'JAV portrait cards crop the right side and persist the display setting',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-portrait-test',
      plugins: [
        {
          name: 'portrait-cover-fixture',
          configureServer(server) {
            server.middlewares.use('/jav/ABC-001/cover', (_request, response) => {
              response.setHeader('Content-Type', 'image/svg+xml')
              response.end(
                '<svg xmlns="http://www.w3.org/2000/svg" width="800" height="538"><path fill="red" d="M0 0h424v538H0z"/><path fill="blue" d="M424 0h376v538H424z"/></svg>'
              )
            })
          },
        },
      ],
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const frame = `document.querySelector('.jav-card .card-hover-scope')`
    const img = `document.querySelector('.jav-card .card-hover-scope img')`
    const cardMode = `document.querySelector('[role="radiogroup"][aria-label="Card display mode"] input:checked')`
    await waitFor(frame)
    await waitFor(`${img}?.naturalWidth === 800`)
    assert.equal(await evaluate(`getComputedStyle(${img}).objectFit`), 'cover')
    // An explicitly saved landscape preference still takes precedence over the default.
    await evaluate(
      `window.testStore.setState(state => ({config: {...state.config, jav_card_portrait: false}}))`
    )
    await waitFor(`${img} && getComputedStyle(${img}).objectFit === 'contain'`)
    const landscapeWidth = await evaluate(`${frame}.getBoundingClientRect().width`)
    assert.equal(await evaluate(`getComputedStyle(${img}).objectFit`), 'contain')
    const cropButton = `document.querySelector('.jav-card button[aria-label="Adjust cover"]')`
    assert.equal(await evaluate(`Boolean(${cropButton})`), false)
    const openSettings = async () => {
      await evaluate(`document.querySelector('button[aria-label="Display"]').click()`)
      await waitFor(cardMode)
    }
    const clickDialogButton = async (text) => {
      await evaluate(
        `[...document.querySelectorAll('[role="dialog"] button')].find(button => button.textContent === '${text}').click()`
      )
    }
    await openSettings()
    assert.equal(await evaluate(`${cardMode}.value`), 'landscape')
    await evaluate(
      `${cardMode}.closest('[role="radiogroup"]').querySelector('input[value="portrait"]').click()`
    )
    await clickDialogButton('Save')
    await waitFor(`!${cardMode} && ${img} && getComputedStyle(${img}).objectFit === 'cover'`)
    assert.equal(await evaluate('window.testStore.getState().config.jav_card_portrait'), true)
    assert.equal(await evaluate(`getComputedStyle(${img}).objectPosition`), '100% 50%')
    const dimensions = await evaluate(`(() => {
      const rect = ${frame}.getBoundingClientRect();
      return {width: rect.width, height: rect.height};
    })()`)
    assert.ok(dimensions.width < landscapeWidth)
    assert.ok(Math.abs(dimensions.width / dimensions.height - 376 / 538) < 0.001)
    // The crop editor belongs immediately to the left of the full-cover preview.
    assert.equal(
      await evaluate(`${cropButton}.nextElementSibling.getAttribute('aria-label')`),
      'View cover'
    )
    const cropDialog = `document.querySelector('[role="dialog"][aria-label="Adjust cover"]')`
    const slider = `${cropDialog}.querySelector('input[type="range"]')`
    const openCrop = async () => {
      await evaluate(`${cropButton}.click()`)
      await waitFor(`${slider} && !${slider}.disabled`)
    }
    const setCrop = async (value) => {
      await evaluate(
        `Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(${slider}, '${value}'); ${slider}.dispatchEvent(new Event('input', {bubbles: true}))`
      )
      await waitFor(`${slider}.value === '${value}'`)
    }
    await openCrop()
    assert.equal(await evaluate(`${slider}.value`), '1')
    await setCrop(0)
    await clickDialogButton('Cancel')
    await waitFor(`!${cropDialog}`)
    assert.equal(await evaluate(`getComputedStyle(${img}).objectPosition`), '100% 50%')
    await openCrop()
    assert.equal(await evaluate(`${slider}.value`), '1')
    // Pointer movement can place the crop at the left edge.
    const point = await evaluate(`(() => {
      const rect = ${cropDialog}.querySelector('img').getBoundingClientRect();
      return {x: rect.left + 2, y: rect.top + rect.height / 2};
    })()`)
    await command('Input.dispatchMouseEvent', {
      type: 'mousePressed',
      ...point,
      button: 'left',
      clickCount: 1,
    })
    await command('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      ...point,
      button: 'left',
      clickCount: 1,
    })
    await waitFor(`${slider}.value === '0'`)
    await setCrop(0.25)
    // A failed save leaves the draft available for retry.
    await evaluate(
      `window.cropFetch = window.fetch; window.fetch = (input, init) => init?.method === 'PUT' ? Promise.resolve(Response.json({error: 'Crop save failed'}, {status: 500})) : window.cropFetch(input, init)`
    )
    await clickDialogButton('Save')
    await waitFor(`${cropDialog}.querySelector('[role="alert"]')`)
    assert.equal(await evaluate(`${slider}.value`), '0.25')
    await evaluate('window.fetch = window.cropFetch')
    await clickDialogButton('Save')
    await waitFor(
      `!${cropDialog} && ${img} && getComputedStyle(${img}).objectPosition === '25% 50%'`
    )
    assert.equal(
      await evaluate('window.testStore.getState().javItems[0].cover_crop_position'),
      0.25
    )
    assert.equal(
      await evaluate(
        `(async () => (await (await fetch('/jav/items/1')).json()).cover_crop_position)()`
      ),
      0.25
    )
    await openCrop()
    assert.equal(await evaluate(`${slider}.value`), '0.25')
    await clickDialogButton('Reset')
    await clickDialogButton('Save')
    await waitFor(
      `!${cropDialog} && ${img} && getComputedStyle(${img}).objectPosition === '100% 50%'`
    )
    // Closing without saving keeps portrait mode when the settings are reopened.
    await openSettings()
    assert.equal(await evaluate(`${cardMode}.value`), 'portrait')
    await evaluate(
      `${cardMode}.closest('[role="radiogroup"]').querySelector('input[value="landscape"]').click()`
    )
    await evaluate(`document.querySelector('[aria-label="Close settings"]').click()`)
    await waitFor(`!${cardMode}`)
    await openSettings()
    await waitFor(`!${cardMode}.matches(':disabled') && ${cardMode}.value === 'portrait'`)
    assert.equal(await evaluate(`getComputedStyle(${img}).objectFit`), 'cover')
    await evaluate(
      `${cardMode}.closest('[role="radiogroup"]').querySelector('input[value="landscape"]').click()`
    )
    await clickDialogButton('Save')
    await waitFor(`!${cardMode} && ${img} && getComputedStyle(${img}).objectFit === 'contain'`)
    assert.equal(await evaluate('window.testStore.getState().config.jav_card_portrait'), false)
    assert.equal(await evaluate(`Boolean(${cropButton})`), false)
    assert.equal(await evaluate(`${frame}.getBoundingClientRect().width`), landscapeWidth)
    await openSettings()
    assert.equal(await evaluate(`${cardMode}.value`), 'landscape')
    await clickDialogButton('Restore defaults')
    await waitFor(`${cardMode}.value === 'portrait'`)
    await clickDialogButton('Save')
    await waitFor(`!${cardMode} && ${img} && getComputedStyle(${img}).objectFit === 'cover'`)
    assert.equal(await evaluate('window.testStore.getState().config.jav_card_portrait'), true)
  }
)

test(
  'portrait cards keep date and duration icons visible beside watch progress',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor('document.querySelector(".jav-card")')
    await evaluate(`window.testStore.setState(state => ({
      config: {...state.config, jav_card_portrait: true},
      javItems: state.javItems.map(item => ({
        ...item, release_unix: 1704067200, duration_min: 120, watched_ms: 900000
      }))
    }))`)
    await waitFor(`document.querySelector('.jav-card .watch-time-icons')`)
    for (const width of [176, 183, 184, 193, 198]) {
      const layout = await evaluate(`(() => {
        const card = document.querySelector('.jav-card');
        card.style.width = '${width}px';
        const indicator = card.querySelector('.watch-time-icons');
        const progress = indicator.getBoundingClientRect();
        const title = indicator.parentElement.previousElementSibling.getBoundingClientRect();
        const release = card.querySelector('[aria-label="Release date"]');
        const date = release.querySelector('svg').getBoundingClientRect();
        const dateText = release.nextElementSibling.getBoundingClientRect();
        const duration = card.querySelector('[aria-label="Duration"] svg').getBoundingClientRect();
        const text = card.querySelector('[title="120 min"]').getBoundingClientRect();
        return {
          aligned: date.left === title.left && progress.right === title.right,
          visible: date.width > 0 && duration.width > 0,
          sameRow: date.top === duration.top && text.top === dateText.top &&
            duration.top + duration.height / 2 === progress.top + progress.height / 2,
          spacing: duration.left - dateText.right,
          gap: progress.left - text.right,
        };
      })()`)
      assert.equal(layout.spacing, 6)
      assert.ok(
        layout.aligned && layout.visible && layout.sameRow && layout.gap >= 0,
        `${width}px: ${JSON.stringify(layout)}`
      )
    }
  }
)

test(
  'JAV watch time icons show dark half-hour fill at the right of the metadata row',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-watch-time-test',
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const indicator = `document.querySelector('.jav-card .watch-time-icons')`
    await waitFor('document.querySelector(".jav-card")')
    assert.equal(await evaluate(`Boolean(${indicator})`), false)
    assert.equal(
      await evaluate(`Boolean(document.querySelector('.jav-card > [role="img"]'))`),
      false
    )
    const clipPaths = `[...${indicator}.querySelectorAll('svg:last-child')].map(icon => getComputedStyle(icon).clipPath)`
    for (const [watchedMs, expected] of [
      [900000, [50, 100, 100]],
      [1800000, [0, 100, 100]],
      [2700000, [0, 50, 100]],
      [3600000, [0, 0, 100]],
      [4500000, [0, 0, 50]],
      [5400000, [0, 0, 0]],
      [12600000, [0, 0, 0]],
    ]) {
      await evaluate(`window.testStore.setState(state => ({
        javItems: state.javItems.map(item => ({...item, watched_ms: ${watchedMs}}))
      }))`)
      const expectedClips = expected.map((right) => `inset(0px ${right}% 0px 0px)`)
      await waitFor(
        `${indicator} && JSON.stringify(${clipPaths}) === '${JSON.stringify(expectedClips)}'`
      )
      assert.deepEqual(await evaluate(clipPaths), expectedClips)
      assert.equal(await evaluate(`${indicator}.children.length`), 3)
    }
    assert.ok(
      await evaluate(
        `[...${indicator}.querySelectorAll('svg')].every(icon => getComputedStyle(icon).opacity === '1')`
      )
    )
    assert.match(
      await evaluate(`${indicator}.getAttribute('aria-label')`),
      /3 (小时|h).*30 (分钟|min)/
    )
    // Keep all three icons visible at the right edge, including on narrow cards.
    await evaluate(`document.querySelector('.jav-card').style.width = '260px'`)
    const layout = await evaluate(`(() => {
      const indicator = ${indicator};
      const icons = indicator.getBoundingClientRect();
      const row = indicator.parentElement.getBoundingClientRect();
      return {right: icons.right, rowRight: row.right, centerY: icons.top + icons.height / 2, rowCenterY: row.top + row.height / 2};
    })()`)
    assert.equal(layout.right, layout.rowRight)
    assert.equal(layout.centerY, layout.rowCenterY)
    await evaluate(`${indicator}.scrollIntoView({ block: 'center' })`)
    const point = await evaluate(`(() => {
      const rect = ${indicator}.getBoundingClientRect();
      return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2};
    })()`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor('document.querySelector(".MuiTooltip-tooltip")')
    assert.equal(
      await evaluate(`document.querySelector('.MuiTooltip-tooltip').textContent`),
      await evaluate(`${indicator}.getAttribute('aria-label')`)
    )
    assert.equal(
      await evaluate('getComputedStyle(document.querySelector(".MuiTooltip-tooltip")).transform'),
      'none'
    )
    await evaluate(`window.testStore.setState(state => ({
      config: {...state.config, jav_watch_time_icon_minutes: 60},
      javItems: state.javItems.map(item => ({...item, watched_ms: 2700000}))
    }))`)
    await waitFor(
      `getComputedStyle(${indicator}.querySelector('svg:last-child')).clipPath === 'inset(0px 25% 0px 0px)'`
    )
    await evaluate(`window.testStore.setState(state => ({
      javItems: state.javItems.map(item => ({...item, watched_ms: 0}))
    }))`)
    await waitFor(`!${indicator}`)
  }
)

test(
  'JAV cover actions hide after mouse-opened dialogs close with Escape',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const cover = `document.querySelector('.jav-card .card-hover-scope')`
    const trigger = `${cover}.querySelector('button')`
    const modal = `document.querySelector('[aria-labelledby="jav-detail-title-1"]')`
    // Selection and editing stay visible on devices reporting hover:none (including headless Chrome).
    const actions = `${cover}.querySelectorAll('.card-hover-focus-visible:not([role="checkbox"])')`
    const actionsHaveOpacity = (opacity) =>
      `[...${actions}].every(el => getComputedStyle(el).opacity === (matchMedia('(hover: none)').matches && el.getAttribute('aria-label') === 'Edit JAV' ? '1' : '${opacity}'))`
    const pressKey = async (key, code, windowsVirtualKeyCode) => {
      await command('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key,
        code,
        windowsVirtualKeyCode,
        text: key === 'Enter' ? '\r' : undefined,
      })
      await command('Input.dispatchKeyEvent', { type: 'keyUp', key, code, windowsVirtualKeyCode })
    }
    await waitFor(cover)
    await waitFor(trigger)
    const point = await evaluate(`(() => {
      const rect = ${trigger}.getBoundingClientRect();
      return {x: rect.x + rect.width / 4, y: rect.y + rect.height / 2};
    })()`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor(actionsHaveOpacity(1))
    await command('Input.dispatchMouseEvent', {
      type: 'mousePressed',
      ...point,
      button: 'left',
      clickCount: 1,
    })
    await command('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      ...point,
      button: 'left',
      clickCount: 1,
    })
    await waitFor(modal)
    // Keep the pointer stationary throughout opening and closing the dialog.
    await pressKey('Escape', 'Escape', 27)
    await waitFor(`!${modal}`)
    await waitFor(`document.activeElement === ${trigger}`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1200, y: 850 })
    await waitFor(`!${cover}.matches(':hover')`)
    await waitFor(actionsHaveOpacity(0))
    assert.equal(await evaluate(`document.activeElement === ${trigger}`), true)

    // Keyboard users can still reopen details and reach the hidden cover actions.
    await pressKey('Enter', 'Enter', 13)
    await waitFor(modal)
    await pressKey('Escape', 'Escape', 27)
    await waitFor(`!${modal} && document.activeElement === ${trigger}`)
    assert.equal(await evaluate(`${trigger}.matches(':focus-visible')`), true)
    assert.equal(await evaluate(`getComputedStyle(${trigger}).outlineStyle`), 'none')
    await pressKey('Tab', 'Tab', 9)
    await waitFor(
      `${cover}.contains(document.activeElement) && document.activeElement !== ${trigger}`
    )
    await waitFor(actionsHaveOpacity(1))
    // Leave keyboard rating editing before reaching other cover actions with the pointer.
    await evaluate(`document.activeElement.blur()`)
    await waitFor(`!document.querySelector('.jav-card-rating-editing')`)

    await evaluate(`window.testStore.setState(state => ({
      javItems: state.javItems.map(item => ({...item, videos: [
        {id: 1, path: 'ABC-001.mp4', directory_path: '/videos'}
      ]}))
    }))`)
    for (const [label, dialogLabel] of [
      ['View cover', 'Cover preview'],
      ['View screenshots', 'Video Screenshots'],
      ['Adjust cover', 'Adjust cover'],
      ['Edit custom tags', 'Edit custom tags'],
      ['Add to JAV favorite groups', 'Choose favorite groups'],
    ]) {
      const button = `${cover}.querySelector('[aria-label="${label}"]')`
      const dialog = `document.querySelector('[role="dialog"][aria-label="${dialogLabel}"]')`
      await waitFor(`${button} && !${button}.disabled`)
      const buttonPoint = await evaluate(`(() => {
        const rect = ${button}.getBoundingClientRect();
        return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2};
      })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...buttonPoint })
      await waitFor(actionsHaveOpacity(1))
      await command('Input.dispatchMouseEvent', {
        type: 'mousePressed',
        ...buttonPoint,
        button: 'left',
        clickCount: 1,
      })
      await command('Input.dispatchMouseEvent', {
        type: 'mouseReleased',
        ...buttonPoint,
        button: 'left',
        clickCount: 1,
      })
      await waitFor(dialog)
      await pressKey('Escape', 'Escape', 27)
      await waitFor(`!${dialog} && document.activeElement === ${button}`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1200, y: 850 })
      await waitFor(`!${cover}.matches(':hover')`)
      await waitFor(actionsHaveOpacity(0))
      assert.equal(await evaluate(`document.activeElement === ${button}`), true, label)
      await pressKey('Enter', 'Enter', 13)
      await waitFor(dialog)
      await pressKey('Escape', 'Escape', 27)
      await waitFor(`!${dialog} && document.activeElement === ${button}`)
    }
  }
)

test(
  'Ctrl-click toggles JAV covers including the play target and shows the selection shortcut',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const cover = "document.querySelector('.jav-card .card-hover-scope')"
    const menu = 'document.querySelector(\'button[aria-label="Selection menu"]\')'
    const hint = "document.querySelector('.filter-topbar__actions kbd')"
    const checked = `${cover}.querySelector('[role=checkbox]').getAttribute('aria-checked')`
    await waitFor(cover)
    const clickCover = async (fraction, modifiers) => {
      const point = await evaluate(`(() => {
        const rect = ${cover}.getBoundingClientRect()
        return { x: rect.left + rect.width * ${fraction}, y: rect.top + rect.height / 2 }
      })()`)
      for (const type of ['mousePressed', 'mouseReleased']) {
        await command('Input.dispatchMouseEvent', {
          type,
          ...point,
          modifiers,
          button: 'left',
          clickCount: 1,
        })
      }
    }
    assert.equal(await evaluate(`Boolean(${hint})`), false)
    await clickCover(0.2, 2)
    await waitFor(
      `${checked} === 'true' && ${menu}?.textContent.includes('1 selected') && ${hint}?.checkVisibility()`
    )
    assert.equal(await evaluate(`Boolean(document.querySelector('[role=dialog]'))`), false)
    await clickCover(0.5, 2)
    await waitFor(`${checked} === 'false' && !${hint} && !${menu}`)
    await clickCover(0.2, 0)
    await waitFor(`document.querySelector('[aria-labelledby="jav-detail-title-1"]')`)
  }
)

test(
  'paging skips unchanged JAV cards while the next page is loading',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const card = 'document.querySelector(".jav-card")'
    const next = `document.querySelector('.jav-pagination-toolbar [aria-label="Next page"]')`
    await waitFor(card)
    // Count reads of a display field to detect renders even when React reuses the DOM.
    await evaluate(`{
      const original = window.fetch
      window.fetch = async (input, init) => {
        const url = new URL(input, location.origin)
        if (url.pathname !== '/jav' || url.searchParams.get('offset') !== '24') return original(input, init)
        await new Promise(resolve => {window.releasePage = resolve})
        return Response.json({items:[{id:25, code:'ABC-025',title:'Second page',videos:[],idols:[],tags:[]}],total:25})
      }
      window.durationReads = 0
      window.testStore.setState(state => ({
        javTotal:25,
        javItems:state.javItems.map(item=>({...item,get duration_min(){window.durationReads++;return 121}}))
      }))
    }`)
    await waitFor(`window.durationReads > 0 && ${next}.getAttribute('aria-disabled') === 'false'`)
    await evaluate(`window.durationReads = 0; ${next}.click()`)
    await waitFor('window.releasePage')
    assert.equal(await evaluate('window.durationReads'), 0)
    await evaluate('window.releasePage()')
    await waitFor(`${card}?.textContent.includes('ABC-025')`)
    const checkbox = `${card}.querySelector('[role="checkbox"]')`
    assert.equal(await evaluate(`${checkbox}.title`), 'Select')
    await evaluate(`${checkbox}.click()`)
    await waitFor(`${checkbox}.getAttribute('aria-checked') === 'true'`)
    assert.equal(await evaluate(`${checkbox}.title`), 'Deselect')
    const point = await evaluate(`(() => {
      const icon = ${card}.querySelector('[aria-label="Duration"]')
      icon.scrollIntoView({ block: 'center' })
      const rect = icon.getBoundingClientRect()
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
    })()`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
    await waitFor(`document.querySelector('[role="tooltip"]')?.textContent === 'Duration'`)
  }
)

test(
  'card links update on pin and unpin without reloading and match ordinary navigation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-card-test',
    })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/app.html?view=jav&search=Test&favorite_group_id=4`,
    })
    await waitFor('document.querySelector(".jav-card")')
    await evaluate(`window.testStore.getState().patchJavItem({
      id:1, studio:{id:72,name:'Studio'}, series:{id:81,name:'Series'},
      idols:[{id:44,name:'Idol'}], tags:[{id:7,name:'Tag',provider:1}]
    })`)
    const keys = ['studio_id', 'series_id', 'idol_ids', 'tag_ids']
    const link = (key) => `document.querySelector('.jav-card a[href*="${key}="]')`
    const studio = link('studio_id')
    await waitFor(link('tag_ids'))
    const requests = "window.requests.filter(r=>r.url.startsWith('/jav?')).length"
    const initialRequests = await evaluate(requests)
    for (const [index, search] of [null, 'Test', null, 'Test'].entries()) {
      if (index > 0) {
        await evaluate("window.testStore.getState().toggleFilterPin('jav-search')")
      }
      await waitFor(
        `new URL(${studio}.href).searchParams.get('search') === ${JSON.stringify(search)}`
      )
      for (const key of keys) {
        const params = new URL(await evaluate(`${link(key)}.href`)).searchParams
        assert.equal(params.get('search'), search, key)
        assert.equal(params.get('favorite_group_id'), '4', key)
        assert.equal(params.has('reset_filters'), false, key)
      }
    }
    assert.equal(await evaluate(requests), initialRequests)
    const href = await evaluate(`${studio}.href`)
    const point = await evaluate(`(() => {
      const anchor = ${studio}
      anchor.scrollIntoView({ block: 'center' })
      const rect = anchor.getBoundingClientRect()
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
    })()`)
    for (const type of ['mousePressed', 'mouseReleased']) {
      await command('Input.dispatchMouseEvent', {
        type,
        ...point,
        modifiers: process.platform === 'darwin' ? 4 : 2,
        button: 'left',
        clickCount: 1,
      })
    }
    let newTab
    for (let attempt = 0; attempt < 100; attempt++) {
      const { result } = await command('Target.getTargets')
      newTab = result.targetInfos.find((target) => target.type === 'page' && target.url === href)
      if (newTab) break
      await new Promise((resolve) => setTimeout(resolve, 50))
    }
    assert.ok(newTab, 'modified click should open the rendered URL in a new tab')
    await command('Target.closeTarget', { targetId: newTab.targetId })
    assert.equal(await evaluate('new URL(location.href).searchParams.has("studio_id")'), false)
    await evaluate(`${studio}.click()`)
    await waitFor(`location.href === ${JSON.stringify(href)}`)
  }
)

test(
  'cover screenshots combine files and keep same-named screenshots separate',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1440,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    await waitFor(`document.querySelector('.jav-card')`)
    await evaluate(`{
      const originalFetch = window.fetch
      const videos = [11, 22].map(id => ({
        id, location_id: id, filename: id + '.mp4', path: id + '.mp4', directory_path: '/videos'
      }))
      let items = videos.map(video => ({
        video_id: video.id, name: 'mpv_00-00-05.jpg', url: 'data:,shot' + video.id
      }))
      window.fetch = async (input, init = {}) => {
        const url = new URL(input, location.origin)
        if (url.pathname === '/videos/screenshots') {
          window.galleryIds = url.searchParams.get('video_id_list')
          return Response.json({items})
        }
        if (init.method === 'DELETE' && url.pathname.includes('/screenshots/')) {
          window.removed = url.pathname
          items = items.filter(item => item.video_id !== 11)
          return Response.json({})
        }
        if (url.pathname.endsWith('/streams')) {
          window.played = url.pathname
          return Response.json({location_id:22, sources:[]})
        }
        return originalFetch(input, init)
      }
      window.testStore.setState(state => ({
        javItems: state.javItems.map(item => ({...item, videos})),
        config: {...state.config, default_player:'browser'}
      }))
    }`)
    const trigger = `document.querySelector('.jav-card button[aria-label="View screenshots"]')`
    await waitFor(`${trigger} && !${trigger}.disabled`)
    await evaluate(`${trigger}.click()`)
    const gallery = `document.querySelector('[role="dialog"][aria-label="Video Screenshots"]')`
    const photos = `${gallery}?.querySelectorAll('img')`
    await waitFor(`${photos}?.length === 2`)
    assert.equal(await evaluate('window.galleryIds'), '11,22')
    assert.equal(await evaluate(`${gallery}.offsetWidth`), 1152)
    assert.ok(await evaluate(`${photos}[0].width > 0 && ${photos}[0].width < 185`))
    assert.equal(
      await evaluate(`${gallery}.querySelector('button[aria-label="Play from here"]').offsetWidth`),
      32
    )
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 844,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await waitFor(`${gallery}.getBoundingClientRect().width <= 390`)
    assert.equal(
      await evaluate(
        `${photos}[0].getBoundingClientRect().top === ${photos}[1].getBoundingClientRect().top`
      ),
      true
    )
    await evaluate(`${photos}[0].click()`)
    const preview = `document.querySelector('[aria-label="Screenshot preview"]')`
    await waitFor(`${preview}?.textContent.includes('1/2')`)
    await evaluate(`${preview}.querySelector('[aria-label="Next image"]').click()`)
    await waitFor(`${preview}.querySelector('img').src.endsWith('shot22')`)
    await evaluate(`${preview}.querySelector('[aria-label="Close screenshot preview"]').click()`)
    await evaluate(`${gallery}.querySelector('[aria-label="Delete screenshot"]').click()`)
    await waitFor(`${photos}.length === 1`)
    assert.equal(await evaluate('window.removed'), '/videos/11/screenshots/mpv_00-00-05.jpg')
    assert.ok(await evaluate(`${gallery}.textContent.includes('22.mp4')`))
    await evaluate(`${gallery}.querySelector('button[aria-label="Play from here"]').click()`)
    await waitFor('window.played')
    assert.equal(await evaluate('window.played'), '/videos/22/streams')
  }
)
