import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'edit mode keeps delete actions visible and shows tooltips without reflowing row-end tags',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`document.querySelector('header button[aria-label="Tags"]')`)
    await evaluate(`{
      const originalFetch = window.fetch;
      window.fetch = (input, init) => new URL(input, location.origin).pathname === '/tags'
        ? Promise.resolve(Response.json(Array.from({length: 24}, (_, i) => ({
            id: i + 1, name: 'Example tag ' + (i + 1), count: 24 - i
          }))))
        : originalFetch(input, init);
      document.querySelector('header button[aria-label="Tags"]').click();
    }`)
    await waitFor(
      `document.querySelectorAll('.tag-management-modal-list .skeuo-tag').length === 24`
    )
    // Empty titles must not retain hover state that becomes visible on entering edit mode.
    for (const index of [0, 1, 2, 3]) {
      const point = await evaluate(`(() => {
        const rect = document.querySelectorAll('.skeuo-tag-main')[${index}].getBoundingClientRect();
        return {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2};
      })()`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
      await evaluate('new Promise(resolve => setTimeout(resolve, 150))')
    }
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
    await evaluate('new Promise(resolve => setTimeout(resolve, 150))')
    await evaluate(`Array.from(document.querySelectorAll('[role="dialog"] button'))
      .find(button => button.textContent === 'Edit').click()`)
    await waitFor(`document.querySelector('.skeuo-tag--edit-mode')`)
    await evaluate('new Promise(resolve => setTimeout(resolve, 400))')
    assert.equal(
      await evaluate(`document.querySelectorAll('[role="tooltip"]').length`),
      0,
      'entering edit mode must not show tooltips for previously hovered tags'
    )
    assert.equal(
      await evaluate(
        `document.querySelectorAll('.tag-management-modal-list button[aria-label="Delete tag"]').length`
      ),
      24,
      'all delete actions are visible before hovering'
    )

    for (const width of [1024, 768, 390]) {
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 900,
        deviceScaleFactor: 1,
        mobile: false,
      })
      const rowEnds = await evaluate(`new Promise(resolve => requestAnimationFrame(() => {
        const list = document.querySelector('.tag-management-modal-list');
        list.scrollTop = 0;
        const bounds = list.getBoundingClientRect();
        const rows = new Map();
        Array.from(list.querySelectorAll('.skeuo-tag')).forEach((tag, index) => {
          const rect = tag.getBoundingClientRect();
          if (rect.top >= bounds.top && rect.bottom <= bounds.bottom) {
            rows.set(rect.top, {index, x: rect.left + rect.width / 2, y: rect.top + rect.height / 2});
          }
        });
        resolve(Array.from(rows.values()).slice(0, 2));
      }))`)
      assert.equal(rowEnds.length, 2, `multiple visible rows at width ${width}`)
      for (const { index, x, y } of rowEnds) {
        await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
        const before =
          await evaluate(`Array.from(document.querySelectorAll('.tag-management-modal-list .skeuo-tag'))
          .map(tag => { const r = tag.getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; })`)
        await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y })
        await waitFor(`Array.from(document.querySelectorAll('[role="tooltip"]')).some(tooltip =>
          tooltip.textContent === 'Click to rename: Example tag ${index + 1}')`)
        const samples = await evaluate(`new Promise(resolve => {
          const samples = [];
          const sample = () => {
            const tags = Array.from(document.querySelectorAll('.tag-management-modal-list .skeuo-tag'));
            const target = tags[${index}];
            samples.push({
              rects: tags.map(tag => { const r = tag.getBoundingClientRect(); return [r.x, r.y, r.width, r.height]; }),
              hovered: target.matches(':hover'),
              deleteVisible: Boolean(target.querySelector('button[aria-label="Delete tag"]'))
            });
            if (samples.length < 12) requestAnimationFrame(sample);
            else resolve(samples);
          };
          requestAnimationFrame(sample);
        })`)
        for (const sample of samples) {
          assert.deepEqual(sample.rects, before, `hover must not reflow tags at width ${width}`)
          assert.equal(sample.hovered, true, 'row-end tag remains under the pointer')
          assert.equal(sample.deleteVisible, true, 'delete action stays visible')
        }
      }
    }
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 0, y: 0 })
    assert.equal(
      await evaluate(
        `document.querySelectorAll('.tag-management-modal-list button[aria-label="Delete tag"]').length`
      ),
      24,
      'delete actions remain visible after leaving tags'
    )
    await evaluate(`Array.from(document.querySelectorAll('[role="dialog"] button'))
      .find(button => button.textContent === 'Exit edit').click()`)
    await waitFor(`!document.querySelector('.skeuo-tag--edit-mode')`)
    assert.equal(
      await evaluate(
        `document.querySelectorAll('.tag-management-modal-list button[aria-label="Delete tag"]').length`
      ),
      0,
      'delete actions are hidden outside edit mode'
    )
    await evaluate(`document.querySelector('[aria-label="Close tag management"]').click()`)
    await waitFor(`!document.querySelector('[aria-label="Close tag management"]')`)
    assert.equal(
      await evaluate(`Boolean(document.querySelector('aside button[aria-label="Tags (Video)"]'))`),
      false
    )
    await evaluate(`document.querySelector('aside button[aria-label="Tags"]').click()`)
    await waitFor(`document.querySelector('[role="dialog"]')?.textContent.includes('Scraped tags')`)
    await evaluate(`document.querySelector('[aria-label="Close tag management"]').click()`)
    await waitFor(`!document.querySelector('[aria-label="Close tag management"]')`)
    await evaluate(`document.querySelector('aside button[aria-label="JAV"]').click()`)
    await waitFor(`window.testStore.getState().viewMode === 'jav'`)
    assert.equal(
      await evaluate(`Boolean(document.querySelector('header button[aria-label="Tags"]'))`),
      true
    )
    await evaluate(`document.querySelector('aside button[aria-label="Tags"]').click()`)
    await waitFor(`document.querySelector('[role="dialog"]')?.textContent.includes('Scraped tags')`)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)

