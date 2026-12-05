import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'directory duplicates show cross-directory paths and delete selected copies with partial results',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    const button = (label) =>
      `[...document.querySelectorAll('button')].find(b => b.textContent === ${JSON.stringify(label)})`
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); ${button('Next')}.click()`
    )
    await waitFor(`document.querySelector('#duplicate-current-only')?.disabled === false`)
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-location-11')`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      0
    )
    for (const id of [22])
      assert.equal(
        await evaluate(`document.querySelector('#duplicate-location-${id}').disabled`),
        true
      )
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-23').disabled`), false)
    assert.ok(
      await evaluate(
        `document.querySelector('#duplicate-location-12').closest('label').textContent.includes('Other directory: /backup')`
      )
    )
    assert.ok(
      await evaluate(
        `document.querySelector('#duplicate-location-23').closest('label').textContent.includes('Other directory: /disabled')`
      )
    )

    assert.equal(
      await evaluate(`document.body.textContent.includes('Enable directory to delete')`),
      false
    )
    assert.ok(
      await evaluate(
        `document.body.textContent.includes('/backup/copy.mp4') && document.body.textContent.includes('/offline/other.mp4')`
      )
    )
    // Group selection includes disabled directories, skips missing ones, and preserves other groups.
    await evaluate(`document.querySelector('#duplicate-group-select-2').click()`)
    assert.ok(
      await evaluate(
        `document.querySelector('#duplicate-location-21').checked && document.querySelector('#duplicate-location-23').checked && !document.querySelector('#duplicate-location-22').checked`
      )
    )
    await evaluate(`document.querySelector('#duplicate-group-select-1').click()`)
    assert.ok(await evaluate(`${button('Delete selected (5)')} !== undefined`))
    assert.equal(
      await evaluate(`document.querySelector('#duplicate-group-select-1').textContent`),
      'Deselect all'
    )
    await evaluate(`document.querySelector('#duplicate-group-select-1').click()`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-21', 'duplicate-location-23']
    )
    await evaluate(`document.querySelector('#duplicate-location-21').click()`)
    assert.equal(
      await evaluate(`document.querySelector('#duplicate-group-select-2').textContent`),
      'Select all'
    )
    await evaluate(`document.querySelector('#duplicate-group-select-2').click()`)
    assert.ok(await evaluate(`document.querySelector('#duplicate-location-21').checked`))
    await evaluate(`document.querySelector('#duplicate-group-select-2').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      0
    )
    await evaluate(`${button('Keep one per group')}.click()`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-11', 'duplicate-location-13', 'duplicate-location-23']
    )
    await evaluate(`${button('Delete selected (3)')}.click()`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [])
    await evaluate(
      `window.confirmDelete = true; window.holdDelete = true; ${button('Delete selected (3)')}.click()`
    )
    await waitFor('window.finishDelete')
    assert.equal(
      await evaluate(
        `document.querySelector('#duplicate-group-select-1')?.disabled ?? document.querySelector('[id^="duplicate-group-select-"]').disabled`
      ),
      true
    )
    assert.equal(await evaluate(`${button('Back')}.disabled`), true)
    assert.equal(
      await evaluate(`document.querySelector('button[aria-label="Close"]').disabled`),
      true
    )
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    assert.equal(
      await evaluate(`Boolean(document.querySelector('#directory-duplicates-title'))`),
      true
    )
    await evaluate('window.holdDelete = false; window.finishDelete()')
    await waitFor(`document.body.textContent.includes('Deleted 2 files; 1 failed.')`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [
      '/videos/1/locations/11',
      '/videos/1/locations/13',
      '/videos/2/locations/23',
    ])
    assert.deepEqual(await evaluate('window.reconciledLocations'), ['loc:11', 'loc:23'])
    assert.deepEqual(await evaluate('window.deleteRequests.map(request => request.retainId)'), [
      '12',
      '12',
      '21',
    ])

    assert.equal(await evaluate(`document.querySelector('#duplicate-location-11') === null`), true)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-12') !== null`), true)
    assert.ok(
      await evaluate(`document.body.textContent.includes('/backup/locked.mp4：File is locked')`)
    )
    assert.equal(await evaluate(`${button('Delete selected (0)')}.disabled`), true)
    await evaluate(`document.querySelector('#duplicate-select-all').click()`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-12', 'duplicate-location-13', 'duplicate-location-21']
    )
    await evaluate(`window.confirmDelete = false; ${button('Delete selected (3)')}.click()`)
    assert.ok(
      await evaluate(
        `window.confirmMessage.includes('All locations in the current scope of 1 groups')`
      )
    )
    for (const [width, height] of [
      [390, 640],
      [1280, 720],
    ]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: false,
      })
      assert.ok(
        await evaluate(
          `(() => { const rect = document.querySelector('[aria-labelledby="directory-duplicates-title"]').getBoundingClientRect(); return rect.left >= 0 && rect.right <= innerWidth && rect.bottom <= innerHeight; })()`
        )
      )
    }
    await evaluate(`window.failLookup = true; ${button('Refresh')}.click()`)
    await waitFor(`document.querySelector('[role="alert"]')?.textContent === 'Lookup failed'`)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-11') === null`), true)
    await evaluate(`${button('Back')}.click()`)
    await waitFor(`document.querySelector('#directory-process-duplicates')?.checked`)
  }
)

