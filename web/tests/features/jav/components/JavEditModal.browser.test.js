import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'JAV editor keeps original names for selected idols, scraped tags and tag options',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    await waitFor(edit)
    await evaluate(`window.testStore.setState(state => ({
      config: { ...state.config, jav_tag_show_simplified: 'true', jav_idol_prefer_chinese_name: 'true' },
      javItems: state.javItems.map(item => ({
        ...item,
        idols: [{ id: 8, name: 'Original Name', chinese_name: '中文名' }]
      })),
      javTagOptions: [
        { id: 1, provider: 1, name: '剧情', original_name: '劇情', simplified_name: '剧情' },
        { id: 2, provider: 1, name: '紀錄片', simplified_name: '纪录片' }
      ],
      loadJavTags: async () => {}
    }))`)
    await evaluate(`${edit}.click()`)
    const add = `document.querySelector('[aria-label="Add scraped tag"]')`
    await waitFor(add)
    const selected = (name) =>
      `document.querySelector('[aria-label="Edit JAV info"] [aria-label="Remove ${name}"]')?.previousElementSibling.textContent`
    assert.equal(await evaluate(selected('Original Name')), 'Original Name')
    await evaluate(`${add}.click()`)
    const options = `document.querySelectorAll('div:has(> input[placeholder="Search or enter a scraped tag"]) + div button > span:first-child')`
    await waitFor(`${options}.length === 2`)
    assert.deepEqual(await evaluate(`[...${options}].map(node => node.textContent)`), [
      '劇情',
      '紀錄片',
    ])
    await evaluate(`${options}[0].click()`)
    await waitFor(`${selected('劇情')} === '劇情'`)
  }
)

