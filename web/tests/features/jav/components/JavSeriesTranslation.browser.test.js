import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

const editorButton = 'button[aria-label="Edit series"]'
const source = "document.querySelector('#jav-series-name-1')"
const translation = "document.querySelector('#jav-zh-series-name-1')"

test(
  'series automatic translation has its own switch and preserves existing names',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javSeriesTranslation.html?automatic`,
    })
    // Navigation can resolve before the new document has a body.
    await waitFor(`document.body?.textContent.includes('自动系列译名')`)
    assert.deepEqual(await evaluate('window.translationRequests'), [[1]])
    assert.equal(await evaluate('window.testStore.getState().seriesItems[0].name'), '雨の日')
    assert.equal(await evaluate('window.testStore.getState().seriesItems[1].zh_name'), '人工译名')
    await evaluate(
      `window.testStore.setState({config:{...window.testStore.getState().config,jav_series_translation_enabled:'false'}})`
    )
    await waitFor(
      `!document.body.textContent.includes('自动系列译名') && document.body.textContent.includes('雨の日')`
    )
  }
)

test(
  'series translation preview supports cancellation, manual correction and error recovery',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javSeriesTranslation.html` })
    await waitFor(`document.querySelector('${editorButton}')`)
    assert.deepEqual(await evaluate('window.translationRequests'), [])
    const clickButton = async (text) =>
      evaluate(
        `[...document.querySelectorAll('button')].find(button => button.textContent === ${JSON.stringify(text)}).click()`
      )
    await evaluate(`document.querySelector('${editorButton}').click()`)
    await waitFor(translation)
    await clickButton('Quick retranslation')
    await waitFor(`${translation}.value === 'AI 系列译名'`)
    assert.deepEqual(await evaluate('window.previewPayload'), { name: '雨の日', thinking: false })
    assert.deepEqual(await evaluate('window.savedTranslations'), [])
    await clickButton('Cancel')
    await waitFor(`!${translation}`)
    assert.equal(await evaluate('window.testStore.getState().seriesItems[0].zh_name'), '')
    await evaluate(`document.querySelector('${editorButton}').click()`)
    await waitFor(translation)
    await evaluate(`{
      const input = ${translation};
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(input, '人工系列译名');
      input.dispatchEvent(new Event('input', {bubbles:true}));
      window.translationFailure = true;
    }`)
    await clickButton('Quick retranslation')
    await waitFor(`document.querySelector('[role="alert"]')`)
    assert.equal(await evaluate(`${translation}.value`), '人工系列译名')
    await clickButton('Save')
    await waitFor(`!${translation} && document.body.textContent.includes('人工系列译名')`)
    assert.deepEqual(await evaluate('window.savedTranslations'), [
      { original_name: '雨の日', original_zh_name: '', name: '雨の日', zh_name: '人工系列译名' },
    ])
  }
)