test(
  'duplicate groups paginate while retaining selection and clamping pages after deletion',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    const button = (label) =>
      `[...document.querySelectorAll('button')].find(b => b.textContent === ${JSON.stringify(label)})`
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = Array.from({ length: 201 }, (_, index) => {
    const id = index + 3;
    return { video_id: id, size: 1024, duration_sec: 60, locations: [
      { id: id * 10 + 1, directory_id: 1, path: '/videos/' + id + '.mp4', enabled: true },
      { id: id * 10 + 2, directory_id: 2, path: '/backup/' + id + '.mp4', enabled: true },
    ] };
  }); document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); ${button('Next')}.click()`
    )
    await waitFor(`document.querySelector('#duplicate-current-only')?.disabled === false`)
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-location-11')`)
    assert.equal(await evaluate('document.querySelectorAll("fieldset").length'), 100)
    assert.equal(
      await evaluate(`document.querySelector('#duplicate-location-1011') === null`),
      true
    )
    await evaluate(`${button('Keep one per group')}.click()`)
    assert.ok(await evaluate(`${button('Delete selected (204)')} !== undefined`))
    await evaluate(`document.querySelector('#duplicate-select-all').click()`)
    assert.ok(await evaluate(`${button('Delete selected (407)')} !== undefined`))
    await evaluate(
      `document.querySelector('#duplicate-select-all').click(); document.querySelector('#duplicate-location-12').click()`
    )
    await evaluate(`document.querySelector('button[aria-label="Last page"]').click()`)
    await waitFor(`document.querySelector('#duplicate-location-2011')`)
    assert.equal(await evaluate('document.querySelectorAll("fieldset").length'), 3)
    assert.ok(await evaluate(`document.body.textContent.includes('Groups 201–203 of 203')`))
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-11') === null`), true)
    await evaluate(
      `document.querySelector('#duplicate-location-2012').click(); document.querySelector('button[aria-label="First page"]').click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-12')?.checked`)
    await evaluate(`document.querySelector('button[aria-label="Last page"]').click()`)
    await waitFor(`document.querySelector('#duplicate-location-2012')?.checked`)
    await evaluate(
      `window.confirmDelete = true; window.holdDelete = true; ${button('Delete selected (2)')}.click()`
    )
    await waitFor('window.finishDelete')
    assert.equal(
      await evaluate(`document.querySelector('button[aria-label="First page"]').disabled`),
      true
    )
    await evaluate('window.holdDelete = false; window.finishDelete()')
    await waitFor(`document.body.textContent.includes('Deleted 2 files; 0 failed.')`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [
      '/videos/1/locations/12',
      '/videos/201/locations/2012',
    ])
    assert.ok(await evaluate(`document.body.textContent.includes('Groups 201–202 of 202')`))
    // Removing the remaining last-page groups returns to page 2, rather than an empty page 3.
    await evaluate(
      `document.querySelector('#duplicate-location-2022').click(); document.querySelector('#duplicate-location-2032').click(); ${button('Delete selected (2)')}.click()`
    )
    await waitFor(`document.body.textContent.includes('Groups 101–200 of 200')`)
    assert.equal(await evaluate(`document.querySelector('[aria-current="page"]').textContent`), '2')
    assert.equal(await evaluate('document.querySelectorAll("fieldset").length'), 100)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 640,
      deviceScaleFactor: 1,
      mobile: false,
    })
    assert.ok(
      await evaluate(`(() => {
    const rect = document.querySelector('nav[aria-label="Duplicate video pages"]').getBoundingClientRect();
    return rect.left >= 0 && rect.right <= innerWidth && rect.bottom <= innerHeight;
  })()`)
    )
    await evaluate(`${button('Refresh')}.click()`)
    await waitFor(`document.querySelector('#duplicate-location-11')`)
    assert.equal(await evaluate(`document.querySelector('[aria-current="page"]').textContent`), '1')
    assert.equal(await evaluate('document.querySelectorAll("fieldset").length'), 100)
  }
)

