import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../helpers/browser.js'

test(
  'catalog searches and favorites have no chips or pins, including persisted state and history',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-catalog-no-pins-test',
    })
    await command('Page.enable')
    await command('Page.addScriptToEvaluateOnNewDocument', {
      source: `sessionStorage.setItem('javboss-filter-pins', JSON.stringify({state:{pinnedFilters:{
        'jav-list':{'jav-prefix':{javPrefix:'ABC'}},
        'jav-idol':{'jav-search':{javSearchTerm:'obsolete'},'favorite-group':{idolFavoriteGroupId:7}},
        'jav-studio':{'jav-search':{javSearchTerm:'obsolete'},'favorite-group':{studioFavoriteGroupId:7}},
        'jav-series':{'jav-search':{javSearchTerm:'obsolete'},'favorite-group':{seriesFavoriteGroupId:7}}
      }},version:0}));`,
    })
    for (const [tab, field] of [
      ['idol', 'idolFavoriteGroupId'],
      ['studio', 'studioFavoriteGroupId'],
      ['series', 'seriesFavoriteGroupId'],
    ]) {
      await command('Page.navigate', {
        url: `${origin}/tests/fixtures/app.html?view=jav&tab=${tab}&search=current&favorite_group_id=8`,
      })
      await waitFor(
        `window.testStore?.getState().navigationReady && window.testStore.getState().javTab==='${tab}'`
      )
      assert.equal(await evaluate('window.testStore.getState().javSearchTerm'), 'current')
      assert.equal(await evaluate(`window.testStore.getState().${field}`), 8)
      assert.equal(await evaluate(`document.querySelectorAll('.filter-chip').length`), 0)
      assert.deepEqual(await evaluate('window.testStore.getState().pinnedFilters'), {
        'jav-list': { 'jav-prefix': { javPrefix: 'ABC' } },
      })
      await evaluate(`window.testStore.getState().updateQuery({javSearchTerm:'next',${field}:9})`)
      await waitFor(`new URLSearchParams(location.search).get('search')==='next'`)
      assert.equal(
        await evaluate(`new URLSearchParams(location.search).get('favorite_group_id')`),
        '9'
      )
      assert.equal(await evaluate(`document.querySelectorAll('.filter-chip').length`), 0)
      assert.equal(await evaluate(`document.title.includes('Search: next')`), true)
      await evaluate('history.back()')
      await waitFor(
        `window.testStore.getState().javSearchTerm==='current' && window.testStore.getState().${field}===8`
      )
      await reloadPage()
      await waitFor('window.testStore?.getState().navigationReady')
      assert.equal(await evaluate('window.testStore.getState().javSearchTerm'), 'current')
      assert.equal(await evaluate(`window.testStore.getState().${field}`), 8)
      assert.equal(await evaluate(`document.querySelectorAll('.filter-chip').length`), 0)
      assert.deepEqual(await evaluate('window.appErrors'), [])
    }
  }
)