test(
  'multi-select shares one selection across search, move and confirmed deletion',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 844,
      deviceScaleFactor: 1,
      mobile: false,
    })
    const open = 'document.querySelector(\'header button[aria-label="Tags"]\')'
    await waitFor(open)
    await evaluate(`{
      const originalFetch = window.fetch;
      let tags = [1,2,3,4].map(id => ({id, name:'Tag '+id, count:5-id}));
      window.tagRequests = [];
      window.fetch = (input, init) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/tags') return Promise.resolve(Response.json(tags));
        if (path === '/tags/batch_delete' || path === '/tags/category') {
          const body = JSON.parse(init.body);
          window.tagRequests.push([path, body]);
          if (path === '/tags/batch_delete') tags = tags.filter(tag => !body.tag_ids.includes(tag.id));
          return Promise.resolve(Response.json({}));
        }
        return originalFetch(input, init);
      };
      window.dialogButton = label => [...document.querySelectorAll('[role="dialog"] button')].find(button => button.textContent === label);
      ${open}.click()
    }`)
    const click = async (label) => {
      const button = `dialogButton('${label}')`
      await waitFor(`${button} && !${button}.disabled`)
      await evaluate(`${button}.click()`)
    }
    await click('New tag')
    await waitFor(`document.querySelector('[role="dialog"][aria-label="New tag"]')`)
    await click('Cancel')
    await click('Edit')
    assert.equal(await evaluate(`Boolean(dialogButton('New tag'))`), false)
    assert.equal(
      await evaluate(`Boolean(dialogButton('Multi-select') || dialogButton('Move multiple tags'))`),
      false
    )
    await click('Exit edit')
    await waitFor(`dialogButton('New tag')`)
    await click('Multi-select')
    assert.equal(await evaluate(`Boolean(dialogButton('New tag'))`), false)
    const boxes = `document.querySelectorAll('.tag-management-modal-list input[type=checkbox]')`
    await waitFor(`${boxes}.length === 4`)
    assert.equal(
      await evaluate(
        `['Move tags','Delete selected','Find videos'].every(label => dialogButton(label).disabled)`
      ),
      true
    )
    const selectPair = async () => {
      await evaluate(`${boxes}[0].click()`)
      await evaluate(`${boxes}[1].click()`)
      await waitFor(`document.querySelector('[role="dialog"]').textContent.includes('2 selected')`)
    }
    await selectPair()
    assert.equal(
      await evaluate(`['Find videos', 'Move tags', 'Delete selected'].every(label => {
        const rect = dialogButton(label).getBoundingClientRect();
        return rect.left >= 0 && rect.right <= innerWidth && rect.bottom <= innerHeight;
      })`),
      true
    )
    await click('Delete selected')
    const confirmation = `document.querySelector('[role="dialog"][aria-label="Delete selected tags"]')`
    await waitFor(confirmation)
    assert.equal(
      await evaluate(`${confirmation}.querySelector('p').textContent`),
      'Delete the 2 selected tags?'
    )
    await click('Cancel')
    await waitFor(`!${confirmation}`)
    assert.deepEqual(await evaluate('window.tagRequests'), [])
    await click('Move tags')
    await waitFor(`document.querySelector('input[name="batch-tag-category"]')`)
    await evaluate(`document.querySelector('input[name="batch-tag-category"]').click()`)
    await click('Confirm')
    await waitFor(`dialogButton('Move tags').disabled && !dialogButton('Confirm')`)
    await selectPair()
    await click('Delete selected')
    await click('Confirm deletion')
    await waitFor(`!${confirmation}`)
    await waitFor(`${boxes}.length === 2 && dialogButton('Delete selected')?.disabled`)
    assert.deepEqual(await evaluate('window.tagRequests'), [
      ['/tags/category', { tag_ids: [1, 2], category_id: null }],
      ['/tags/batch_delete', { tag_ids: [1, 2] }],
    ])
    await selectPair()
    await click('Find videos')
    await waitFor(`!dialogButton('Find videos')`)
    assert.deepEqual(await evaluate('window.testStore.getState().videoTagIds'), [3, 4])
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