test(
  'large duplicate groups scroll internally after ten locations and keep all copies selectable',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = [{ video_id: 50, size: 1024, duration_sec: 60,
    locations: Array.from({length: 25}, (_, i) => ({id: 5000 + i, directory_id: 1, path: '/videos/copy-' + i + '.mp4', enabled: true}))
  }]; document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); [...document.querySelectorAll('button')].find(b => b.textContent === 'Next').click()`
    )
    await waitFor(`document.querySelector('#duplicate-current-only')?.disabled === false`)
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-location-5024')`)
    // Wheel events over a short group must reach the outer list.
    const wheelPoint = await evaluate(`(() => {
      const row = document.querySelector('#duplicate-location-11').closest('label');
      const rect = row.getBoundingClientRect();
      const group = row.parentElement;
      return {x: rect.right - 20, y: rect.top + rect.height / 2,
        hasOverflow: group.scrollHeight > group.clientHeight};
    })()`)
    assert.equal(wheelPoint.hasOverflow, false)
    await command('Input.dispatchMouseEvent', {
      type: 'mouseWheel',
      x: wheelPoint.x,
      y: wheelPoint.y,
      deltaX: 0,
      deltaY: 160,
    })
    await waitFor(`document.querySelector('fieldset').parentElement.scrollTop > 0`)
    assert.equal(
      await evaluate(`document.body.textContent.includes('Find indexed fingerprint matches')`),
      false
    )
    for (const [width, height] of [
      [1280, 900],
      [390, 640],
    ]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: false,
      })
      assert.ok(
        await evaluate(`(() => {
          const list = document.querySelector('fieldset').parentElement;
          const title = document.querySelector('#directory-duplicates-title');
          const selection = document.querySelector('#duplicate-select-all').closest('label');
          const keep = [...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group');
          const summary = [...document.querySelectorAll('p')].find(p => p.textContent.includes('Found 3 duplicate groups'));
          const pagination = document.querySelector('nav[aria-label="Duplicate video pages"]');
          const fieldset = document.querySelector('fieldset');
          const header = fieldset.firstElementChild;
          if (fieldset.querySelector('legend') || getComputedStyle(fieldset).borderTopWidth !== '1px') return false;
          const groupNumber = header.firstElementChild.firstElementChild;
          const metadata = groupNumber.nextElementSibling;
          const headerRect = header.getBoundingClientRect();
          const paddingRight = parseFloat(getComputedStyle(header).paddingRight);
          if (Math.abs(metadata.getBoundingClientRect().right - (headerRect.right - paddingRight)) > 1) return false;
          const fixed = [title, selection, keep, summary, pagination];
          list.scrollTop = 0;
          const before = fixed.map(el => el.getBoundingClientRect().top);
          list.scrollTop = list.scrollHeight;
          return list.scrollTop > 0 && list.clientHeight > 0 &&
            fixed.every((el, index) => Math.abs(el.getBoundingClientRect().top - before[index]) < 1);
        })()`),
        'only the group list scrolls; summary, selection buttons and pagination stay fixed'
      )
      assert.ok(
        await evaluate(`(() => {
      const first = document.querySelector('#duplicate-location-5000').closest('label');
      const scroller = first.parentElement;
      return scroller.children.length === 25 && scroller.scrollHeight > scroller.clientHeight &&
        scroller.clientHeight <= first.getBoundingClientRect().height * 10 &&
        first.getBoundingClientRect().height <= 40 &&
        getComputedStyle(scroller).overflowY === 'auto' &&
        getComputedStyle(scroller).overscrollBehaviorY === 'auto';
    })()`),
        'compact rows remain within 40px while the group scrolls after ten locations'
      )
    }
    await evaluate(`document.querySelector('#duplicate-group-select-50').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      25
    )
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-5024').checked`), true)
    await evaluate(`document.querySelector('#duplicate-group-select-50').click()`)
    await evaluate(`document.querySelector('#duplicate-location-5024').focus()`)
    assert.ok(
      await evaluate(
        `document.querySelector('#duplicate-location-5024').closest('label').parentElement.scrollTop > 0`
      )
    )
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
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-5024').checked`), true)
    assert.ok(await evaluate(`document.body.textContent.includes('Delete selected (1)')`))
  }
)