test(
  'JAV deletion confirms scope, supports retry, disables duplicate actions and clears detail and selection',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javDetailNavigation.html?view=jav`,
    })
    await waitFor(`document.querySelector('.jav-card button')`)
    await evaluate(`document.querySelector('.jav-card button').click()`)
    const detail = `document.querySelector('[aria-labelledby="jav-detail-title-1"]')`
    await waitFor(detail)
    await evaluate(`{
      window.deleteRequests = 0;
      window.allowDelete = false;
      window.deleteFailure = true;
      window.confirm = (message) => { window.deleteMessage = message; return window.allowDelete; };
      const originalFetch = window.fetch;
      window.fetch = (input, init) => {
        if (init?.method === 'DELETE') {
          window.deleteRequests++;
          window.deletePath = new URL(input, location.origin).pathname;
          if (window.deleteFailure) return Promise.resolve(Response.json({error_en: 'Deletion failed'}, {status: 500}));
          return new Promise(resolve => { window.finishDelete = () => resolve(Response.json({status:'ok', video_ids:[7]})); });
        }
        const path = new URL(input, location.origin).pathname;
        if (path === '/jav') return Promise.resolve(Response.json({items:[],total:0}));
        if (path === '/videos') return Promise.resolve(Response.json({items:[{id:8}], total:1}));
        if (['/jav/studios/options','/jav/series/options','/jav/idols/options'].includes(path)) return Promise.resolve(Response.json({items:[],total:0}));
        if (path === '/jav/tags') return Promise.resolve(Response.json([]));
        return originalFetch(input, init);
      };
      const refresh = () => Promise.resolve();
      window.testStore.setState({
        videos:[{id:7},{id:8}],total:2,javTotal:1,
        selectedVideoIds:new Set(['7:10','8:11']),
        selectedVideoMeta:{'7:10':{video_id:7},'8:11':{video_id:8}},
        loadJavs:refresh,loadVideos:refresh,loadJavTags:refresh,loadTags:refresh,
        loadJavIdols:refresh,loadJavStudios:refresh,loadJavSeries:refresh,loadJavFavoriteGroups:refresh
      });
      [...${detail}.querySelectorAll('button')].find(b => b.textContent === 'Edit').click();
    }`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const deleteButton = `[...${modal}.querySelectorAll('button')].find(b => b.textContent === 'Delete')`
    await waitFor(modal)
    await evaluate(`${deleteButton}.click()`)
    assert.equal(await evaluate('window.deleteRequests'), 0)
    assert.equal(
      await evaluate('window.deleteMessage'),
      'Delete videos for “ABC-001”? Video files, video screenshots and related video records will be deleted.'
    )
    await evaluate(`window.allowDelete = true; ${deleteButton}.click()`)
    await waitFor(`${modal}.textContent.includes('Deletion failed')`)
    assert.ok(await evaluate(`Boolean(${detail})`))
    await evaluate(`window.deleteFailure = false; ${deleteButton}.click()`)
    await waitFor('window.finishDelete')
    assert.equal(
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(b => b.textContent === 'Deleting...').disabled`
      ),
      true
    )
    assert.equal(
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(b => b.textContent === 'Save').disabled`
      ),
      true
    )
    await evaluate('window.finishDelete()')
    await waitFor(`!${modal} && !${detail}`)
    assert.equal(await evaluate('window.deleteRequests'), 2)
    assert.deepEqual(await evaluate('window.testStore.getState().javItems'), [])
    assert.deepEqual(await evaluate('window.testStore.getState().videos.map(v => v.id)'), [8])
    assert.deepEqual(await evaluate('[...window.testStore.getState().selectedVideoIds]'), ['8:11'])
    assert.deepEqual(await evaluate('window.testStore.getState().javVideoDeletions[1]'), [7])
    assert.equal(await evaluate('window.deletePath'), '/jav/items/1/videos')
    await evaluate('history.forward()')
    await waitFor(detail)
    assert.equal(await evaluate('window.cachedDetail.code'), 'ABC-001')
    assert.deepEqual(await evaluate('window.cachedDetail.videos'), [])
  }
)

for (const fromDetail of [false, true]) {
  test(
    `deleting from ${fromDetail ? 'details' : 'a card'} reconciles the loaded range without losing scroll`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
      await waitFor(`document.querySelector('.jav-card')`)
      await evaluate(`{
        window.javListRequests = [];
        window.javRows = Array.from({length: 80}, (_, i) => ({id: i + 1, code: 'ABC-' + (i + 1), title: 'Work ' + (i + 1), videos: [], tags: [], idols: []}));
        const originalFetch = window.fetch;
        window.fetch = (input, init = {}) => {
          const url = new URL(input, location.origin);
          if (init.method === 'DELETE' && url.pathname.endsWith('/videos')) {
            const id = Number(url.pathname.split('/')[3]);
            window.javRows = window.javRows.filter(item => item.id !== id);
            return Promise.resolve(Response.json({video_ids: []}));
          }
          if (url.pathname === '/jav') {
            const limit = Number(url.searchParams.get('limit'));
            const offset = Number(url.searchParams.get('offset'));
            window.javListRequests.push({limit, offset});
            return Promise.resolve(Response.json({items: window.javRows.slice(offset, offset + limit), total: window.javRows.length}));
          }
          return originalFetch(input, init);
        };
        window.confirm = () => true;
        // The fixed scroll offset and fully visible card selection use landscape geometry.
        window.testStore.setState(state => ({
          javGridColumns: 3,
          config: {...state.config, jav_card_portrait: false},
        }));
      }`)
      await evaluate(
        `window.listLoad = window.testStore.getState().loadJavs({force: true}); void 0`
      )
      await waitFor(
        `window.testStore.getState().javItems.length === 24 && !window.testStore.getState().javLoading`
      )
      await evaluate(`window.moreLoad = window.testStore.getState().loadMoreJavs(); void 0`)
      await waitFor(`document.querySelectorAll('.jav-card').length === 48`)
      await evaluate(
        `window.testStore.getState().setWaterfallModes(modes => ({...modes, jav: true}))`
      )
      await evaluate(`window.scrollTo(0, 1800)`)
      await waitFor(`window.scrollY === 1800`)
      await evaluate(`{
        window.beforeDeleteScroll = window.scrollY;
        const card = [...document.querySelectorAll('.jav-card')].find(card => {
          const rect = card.getBoundingClientRect();
          return rect.top >= 0 && rect.bottom < window.innerHeight;
        });
        card.querySelector(${fromDetail ? "'button'" : '\'[aria-label="Edit JAV"]\''}).click();
      }`)
      if (fromDetail) {
        const detail = `document.querySelector('[role="dialog"][aria-labelledby^="jav-detail-title-"]')`
        await waitFor(detail)
        await evaluate(
          `[...${detail}.querySelectorAll('button')].find(button => button.textContent === 'Edit').click()`
        )
      }
      const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
      await waitFor(modal)
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(button => button.textContent === 'Delete').click()`
      )
      await waitFor(
        `window.testStore.getState().javItems.length === 47 && !${modal} && !location.search.includes('jav_detail=')`
      )
      assert.equal(await evaluate('window.testStore.getState().javLoading'), false)
      assert.equal(await evaluate(`document.querySelectorAll('.jav-card').length`), 47)
      await waitFor('!window.testStore.getState().javLoadingMore')
      assert.equal(await evaluate('window.javListRequests.length'), 3)
      assert.deepEqual(await evaluate('window.javListRequests.at(-1)'), { limit: 47, offset: 0 })
      assert.ok(Math.abs(await evaluate('window.scrollY - window.beforeDeleteScroll')) <= 2)
      await waitFor(`window.testStore.getState().javTotal === 79`)
      assert.equal(await evaluate(`document.querySelectorAll('.jav-card').length`), 47)
      assert.ok(Math.abs(await evaluate('window.scrollY - window.beforeDeleteScroll')) <= 2)
      // Continue from the reconciled 47 rows.
      await evaluate('window.moreLoad = window.testStore.getState().loadMoreJavs(); void 0')
      await waitFor('window.testStore.getState().javItems.length === 71')
      assert.deepEqual(await evaluate('window.javListRequests.at(-1)'), { limit: 24, offset: 47 })
      assert.equal(
        await evaluate('new Set(window.testStore.getState().javItems.map(item => item.id)).size'),
        71
      )
      assert.ok(Math.abs(await evaluate('window.scrollY - window.beforeDeleteScroll')) <= 2)
      // An explicit refresh still reloads a single page.
      await evaluate(
        'window.beforeRefreshRequestCount = window.javListRequests.length; window.revisitLoad = window.testStore.getState().loadJavs({force:true}); void 0'
      )
      await waitFor(
        '!window.testStore.getState().javLoading && window.testStore.getState().javItems.length >= 24'
      )
      // The shorter refreshed grid can immediately trigger another waterfall
      // page at this scroll position. Inspect the explicit refresh request.
      assert.deepEqual(await evaluate('window.javListRequests[window.beforeRefreshRequestCount]'), {
        limit: 24,
        offset: 0,
      })
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  )
}