test(
  'favorite chips support pinning, clear, history, reload and deletion in the JAV list',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-favorite-pin-test',
      plugins: [
        {
          name: 'favorite-chip-catalog',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace(
              'createRoot(document',
              `;
        const fixtureFetch=window.fetch;
        const groups=Object.fromEntries(['jav','idol','studio','series'].map(type=>[type,[{id:7,name:'Group '+type,count:1},{id:8,name:'Other '+type,count:1}]]));
        window.fetch=(input,init)=>{
          const url=new URL(input,location.origin);
          const match=url.pathname.match(/^\\/jav\\/(jav|idol|studio|series)-favorite-groups(?:\\/(\\d+))?$/);
          if(!match) return fixtureFetch(input,init);
          if(init?.method==='DELETE') groups[match[1]]=groups[match[1]].filter(group=>group.id!==Number(match[2]));
          return Promise.resolve(Response.json({items:groups[match[1]]}));
        };
        createRoot(document`
            )
          },
        },
      ],
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
    const cases = [['JAV', 'jav', 'list', 'javFavoriteGroupId']]
    for (const [label, type, tab, field] of cases) {
      await waitFor(`document.querySelector('aside button[aria-label="${label}"]')`)
      await evaluate(`document.querySelector('aside button[aria-label="${label}"]').click()`)
      await waitFor(
        `window.testStore.getState().javTab==='${tab}' && document.querySelector('.favorite-menu-trigger')`
      )
      await evaluate(`document.querySelector('.favorite-menu-trigger').click()`)
      const group = `[...document.querySelectorAll('[role="dialog"] a')].find(a=>a.textContent.trim()==='Group ${type}')`
      await waitFor(group)
      await evaluate(`${group}.click()`)
      const chip = `document.querySelector('button[aria-label="Pin filter Favorite group: Group ${type}"]')`
      const remove = `document.querySelector('button[aria-label="Remove filter Favorite group: Group ${type}"]')`
      await waitFor(chip)
      assert.equal(await evaluate(`window.testStore.getState().${field}`), 7)
      const length = await evaluate('history.length')
      await evaluate(`${chip}.click()`)
      await waitFor(`${chip}.getAttribute('aria-pressed')==='true'`)
      assert.equal(await evaluate('history.length'), length)
      assert.equal(await evaluate(`Boolean(${remove})`), false)
      await evaluate(`document.querySelector('.favorite-menu-trigger').click()`)
      const other = `[...document.querySelectorAll('[role="dialog"] a')].find(a=>a.textContent.trim()==='Other ${type}')`
      await waitFor(other)
      assert.equal(
        await evaluate(`new URL(${other}.href).searchParams.get('favorite_group_id')`),
        '7'
      )
      await evaluate(`document.querySelector('.favorite-menu-trigger').click()`)
      await evaluate(`window.testStore.getState().setJavSearchTerm('test')`)
      await waitFor(`new URLSearchParams(location.search).get('search')==='test'`)
      await evaluate(
        `[...document.querySelectorAll('.filter-clear-button')].find(button=>button.textContent==='Clear').click()`
      )
      await waitFor(`!window.testStore.getState().javSearchTerm`)
      assert.equal(await evaluate(`window.testStore.getState().${field}`), 7)
      await evaluate(`${chip}.click()`)
      await waitFor(remove)
      await evaluate(`${remove}.click()`)
      await waitFor(`window.testStore.getState().${field}===null`)
      await evaluate('history.back()')
      await waitFor(`${chip}?.getAttribute('aria-pressed')==='false'`)
      await evaluate('history.back()')
      await waitFor(`${chip}?.getAttribute('aria-pressed')==='true'`)
      await reloadPage()
      await waitFor(`${chip}?.getAttribute('aria-pressed')==='true'`)
      await evaluate(
        `window.testStore.setState(state=>({favoriteGroupsByType:{...state.favoriteGroupsByType,'${type}':[{id:7,name:'Renamed',count:1}]}}))`
      )
      await waitFor(
        `document.querySelector('button[aria-label="Pin filter Favorite group: Renamed"][aria-pressed="true"]')`
      )
      assert.equal(
        await evaluate(`new URLSearchParams(location.search).get('favorite_group_id')`),
        '7'
      )
      await evaluate(`window.testStore.getState().deleteFavoriteGroup('${type}',7)`)
      await waitFor(
        `window.testStore.getState().${field}===null && !new URLSearchParams(location.search).has('favorite_group_id')`
      )
      await evaluate('history.back()')
      await waitFor(
        `!new URLSearchParams(location.search).has('favorite_group_id') && !window.testStore.getState().pinnedFilters['jav-${tab}']?.['favorite-group']`
      )
      await reloadPage()
      await waitFor(`window.testStore?.getState().navigationReady`)
      assert.equal(await evaluate(`window.testStore.getState().${field}`), null)
    }
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