test(
  'duplicate sorting applies before pagination, preserves selection and updates after deletion',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = Array.from({length: 101}, (_, index) => {
    const id = index + 3;
    return { video_id: id, size: 1024, duration_sec: id >= 102 ? 1 : 300 + id,
      locations: Array.from({length: id === 103 ? 5 : id === 102 ? 4 : 2}, (_, i) => ({
        id: id * 10 + i + 1, directory_id: 1, path: '/videos/' + id + '-' + i + '.mp4', enabled: true,
      })),
    };
  }); document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); [...document.querySelectorAll('button')].find(b => b.textContent === 'Next').click()`
    )
    await waitFor(`document.querySelector('#duplicate-current-only')?.disabled === false`)
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-sort')`)
    const firstIDs = () =>
      evaluate(
        `[...document.querySelectorAll('fieldset')].slice(0, 4).map(group => group.querySelector('input').id)`
      )
    const sortBy = async (value) => {
      await evaluate(`(() => {
      const select = document.querySelector('#duplicate-sort');
      select.focus(); select.value = '${value}'; select.dispatchEvent(new Event('change', {bubbles: true}));
    })()`)
      await waitFor(`document.querySelector('#duplicate-sort').value === '${value}'`)
    }
    assert.deepEqual(await firstIDs(), [
      'duplicate-location-11',
      'duplicate-location-21',
      'duplicate-location-31',
      'duplicate-location-41',
    ])
    await evaluate(
      `document.querySelector('#duplicate-location-12').click(); document.querySelector('button[aria-label="Last page"]').click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-1031')`)
    await evaluate(`document.querySelector('#duplicate-location-1031').click()`)
    await sortBy('duration')
    assert.equal(await evaluate(`document.querySelector('[aria-current="page"]').textContent`), '1')
    assert.deepEqual(await firstIDs(), [
      'duplicate-location-1021',
      'duplicate-location-1031',
      'duplicate-location-11',
      'duplicate-location-21',
    ])
    assert.ok(
      await evaluate(`(() => {
      const text = document.querySelector('fieldset').firstElementChild.textContent;
      return text.includes('1s') && !text.includes('0m');
    })()`)
    )
    assert.equal(await evaluate(`document.activeElement.id`), 'duplicate-sort')
    assert.equal(await evaluate(`document.querySelector('fieldset').parentElement.scrollTop`), 0)
    assert.ok(
      await evaluate(
        `document.querySelector('#duplicate-location-12').checked && document.querySelector('#duplicate-location-1031').checked`
      )
    )
    await sortBy('count')
    assert.deepEqual(await firstIDs(), [
      'duplicate-location-1031',
      'duplicate-location-1021',
      'duplicate-location-11',
      'duplicate-location-21',
    ])
    await sortBy('default')
    assert.deepEqual(await firstIDs(), [
      'duplicate-location-11',
      'duplicate-location-21',
      'duplicate-location-31',
      'duplicate-location-41',
    ])
    await sortBy('count')
    await evaluate(
      `window.confirmDelete = true; [...document.querySelectorAll('button')].find(b => b.textContent === 'Delete selected (2)').click()`
    )
    await waitFor(`document.body.textContent.includes('Deleted 2 files; 0 failed.')`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [
      '/videos/1/locations/12',
      '/videos/103/locations/1031',
    ])
    assert.deepEqual(await firstIDs(), [
      'duplicate-location-1021',
      'duplicate-location-1032',
      'duplicate-location-21',
      'duplicate-location-11',
    ])
  }
)