test(
  'series edits translate the draft source, discard stale previews and save both names together',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javSeriesTranslation.html` })
    const edit = `document.querySelector('${editorButton}')`
    const save = "document.querySelector('button[type=submit]')"
    const reason = `[...document.querySelectorAll('button')].find(button => button.textContent === 'Retranslate with reasoning')`
    const setValue = (field, value) =>
      evaluate(`{
      const input = ${field};
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(input, ${JSON.stringify(value)});
      input.dispatchEvent(new Event('input', {bubbles:true}));
    }`)
    await waitFor(edit)
    await evaluate(`${edit}.click()`)
    await waitFor(`${source}?.value === '雨の日'`)
    await setValue(source, '  ')
    await waitFor(`${save}.disabled && ${reason}.disabled`)
    await setValue(source, ' 晴れの日 ')
    await evaluate(`${reason}.click()`)
    await waitFor(`${translation}.value === 'AI 系列译名'`)
    assert.deepEqual(await evaluate('window.previewPayload'), { name: '晴れの日', thinking: true })
    assert.equal(await evaluate('window.testStore.getState().seriesItems[0].name'), '雨の日')
    await setValue(source, '雪の日')
    await waitFor(`${translation}.value === ''`)
    await setValue(translation, '雪天')
    await setValue(source, '雪の日々')
    assert.equal(await evaluate(`${translation}.value`), '雪天')
    await evaluate(`${save}.click()`)
    await waitFor(`!${source} && document.body.textContent.includes('雪天')`)
    assert.deepEqual(await evaluate('window.savedTranslations'), [
      { original_name: '雨の日', original_zh_name: '', name: '雪の日々', zh_name: '雪天' },
    ])
    for (const path of ['seriesItems[0]', 'javItems[0].series', 'studioItems[0].series[0]']) {
      assert.equal(await evaluate(`window.testStore.getState().${path}.name`), '雪の日々')
    }
    await evaluate(`${edit}.click()`)
    await waitFor(`${source}?.value === '雪の日々' && ${translation}.value === '雪天'`)
  }
)

test(
  'a conflicting series save keeps the opening snapshot and leaves the draft available',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javSeriesTranslation.html` })
    await waitFor(`document.querySelector('${editorButton}')`)
    await evaluate(`document.querySelector('${editorButton}').click()`)
    await waitFor(source)
    await evaluate(`${source}.select()`)
    await command('Input.insertText', { text: 'Rain' })
    await waitFor(`${source}.value === 'Rain'`)
    await evaluate(`{
      window.testStore.getState().patchJavSeries({id: 1, zh_name: '新译名'})
      window.seriesConflict = true
    }`)
    await waitFor(`document.body.textContent.includes('新译名')`)
    await evaluate(`document.querySelector('button[type=submit]').click()`)
    await waitFor(
      `document.querySelector('[role=alert]')?.textContent.includes('Reopen the editor')`
    )
    assert.deepEqual(await evaluate('window.savedTranslations'), [
      { original_name: '雨の日', original_zh_name: '', name: 'Rain', zh_name: '' },
    ])
    assert.equal(await evaluate(`${source}.value`), 'Rain')
    assert.equal(await evaluate('window.testStore.getState().seriesItems[0].zh_name'), '新译名')
  }
)

async function press(command, key, code, keyCode) {
  for (const type of ['keyDown', 'keyUp'])
    await command('Input.dispatchKeyEvent', {
      type,
      key,
      code,
      windowsVirtualKeyCode: keyCode,
      ...(type === 'keyDown' && key === 'Enter' ? { text: '\r' } : {}),
    })
}

