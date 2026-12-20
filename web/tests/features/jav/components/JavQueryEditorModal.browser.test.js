import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'code, studio and series can be replaced directly, cancelled or pinned in the query editor',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setFocusEmulationEnabled', { enabled: true })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const open = `document.querySelector('button[aria-label="Edit filters"]')`
    const code = `document.querySelector('input[placeholder="Search and choose a code"]')`
    const studio = `document.querySelector('input[placeholder="Search and choose a studio"]')`
    const series = `document.querySelector('input[placeholder="Search and choose a series"]')`
    await waitFor(open)
    await evaluate(`{
      const originalFetch = window.fetch;
      window.fetch = (input, init) => {
        if (new URL(input, location.origin).pathname === '/jav/filter-options') {
          return Promise.resolve(Response.json({
            total: 1,
            prefixes: [{prefix:'ABC',work_count:1},{prefix:'XYZ',studio_name:'Studio A',work_count:4}],
            studios: [{id: 11, name: 'Studio A'}, {id: 12, name: 'Studio B', work_count: 2}],
            series: [{id: 21, name: 'Series A'}, {id: 22, name: 'Series B', work_count: 3}],
          }));
        }
        return originalFetch(input, init);
      };
      window.testStore.setState({
        javPrefix: 'ABC', javStudioId: 11, javStudioName: 'Studio A', javSeriesId: 21, javSeriesName: 'Series A',
      })
    }`)
    await waitFor(
      "location.search.includes('prefix=ABC') && location.search.includes('studio_id=11') && location.search.includes('series_id=21')"
    )
    await evaluate(`${open}.click()`)
    await waitFor(
      `${code}?.value === 'ABC' && ${studio}?.value === 'Studio A' && ${series}?.value === 'Series A'`
    )
    const clickAt = async (point) => {
      for (const type of ['mousePressed', 'mouseReleased']) {
        await command('Input.dispatchMouseEvent', { type, button: 'left', clickCount: 1, ...point })
      }
    }
    for (const field of [code, studio, series]) {
      const point = await evaluate(`(() => {
        const input = ${field}
        input.closest('section').scrollIntoView({block:'center'})
        const label = input.labels[0].getBoundingClientRect()
        return {x: input.getBoundingClientRect().right - 12, y: label.top + label.height / 2}
      })()`)
      await clickAt(point)
      assert.equal(await evaluate(`document.activeElement === ${field}`), false)
      assert.equal(await evaluate(`${field}.getAttribute('aria-expanded')`), 'false')
      assert.equal(
        await evaluate(`${field}.closest('section').textContent.includes('Change')`),
        false
      )
    }
    for (const [field, previous, name, detail, count] of [
      [code, 'ABC', 'XYZ', 'Studio A', 4],
      [studio, 'Studio A', 'Studio B', '', 2],
      [series, 'Series A', 'Series B', '', 3],
    ]) {
      await evaluate(`${field}.focus()`)
      await command('Input.insertText', { text: 'TEST' })
      await waitFor(`${field}.value === 'TEST'`)
      await command('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape' })
      await waitFor(`${field}?.value === '${previous}'`)
      await clickAt(
        await evaluate(`(() => {
        ${field}.scrollIntoView({block:"center"})
        const rect = ${field}.getBoundingClientRect()
        return {x: rect.left + 20, y: rect.top + rect.height / 2}
      })()`)
      )
      await waitFor(`document.activeElement === ${field} && ${field}.value === ''`)
      await command('Input.insertText', { text: field === code ? 'xy-z' : name })
      const option = `[...document.querySelectorAll('[role="listbox"] [role="option"]')].find(item => item.textContent === '${name}${detail}${count} works')`
      await waitFor(option)
      await evaluate(`${option}.click()`)
      await waitFor(`${field}.value === '${name}'`)
    }
    assert.equal(
      await evaluate(
        "location.search.includes('prefix=ABC') && location.search.includes('studio_id=11') && location.search.includes('series_id=21')"
      ),
      true
    )
    await evaluate(
      `[...document.querySelectorAll('.jav-query-editor-modal button')].find(b=>b.textContent==='Apply Query').click()`
    )
    await waitFor(
      "location.search.includes('prefix=XYZ') && location.search.includes('studio_id=12') && location.search.includes('series_id=22')"
    )
    for (const label of ['Code: XYZ', 'Studio: Studio B', 'Series: Series B']) {
      const pin = `document.querySelector('button[aria-label="Pin filter ${label}"]')`
      await waitFor(pin)
      await evaluate(`${pin}.click()`)
      await waitFor(`${pin}.getAttribute('aria-pressed') === 'true'`)
    }
    await evaluate(`${open}.click()`)
    await waitFor(`${code}?.disabled && ${studio}?.disabled && ${series}?.disabled`)
    for (const key of ['code', 'studio', 'series']) {
      assert.equal(
        await evaluate(
          `document.querySelector('button[aria-label="Remove ${key} filter"]').disabled`
        ),
        true
      )
    }
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)

test(
  'filter drafts survive preview updates and close on history navigation',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
    const open = `document.querySelector('button[aria-label="Edit filters"]')`
    const input = 'document.querySelector("#jav-query-keyword")'
    await waitFor(open + ' && window.testStore.getState().directories.length')
    await evaluate(`{
      const original = window.fetch
      window.fetch = async (input,init) => {
        const path = new URL(input,location.origin).pathname
        if(path === '/jav/idols/4'){
          await new Promise(resolve=>window.finishPreview=resolve)
          return Response.json({id:4,name:'Idol',chinese_name:'中文',cover_code:'ZZZ'})
        }
        return original(input,init)
      }
      void (window.preview=window.testStore.getState().details.load('idol',{id:4}))
    }`)
    await waitFor('window.finishPreview')
    await evaluate(open + '.click()')
    await waitFor(input)
    await evaluate(input + '.focus()')
    await command('Input.insertText', { text: 'myDraft' })
    await waitFor(input + '.value==="myDraft"')
    await evaluate('window.finishPreview();window.preview')
    await waitFor('window.testStore.getState().entities.idol[4]?.chinese_name==="中文"')
    await evaluate(
      'new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))'
    )
    assert.equal(await evaluate(input + '.value'), 'myDraft')
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    await waitFor('!' + input)
    await evaluate(open + '.click()')
    await waitFor(input)
    assert.equal(await evaluate(input + '.value'), '')
    await evaluate(
      'window.testStore.getState().updateQuery({javSearchTerm:"second",javFavoriteGroupId:2})'
    )
    await waitFor('location.search.includes("second") && !' + input)
    await evaluate(open + '.click()')
    await waitFor(input + '?.value === "second"')
    await evaluate('history.back()')
    await waitFor('window.testStore.getState().javSearchTerm === "" && !' + input)
    await evaluate(open + '.click()')
    await waitFor(input + '?.value === ""')
    await evaluate('history.forward()')
    await waitFor('window.testStore.getState().javFavoriteGroupId === 2 && !' + input)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