test(
  'other directories are opt-in for groups, counts, sorting and deletion',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = [
    {video_id: 3, size: 1024, duration_sec: 60, locations: [
      {id:31, directory_id:1, path:'/videos/a.mp4'}, {id:32, directory_id:1, path:'/videos/b.mp4'},
      {id:33, directory_id:2, path:'/backup/a.mp4'}, {id:34, directory_id:2, path:'/backup/b.mp4'},
      {id:35, directory_id:2, path:'/backup/c.mp4'},
    ]},
    {video_id: 4, size: 1024, duration_sec: 60, locations: [
      {id:41, directory_id:1, path:'/videos/c.mp4'}, {id:42, directory_id:1, path:'/videos/d.mp4'},
      {id:43, directory_id:1, path:'/videos/e.mp4'},
    ]},
  ]; document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); [...document.querySelectorAll('button')].find(b => b.textContent === 'Next').click()`
    )
    await waitFor(`document.querySelector('#duplicate-current-only')?.disabled === false`)
    assert.equal(await evaluate(`document.querySelector('#duplicate-current-only').checked`), true)
    assert.ok(
      await evaluate(`document.body.textContent.includes('Found 2 duplicate groups, 5 locations')`)
    )
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]')].map(el => el.id)`
      ),
      [
        'duplicate-location-31',
        'duplicate-location-32',
        'duplicate-location-41',
        'duplicate-location-42',
        'duplicate-location-43',
      ]
    )
    await evaluate(`document.querySelector('#duplicate-select-all').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      5
    )
    await evaluate(
      `const select = document.querySelector('#duplicate-sort'); select.value = 'count'; select.dispatchEvent(new Event('change', {bubbles: true}))`
    )
    assert.equal(
      await evaluate(`document.querySelector('fieldset input').id`),
      'duplicate-location-41'
    )
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      0
    )
    assert.ok(
      await evaluate(`document.body.textContent.includes('Found 4 duplicate groups, 14 locations')`)
    )
    assert.equal(
      await evaluate(`document.querySelector('fieldset input').id`),
      'duplicate-location-31'
    )
    assert.ok(await evaluate(`document.querySelector('#duplicate-location-33') !== null`))
    await evaluate(`document.querySelector('#duplicate-select-all').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      13
    )
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    assert.equal(
      await evaluate(`document.querySelectorAll('[id^="duplicate-location-"]:checked').length`),
      0
    )
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-33') === null`), true)
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group').click()`
    )
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      ),
      ['duplicate-location-42', 'duplicate-location-43', 'duplicate-location-32']
    )
    await evaluate(
      `window.confirmDelete = true; window.holdDelete = true; [...document.querySelectorAll('button')].find(b => b.textContent === 'Delete selected (3)').click()`
    )
    await waitFor('window.finishDelete')
    assert.equal(await evaluate(`document.querySelector('#duplicate-current-only').disabled`), true)
    await evaluate(`window.holdDelete = false; window.finishDelete()`)
    await waitFor(`document.body.textContent.includes('Deleted 3 files; 0 failed.')`)
    assert.deepEqual(await evaluate('window.deletedLocations'), [
      '/videos/3/locations/32',
      '/videos/4/locations/42',
      '/videos/4/locations/43',
    ])
    assert.equal(await evaluate(`document.querySelectorAll('fieldset').length`), 0)
    assert.ok(await evaluate(`document.body.textContent.includes('No duplicate videos found')`))
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-location-33')`)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-32') === null`), true)
    assert.ok(await evaluate(`document.querySelector('#duplicate-location-31') !== null`))
  }
)

test(
  'keep one uses the shortest filename within scope and keeps the first equal-length name',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = [
    {video_id: 3, size: 1024, duration_sec: 60, locations: [
      {id:31, directory_id:1, path:'/videos/a-very-long-parent-directory/x.mp4'},
      {id:32, directory_id:1, path:'/videos/long-name.mp4'},
      {id:33, directory_id:2, path:'/backup/z.m'},
      {id:34, directory_id:1, path:'/videos/a', missing:true},
    ]},
    {video_id: 4, size: 1024, duration_sec: 60, locations: [
      {id:41, directory_id:1, path:'/videos/甲乙.mp4'},
      {id:42, directory_id:1, path:'/videos/丙丁.mp4'},
    ]},
    {video_id: 5, size: 1024, duration_sec: 60, locations: [
      {id:51, directory_id:1, path:'/videos/😀.mp4'},
      {id:52, directory_id:1, path:'/videos/b.mp4'},
    ]},
  ]; document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); [...document.querySelectorAll('button')].find(b => b.textContent === 'Next').click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-31')`)
    const selectedIDs = () =>
      evaluate(
        `[...document.querySelectorAll('[id^="duplicate-location-"]:checked')].map(el => el.id)`
      )
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group').click()`
    )
    assert.deepEqual(await selectedIDs(), [
      'duplicate-location-32',
      'duplicate-location-42',
      'duplicate-location-52',
    ])
    await evaluate(`document.querySelector('#duplicate-current-only').click()`)
    await waitFor(`document.querySelector('#duplicate-location-33')`)
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group').click()`
    )
    assert.deepEqual(await selectedIDs(), [
      'duplicate-location-11',
      'duplicate-location-13',
      'duplicate-location-23',
      'duplicate-location-31',
      'duplicate-location-32',
      'duplicate-location-42',
      'duplicate-location-52',
    ])
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-33').checked`), false)
    assert.equal(await evaluate(`document.querySelector('#duplicate-location-34').checked`), false)
  }
)