test(
  'series edit buttons retain native Space and Enter activation without navigating the card',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javSeriesTranslation.html` })
    await waitFor(`document.querySelector('${editorButton}')`)
    for (const [key, code, keyCode] of [
      [' ', 'Space', 32],
      ['Enter', 'Enter', 13],
    ]) {
      await evaluate(`document.querySelector('${editorButton}').focus()`)
      await press(command, key, code, keyCode)
      await waitFor(translation)
      assert.equal(await evaluate('window.seriesNavigations'), 0)
      await press(command, 'Escape', 'Escape', 27)
      await waitFor(`!${translation}`)
    }
    await evaluate(`document.querySelector('${editorButton}').closest('a').focus()`)
    await press(command, ' ', 'Space', 32)
    assert.equal(await evaluate('window.seriesNavigations'), 1)
  }
)

for (const [owner, delayed] of [
  ['jav', false],
  ['studio', false],
  ['detail', false],
  ['jav', true],
]) {
  test(
    `${owner} series preview keeps saved corrections after reopening${delayed ? ' with a late preview response' : ''}`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', {
        url: `${origin}/tests/fixtures/javSeriesTranslation.html?preview=${owner}`,
      })
      const trigger = `[...document.querySelectorAll('a,button')].find(element => element.textContent.trim() === '旧译名')`
      await waitFor(trigger)
      if (delayed) await evaluate('window.holdPreview = true')
      await evaluate(
        `window.previewTrigger = ${trigger}; window.previewTrigger.dispatchEvent(new MouseEvent('mouseover', {bubbles:true}))`
      )
      await waitFor(`document.querySelector('${editorButton}') && window.previewRequests === 1`)
      await evaluate(`document.querySelector('${editorButton}').click()`)
      await waitFor(`${translation}?.value === '旧译名'`)
      if (owner === 'jav')
        assert.equal(await evaluate(`Boolean(document.querySelector('${editorButton}'))`), false)
      await evaluate(`{
        const input = ${translation};
        Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(input, '校对后的译名');
        input.dispatchEvent(new Event('input', {bubbles:true}));
      }`)
      await evaluate(`document.querySelector('button[type="submit"]').click()`)
      await waitFor(`!${translation} && window.savedTranslations.length === 1`)
      assert.equal(await evaluate('window.savedTranslations[0].original_zh_name'), '旧译名')
      await waitFor(`window.previewTrigger.textContent.trim() === '校对后的译名'`)
      if (delayed) await evaluate('window.releasePreview()')
      await evaluate(
        `window.previewTrigger.dispatchEvent(new MouseEvent('mouseout', {bubbles:true, relatedTarget:document.body}))`
      )
      await waitFor(`!document.querySelector('${editorButton}')`)
      await evaluate(
        `window.previewTrigger.dispatchEvent(new MouseEvent('mouseover', {bubbles:true}))`
      )
      await waitFor(`document.querySelector('${editorButton}')`)
      await evaluate(`document.querySelector('${editorButton}').click()`)
      await waitFor(translation)
      assert.equal(await evaluate(`${translation}.value`), '校对后的译名')
      assert.equal(await evaluate('window.previewRequests'), 1)
      // Saving again must not replace the correction with the original cached translation.
      await evaluate(`document.querySelector('button[type="submit"]').click()`)
      await waitFor(`window.savedTranslations.length === 2`)
      assert.equal(await evaluate('window.savedTranslations[1].original_zh_name'), '校对后的译名')
      assert.equal(await evaluate('window.savedTranslations[1].zh_name'), '校对后的译名')
    }
  )
}

test(
  'JAV hover series editing closes the preview while the editor survives pointer movement and cancellation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javSeriesTranslation.html?preview=jav`,
    })
    const trigger = `[...document.querySelectorAll('a')].find(element => element.textContent.trim() === '旧译名')`
    await waitFor(trigger)
    const pointAt = async (expression, click = false) => {
      const point = await evaluate(`(() => {
        const element = ${expression};
        element.scrollIntoView({block:'nearest'});
        const rect = element.getBoundingClientRect();
        return {x:rect.x + rect.width / 2, y:rect.y + rect.height / 2};
      })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
      if (click)
        for (const type of ['mousePressed', 'mouseReleased'])
          await command('Input.dispatchMouseEvent', {
            type,
            ...point,
            button: 'left',
            clickCount: 1,
          })
    }
    for (const closeWithEscape of [false, true]) {
      await pointAt(trigger)
      await waitFor(`document.querySelector('${editorButton}')`)
      await pointAt(`document.querySelector('${editorButton}')`, true)
      await waitFor(translation)
      assert.equal(await evaluate(`Boolean(document.querySelector('${editorButton}'))`), false)
      await pointAt(translation)
      // The preview's delayed mouse-leave cleanup must not unmount the editor.
      await evaluate('new Promise(resolve => setTimeout(resolve, 250))')
      assert.equal(await evaluate(`${translation}?.value`), '旧译名')
      if (closeWithEscape) await press(command, 'Escape', 'Escape', 27)
      else
        await pointAt(
          `[...document.querySelectorAll('button')].find(button => button.textContent === 'Cancel')`,
          true
        )
      await waitFor(`!${translation}`)
      assert.equal(await evaluate(`Boolean(document.querySelector('${editorButton}'))`), false)
    }
    assert.deepEqual(await evaluate('window.savedTranslations'), [])
    assert.equal(await evaluate('window.seriesNavigations'), 0)
  }
)