test(
  'JAV editor replaces studio and series and supports searching both series names',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setFocusEmulationEnabled', { enabled: true })
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javDetailNavigation.html?view=jav`,
    })
    await waitFor(`document.querySelector('[aria-label="Edit JAV"]')`)
    await evaluate(`{
      window.testStore.setState({
        config: {jav_series_translation_enabled:'true', jav_title_translation_enabled:'false'},
        loadJavTags: () => Promise.resolve(),
      });
      const originalFetch = window.fetch;
      window.fetch = (input, init = {}) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/jav/series/options') return Promise.resolve(Response.json({items:[
          {id:3,name:'Test series',zh_name:'当前系列'},
          {id:4,name:'Untranslated series',zh_name:''},
          {id:5,name:'Rainy day',zh_name:'雨天系列'},
        ],total:3}));
        if (path === '/jav/studios/options') return Promise.resolve(Response.json({items:[{id:6,name:'Other studio'}],total:1}));
        if (path === '/jav/idols/options') return Promise.resolve(Response.json({items:[],total:0}));
        if (path === '/jav/tags') return Promise.resolve(Response.json([]));
        if (path === '/jav/items/1' && init.method === 'PUT') {
          window.savedPayload = JSON.parse(init.body);
          return Promise.resolve(Response.json({id:1,...window.savedPayload}));
        }
        return originalFetch(input, init);
      };
      document.querySelector('[aria-label="Edit JAV"]').click();
    }`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const picker = `${modal}.querySelectorAll('[aria-haspopup="listbox"]')[1]`
    await waitFor(`${modal} && ${picker}?.textContent.includes('当前系列') && !${picker}.disabled`)
    const studio = `${modal}.querySelectorAll('[aria-haspopup="listbox"]')[0]`
    const search = `${modal}.querySelector('input[placeholder="Search or enter a studio"]')`
    await waitFor(`${studio}.textContent === 'ExistingTest studio'`)
    await evaluate(`${studio}.click()`)
    await waitFor(`document.activeElement === ${search}`)
    await command('Input.insertText', { text: 'cancelled' })
    await waitFor(`${search}.value === 'cancelled'`)
    await command('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape' })
    await waitFor(
      `!${search} && document.activeElement === ${studio} && ${studio}.textContent.includes('Test studio')`
    )
    await evaluate(`${studio}.click()`)
    await waitFor(`document.activeElement === ${search} && ${search}.value === ''`)
    await evaluate(
      `[...${modal}.querySelectorAll('[role="option"]')].find(node => node.textContent === 'Other studio').click()`
    )
    await waitFor(`${studio}.textContent.includes('Other studio')`)
    await evaluate(`${picker}.click()`)
    await waitFor(`document.querySelectorAll('[role="option"]').length === 4`)
    assert.deepEqual(
      await evaluate(
        `[...document.querySelectorAll('[role="option"]')].map(node => node.textContent)`
      ),
      ['No series', '当前系列', 'Untranslated series', '雨天系列']
    )
    await evaluate(`window.searchSeries = value => {
      const input = document.querySelector('input[placeholder="Search or enter a series"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, value);
      input.dispatchEvent(new Event('input', {bubbles:true}));
    }`)
    for (const search of ['雨天', 'Rainy']) {
      await evaluate(`window.searchSeries(${JSON.stringify(search)})`)
      await waitFor(`document.querySelectorAll('[role="option"]').length === 2`)
      assert.equal(
        await evaluate(
          `[...document.querySelectorAll('[role="option"]')].some(node => node.textContent === '雨天系列')`
        ),
        true
      )
    }
    await evaluate(
      `window.testStore.setState({config:{...window.testStore.getState().config,jav_series_translation_enabled:'false'}})`
    )
    await waitFor(`${picker}.textContent.includes('Test series')`)
    assert.equal(
      await evaluate(
        `[...document.querySelectorAll('[role="option"]')].some(node => node.textContent === 'Rainy day')`
      ),
      true
    )
    await evaluate(
      `window.testStore.setState({config:{...window.testStore.getState().config,jav_series_translation_enabled:'true'}})`
    )
    await waitFor(
      `[...document.querySelectorAll('[role="option"]')].some(node => node.textContent === '雨天系列')`
    )
    await evaluate(
      `[...document.querySelectorAll('[role="option"]')].find(node => node.textContent === '雨天系列').click()`
    )
    await waitFor(
      `${picker}.textContent.includes('雨天系列') && !document.querySelector('[role="listbox"]')`
    )
    await evaluate(
      `[...${modal}.querySelectorAll('button')].find(button => button.textContent === 'Save').click()`
    )
    await waitFor('window.savedPayload')
    assert.equal(await evaluate('window.savedPayload.studio_id'), 6)
    assert.equal(await evaluate('window.savedPayload.series_id'), 5)
  }
)

test(
  'JAV editor stages all five kinds of options until save while the separate custom tag editor creates immediately',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    await waitFor(edit)
    await evaluate(`{
      window.testStore.setState({
        javTagOptions: [{id: 7, name: 'Personal', provider: 3}],
        loadJavTags: async () => {}
      })
      window.writes = []
      const originalFetch = window.fetch
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname
        if (path.startsWith('/jav/') && ['POST','PUT'].includes(init.method)) {
          window.writes.push({path, body: JSON.parse(init.body)})
          if (path === '/jav/tags') return Response.json({id: 99, name: 'Quick', provider: 3})
        }
        if (path === '/jav/idols/options') return Response.json({items:[{id: 8,name:'Known',aliases:['Alias']}],total:1})
        return originalFetch(input,init)
      }
    }`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const button = (label) =>
      `[...${modal}.querySelectorAll('button')].find(b => b.textContent === '${label}')`
    const picker = (i) => `${modal}.querySelectorAll('[aria-haspopup="listbox"]')[${i}]`
    const add = (label) => `${modal}.querySelector('[aria-label="Add ${label}"]')`
    const remove = (label) => `${modal}.querySelector('[aria-label="Remove ${label}"]')`
    const enter = async (field, name, clickCreate = false) => {
      const input = `document.querySelector('input[placeholder="Search or enter ${field}"]')`
      await waitFor(`${input} && !${input}.disabled`)
      await evaluate(`{
        const input = ${input}
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, ${JSON.stringify(name)})
        input.dispatchEvent(new Event('input', {bubbles:true}))
      }`)
      if (clickCreate) await evaluate(`${button('Create “' + name + '”')}.click()`)
      else
        await evaluate(
          `${input}.dispatchEvent(new KeyboardEvent('keydown', {key:'Enter', bubbles:true, cancelable:true}))`
        )
    }
    const open = async () => {
      await evaluate(`${edit}.click()`)
      await waitFor(`${modal} && !${picker(0)}.disabled`)
    }
    await open()
    await evaluate(`${add('custom tag')}.click()`)
    await enter('a custom tag', 'Discard')
    await waitFor(remove('Discard'))
    await evaluate(`${button('Cancel')}.click()`)
    await waitFor(`!${modal}`)
    await open()
    assert.equal(await evaluate(`${modal}.textContent.includes('Discard')`), false)
    await evaluate(`${picker(0)}.click()`)
    await enter('a studio', 'Studio', true)
    await waitFor(`${picker(0)}.textContent === 'NewStudio'`)
    await evaluate(`${picker(1)}.click()`)
    await enter('a series', 'Series')
    await waitFor(`${picker(1)}.textContent === 'NewSeries'`)
    await evaluate(`${add('idol')}.click()`)
    await enter('an idol name', 'Alias')
    await waitFor(`${remove('Known')}?.parentElement.textContent.includes('Existing')`)
    await enter('an idol name', 'Actress')
    await evaluate(`${add('scraped tag')}.click()`)
    await enter('a scraped tag', 'Scraped')
    await evaluate(`${add('custom tag')}.click()`)
    await enter('a custom tag', 'personal')
    await enter('a custom tag', 'Removed')
    await evaluate(`${remove('Removed')}.click()`)
    await enter('a custom tag', 'Custom')
    for (const name of ['Actress', 'Scraped', 'Custom']) {
      assert.ok(await evaluate(`${remove(name)}.parentElement.textContent.includes('New')`))
    }
    assert.deepEqual(await evaluate('window.writes'), [])
    await evaluate(`${button('Save')}.click()`)
    await waitFor(`!${modal}`)
    const writes = await evaluate('window.writes')
    assert.equal(writes.length, 1)
    assert.equal(writes[0].path, '/jav/items/1')
    const body = writes[0].body
    assert.equal(body.studio_name, 'Studio')
    assert.equal(body.series_name, 'Series')
    assert.deepEqual(body.idol_ids, [8])
    assert.deepEqual(body.idol_names, ['Actress'])
    assert.deepEqual(body.scraped_tag_names, ['Scraped'])
    assert.deepEqual(body.tag_ids, [7])
    assert.deepEqual(body.tag_names, ['Custom'])

    await evaluate(`document.querySelector('.jav-card [aria-label="Edit custom tags"]').click()`)
    await enter('a new custom tag', 'Quick')
    const quick = `document.querySelector('[aria-label="Remove Quick"]')`
    await waitFor(quick)
    assert.equal(await evaluate(`${quick}.parentElement.textContent`), 'Quick')
    assert.deepEqual(await evaluate('window.writes.slice(1)'), [
      { path: '/jav/tags', body: { name: 'Quick' } },
    ])
  }
)

test(
  'movie type is editable without the assistant and can be reset to unknown',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const select = `${modal}.querySelector('select')`
    await waitFor(edit)
    await evaluate(`{
      window.types = []
      const originalFetch = window.fetch
      window.fetch = (input, init = {}) => {
        if (init.method === 'PUT' && new URL(input, location.origin).pathname === '/jav/items/1') {
          window.types.push(JSON.parse(init.body).is_uncensored)
        }
        return originalFetch(input, init)
      }
    }`)
    for (const [initial, next] of [
      ['', 'true'],
      ['true', 'false'],
      ['false', ''],
    ]) {
      await evaluate(`${edit}.click()`)
      await waitFor(`${modal} && ${select}`)
      assert.deepEqual(await evaluate(`[...${select}.options].map(option => option.text)`), [
        'Uncensored',
        'Censored',
        'Unknown',
      ])
      assert.equal(await evaluate(`${select}.value`), initial)
      await evaluate(
        `${select}.value = '${next}'; ${select}.dispatchEvent(new Event('change', {bubbles:true}))`
      )
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(button => button.textContent === 'Save').click()`
      )
      await waitFor(`!${modal}`)
    }
    assert.deepEqual(await evaluate('window.types.map(value => String(value))'), [
      'true',
      'false',
      'null',
    ])
  }
)

