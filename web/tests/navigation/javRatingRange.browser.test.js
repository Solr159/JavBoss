import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'the heart clears any selection and the centered menu supports bulk and individual ratings',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-rating-test',
    })
    // A short viewport forces the menu to scroll even on browsers with taller defaults.
    await command('Emulation.setDeviceMetricsOverride', {
      width: 780,
      height: 437,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const heart = `document.querySelector('.favorite-rating-filter button[aria-pressed]')`
    const menu = `document.querySelector('[role="dialog"][aria-label="Select favorite ratings"]')`
    const options = `[...document.querySelectorAll('[role="menuitemcheckbox"]')]`
    const selected = `${options}.filter(item => item.ariaChecked === 'true').map(item => item.textContent.trim())`
    const ratings = `new URLSearchParams(location.search).get('favorite_ratings')`
    const openMenu = async (scope = '') => {
      await evaluate(
        `document.querySelector('${scope}button[aria-label="Select favorite ratings"]').click()`
      )
      await waitFor(`${options}.length === 10`)
    }
    const toggle = async (value, checked) => {
      const item = `${options}.find(item => item.textContent.trim() === '${value}')`
      await evaluate(`${item}.click()`)
      await waitFor(`${item}?.getAttribute('aria-checked') === '${checked}'`)
    }
    const closeMenu = async () => {
      await command('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: 'Escape',
        windowsVirtualKeyCode: 27,
      })
      await command('Input.dispatchKeyEvent', {
        type: 'keyUp',
        key: 'Escape',
        windowsVirtualKeyCode: 27,
      })
      await waitFor(`${options}.length === 0`)
    }
    const all = '0.5,1,1.5,2,2.5,3,3.5,4,4.5,5'
    await waitFor(`document.querySelector('.jav-card') && ${heart}`)
    await evaluate(`${heart}.click()`)
    await waitFor(`${ratings} === '${all}'`)
    assert.equal(await evaluate(`${options}.length`), 0)
    await evaluate(`${heart}.click()`)
    await waitFor(`${ratings} === null`)
    await evaluate("document.querySelector('main').style.minHeight = '200vh'")
    const layout = `[getComputedStyle(document.documentElement).overflowY, getComputedStyle(document.body).overflowY, document.querySelector('main').getBoundingClientRect().width]`
    const before = await evaluate(layout)
    // The space above the heart belongs to the dropdown, as does the space between icons.
    await evaluate(`(() => {
      const heart = ${heart}.getBoundingClientRect()
      const control = document.querySelector('.favorite-rating-filter').getBoundingClientRect()
      document.elementFromPoint(heart.left + heart.width / 2, control.top + 2).click()
    })()`)
    await waitFor(`${options}.length === 10`)
    await waitFor(`(() => {
      const control = document.querySelector('.favorite-rating-filter').getBoundingClientRect()
      const list = ${menu}.getBoundingClientRect()
      return list.top >= control.bottom && list.bottom <= innerHeight &&
        Math.abs(list.left + list.width / 2 - control.left - control.width / 2) < 1
    })()`)
    assert.deepEqual(await evaluate(layout), before)
    assert.deepEqual(
      await evaluate(`${options}.map(item => Number(item.textContent))`),
      [5, 4.5, 4, 3.5, 3, 2.5, 2, 1.5, 1, 0.5]
    )
    const action = (label) =>
      evaluate(
        `[...${menu}.querySelectorAll('button')].find(item => item.textContent.trim() === '${label}').click()`
      )
    await action('Select all')
    await waitFor(`${ratings} === '${all}' && ${selected}.length === 10`)
    await action('Clear')
    await waitFor(`${ratings} === null && ${selected}.length === 0`)
    const thumb = (bound) => `${menu}.querySelector('input[aria-label="${bound} favorite rating"]')`
    const position = (bound) =>
      evaluate(`(() => {
        const rect = ${thumb(bound)}.getBoundingClientRect()
        return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 }
      })()`)
    const mouse = (type, point) =>
      command('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 })
    const low = await position('Minimum')
    const high = await position('Maximum')
    const four = { ...low, x: low.x + ((high.x - low.x) * 7) / 9 }
    await mouse('mousePressed', low)
    await mouse('mouseMoved', four)
    await waitFor(`${selected}.join(',') === '5,4.5,4'`)
    assert.equal(await evaluate(ratings), null)
    await mouse('mouseReleased', four)
    await waitFor(`${ratings} === '4,4.5,5'`)
    await evaluate(`${thumb('Maximum')}.focus()`)
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'ArrowLeft',
      windowsVirtualKeyCode: 37,
    })
    await command('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: 'ArrowLeft',
      windowsVirtualKeyCode: 37,
    })
    await waitFor(`${ratings} === '4,4.5'`)
    await action('Clear')
    await waitFor(`${ratings} === null`)
    await toggle(5, true)
    await toggle(0.5, true)
    await waitFor(`${ratings} === '0.5,5'`)
    await mouse('mousePressed', low)
    await mouse('mouseReleased', low)
    assert.deepEqual(await evaluate(selected), ['5', '0.5'])
    await closeMenu()
    assert.equal(await evaluate(`${heart}.getAttribute('aria-pressed')`), 'true')
    await reloadPage()
    await waitFor(`document.querySelector('.jav-card') && ${heart}`)
    assert.deepEqual(await evaluate('testStore.getState().javFavoriteRatings'), [0.5, 5])
    await evaluate(`document.querySelector('button[aria-label="Edit filters"]').click()`)
    await waitFor(`document.querySelector('.jav-query-editor-modal .favorite-rating-filter')`)
    await openMenu('.jav-query-editor-modal ')
    assert.deepEqual(await evaluate(selected), ['5', '0.5'])
    await toggle(0.5, false)
    await toggle(3, true)
    await closeMenu()
    assert.equal(await evaluate(ratings), '0.5,5')
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'Apply Query').click()`
    )
    await waitFor(`${ratings} === '3,5'`)
    await evaluate(`${heart}.click()`)
    await waitFor(`${ratings} === null`)
    await evaluate('history.back()')
    await waitFor(`${ratings} === '3,5'`)
    await openMenu()
    await toggle(3, false)
    await toggle(5, false)
    await closeMenu()
    await waitFor(`${ratings} === null`)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