test(
  'keep-one deletion stops a group when its retained file is unavailable while manual selection still works',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryDuplicates.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    await evaluate(`window.extraDuplicateGroups = [{video_id:3, size:1024, duration_sec:60, locations:[
    {id:31, directory_id:1, path:'/videos/a.mp4'},
    {id:32, directory_id:1, path:'/videos/long-b.mp4'},
    {id:33, directory_id:1, path:'/videos/long-c.mp4'},
  ]}, {video_id:4, size:1024, duration_sec:60, locations:[
    {id:41, directory_id:1, path:'/videos/d.mp4'},
    {id:42, directory_id:1, path:'/videos/long-e.mp4'},
  ]}]; document.querySelector('button[aria-label="Tools"]').click()`)
    await evaluate(
      `document.querySelector('#directory-process-duplicates').click(); [...document.querySelectorAll('button')].find(b => b.textContent === 'Next').click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-31')`)
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group').click()`
    )
    await evaluate(
      `window.confirmDelete = true; window.failRetainedId = '31'; [...document.querySelectorAll('button')].find(b => b.textContent === 'Delete selected (3)').click()`
    )
    await waitFor(`document.body.textContent.includes('Deleted 1 files; 2 failed.')`)
    assert.deepEqual(await evaluate('window.deleteRequests'), [
      { path: '/videos/3/locations/32', retainId: '31' },
      { path: '/videos/4/locations/42', retainId: '41' },
    ])
    assert.ok(
      await evaluate(
        `[31, 32, 33].every(id => document.querySelector('#duplicate-location-' + id) !== null)`
      )
    )
    assert.ok(await evaluate(`document.body.textContent.includes('Retained video is missing')`))
    assert.deepEqual(await evaluate('window.reconciledLocations'), ['loc:42'])
    // Explicitly selecting every copy overrides keep-one and retains the all-copies confirmation.
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Keep one per group').click()`
    )
    await evaluate(`document.querySelector('#duplicate-group-select-3').click()`)
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Delete selected (3)').click()`
    )
    await waitFor(`document.querySelector('#duplicate-location-31') === null`)
    assert.deepEqual(await evaluate('window.deleteRequests.slice(2)'), [
      { path: '/videos/3/locations/31', retainId: null },
      { path: '/videos/3/locations/32', retainId: null },
      { path: '/videos/3/locations/33', retainId: null },
    ])
    assert.ok(
      await evaluate(
        `window.confirmMessage.includes('All locations in the current scope of 1 groups')`
      )
    )
  }
)