for (const matches of [true, false]) {
  test(
    `saving a JAV edit immediately ${matches ? 'updates' : 'removes'} the card before list refresh`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
      const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
      const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
      await waitFor(edit)
      await evaluate(`{
        const originalFetch = window.fetch
        window.fetch = async (input, init = {}) => {
          const url = new URL(input, location.origin)
          if (url.pathname === '/jav' && window.savedItem) {
            window.filterAfterSave = url.searchParams.get('movie_type')
            return new Promise(resolve => {
              const items = ${matches} ? [window.savedItem] : []
              window.finishRefresh = () => resolve(Response.json({items, total: items.length}))
            })
          }
          if (url.pathname === '/jav/items/1' && init.method === 'PUT') {
            window.saveFilter = url.searchParams.get('movie_type')
            window.savedItem = await (await originalFetch(input, init)).json()
            return Response.json({...window.savedItem, matches_filter: ${matches}})
          }
          return originalFetch(input, init)
        }
        window.testStore.getState().updateQuery({javMovieType: 'unknown'})
      }`)
      await waitFor(
        `window.testStore.getState().javMovieType === 'unknown' && !window.testStore.getState().javLoading && ${edit}`
      )
      await evaluate(`window.originalCard = document.querySelector('.jav-card'); ${edit}.click()`)
      await waitFor(modal)
      await evaluate(`{
        const title = document.querySelector('#jav-title-1')
        Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(title, 'Updated title')
        title.dispatchEvent(new Event('input', {bubbles:true}))
        if (!${matches}) {
          const select = ${modal}.querySelector('select')
          select.value = 'false'
          select.dispatchEvent(new Event('change', {bubbles:true}))
        }
      }`)
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(b => b.textContent === 'Save').click()`
      )
      await waitFor(`window.finishRefresh && !${modal}`)
      assert.equal(await evaluate('window.saveFilter'), 'unknown')
      assert.equal(await evaluate('window.filterAfterSave'), 'unknown')
      assert.equal(await evaluate('window.testStore.getState().javLoading'), false)
      assert.equal(await evaluate('window.testStore.getState().javLoadingMore'), false)
      assert.equal(await evaluate('window.testStore.getState().javTotal'), matches ? 1 : 0)
      assert.equal(await evaluate('window.originalCard.isConnected'), matches)
      if (matches) assert.match(await evaluate('window.originalCard.textContent'), /Updated title/)
      else assert.equal(await evaluate('window.savedItem.is_uncensored'), false)
      await evaluate('window.finishRefresh()')
    }
  )
}

test(
  'JAV add pickers stay open inside and dismiss on the blank part of their own row',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    await waitFor(edit)
    await evaluate(`${edit}.click()`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    await waitFor(`${modal} && !${modal}.querySelector('[aria-haspopup="listbox"]').disabled`)
    const clickAt = async (position) => {
      const point = await evaluate(position)
      for (const type of ['mousePressed', 'mouseReleased']) {
        await command('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 })
      }
    }
    for (const name of ['idol', 'scraped tag', 'custom tag']) {
      const add = `${modal}.querySelector('[aria-label="Add ${name}"]')`
      await evaluate(`${add}.scrollIntoView({block:'center'})`)
      await clickAt(`(() => {
        const rect = ${add}.getBoundingClientRect()
        return {x:rect.left+10,y:rect.top+10}
      })()`)
      const input = `${modal}.querySelector('input[placeholder^="Search or enter"]')`
      await waitFor(`${input} && !${input}.disabled`)
      await clickAt(`(() => {
        const rect = ${input}.getBoundingClientRect()
        return {x:rect.left+12,y:rect.top+8}
      })()`)
      assert.ok(await evaluate(`document.activeElement === ${input}`))
      await clickAt(`(() => {
        const rect = ${modal}.getBoundingClientRect()
        return {x:rect.right-48,y:${add}.getBoundingClientRect().top+10}
      })()`)
      await waitFor(`!${input} && ${add}.getAttribute('aria-expanded') === 'false'`)
    }
  }
)

test(
  'JAV editor reads option counts only for the open add picker',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=jav` })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    await waitFor(edit)
    // A closed Popper has no DOM even when the parent eagerly builds every option.
    await evaluate(`{
      window.reads = new Set()
      const original = window.fetch
      window.fetch = async (input, init) => {
        if (new URL(input, location.origin).pathname !== '/jav/idols/options') return original(input, init)
        const response = Response.json({})
        response.json = async () => ({total:1,items:[
          {id:901,name:'Idol',get work_count(){window.reads.add('idol');return 1}}
        ]})
        return response
      }
      window.testStore.setState({
        loadJavTags: async () => {},
        javTagOptions: [
          {id:902,provider:1,name:'Scraped',get count(){window.reads.add('scraped tag');return 1}},
          {id:903,provider:3,name:'Custom',get count(){window.reads.add('custom tag');return 1}}
        ]
      })
      ${edit}.click()
    }`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    await waitFor(`${modal} && !${modal}.querySelector('[aria-haspopup="listbox"]').disabled`)
    await evaluate(`${modal}.querySelector('textarea').focus(); window.reads.clear()`)
    await command('Input.insertText', { text: 'edited' })
    await waitFor(`${modal}.querySelector('textarea').value.includes('edited')`)
    assert.deepEqual(await evaluate('[...window.reads]'), [])
    for (const name of ['idol', 'scraped tag', 'custom tag']) {
      await evaluate(
        `window.reads.clear(); ${modal}.querySelector('[aria-label="Add ${name}"]').click()`
      )
      await waitFor(`window.reads.has('${name}')`)
      assert.deepEqual(await evaluate('[...window.reads]'), [name])
    }
  }
)
