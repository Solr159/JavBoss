import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'work presets save committed filters, replace pins once, and support history and management',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-filter-presets-test',
    })
    await command('Emulation.setDeviceMetricsOverride', {
      width: 375,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Page.navigate', {
      url:
        origin +
        '/tests/fixtures/app.html?view=jav&search=first&favorite_rating_min=4&favorite_rating_max=5&page=2',
    })
    await waitFor(
      `document.querySelector('button[aria-label="Edit filters"]') && window.testStore.getState().navigationReady`
    )
    await evaluate(`{
    const original=window.fetch
    window.saved=[]
    window.fetch=async (path, options={})=>{
      if(!path.startsWith('/jav/filter-presets')) return original(path,options)
      if(options.method==='POST') saved.push({id:1,...JSON.parse(options.body)})
      if(options.method==='PATCH') Object.assign(saved[0],JSON.parse(options.body))
      if(options.method==='DELETE') saved.shift()
      return Response.json({items:saved,tags:{},idols:{},groups:{},series:{},studios:{}})
    }
    window.button=(name)=>[...document.querySelectorAll('button,[role=menuitem]')].find(el=>(el.getAttribute('aria-label') || el.textContent.trim())===name)
    window.typeText=(input,text)=>{
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,text)
      input.dispatchEvent(new Event('input',{bubbles:true}))
    }
    window.panel=()=>document.querySelector('[role=dialog][aria-label="Quick filters"]')
  }`)
    const click = async (text) => {
      await waitFor(`button('${text}') && !button('${text}').disabled`)
      await evaluate(`button('${text}').click()`)
    }
    const manage = async (name, action) => {
      const selector = `document.querySelector('button[aria-label="Manage filter ${name}"]')`
      await waitFor(selector)
      await evaluate(`${selector}.click()`)
      await click(action)
    }
    const saveName = async (name) => {
      await waitFor('document.querySelector("form[role=dialog] input")')
      await evaluate(`typeText(document.querySelector('form[role=dialog] input'), '${name}')`)
      await click('Save')
      await waitFor(`panel()?.querySelector('a')?.textContent.includes('${name}')`)
    }
    const search = `document.querySelector('.filter-search input')`
    assert.equal(await evaluate("button('Quick filters').textContent.trim()"), '')
    assert.equal(
      await evaluate(`button('Quick filters').getBoundingClientRect().right <=
        document.querySelector('[aria-label="Active filters"]').getBoundingClientRect().left`),
      true
    )
    await evaluate(`typeText(${search},'draft')`)
    const original = await evaluate('location.href')
    await click('Quick filters')
    await click('Save current')
    await click('Save')
    const labels = ['Search: first', 'Favorite rating: 4–5']
    const chips = `[...panel().querySelectorAll('a span[title]')].map(el => el.textContent)`
    await waitFor(`panel()?.querySelector('a')`)
    assert.deepEqual(await evaluate(chips), labels)
    assert.equal(await evaluate('panel().scrollWidth <= panel().clientWidth'), true)
    assert.equal(await evaluate('saved[0].name'), '')
    assert.equal(await evaluate('location.href'), original)
    assert.equal(await evaluate(`${search}.value`), 'draft')
    assert.equal(await evaluate('saved[0].filters.search'), 'first')
    assert.deepEqual(await evaluate('saved[0].filters.favorite_ratings'), [4, 4.5, 5])
    assert.equal(await evaluate('panel().querySelector("a").ariaCurrent'), 'true')
    await manage(labels.join(' · '), 'Rename')
    await waitFor('document.querySelector("form[role=dialog] input")?.value === ""')
    await saveName('New name')
    assert.deepEqual(await evaluate(chips), labels)
    await evaluate(
      `testStore.getState().updateQuery({javSearchTerm:'second',javTags:[11],javFavoriteRatingEnabled:false,javRandomSeed:42})`
    )
    await waitFor('!panel() && location.search.includes("second")')
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1440,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await evaluate(`testStore.getState().toggleFilterPin('jav-tag-11')`)
    await click('Quick filters')
    await waitFor('panel()?.querySelector("a")')
    await waitFor(`(() => {
      const trigger = button('Quick filters').getBoundingClientRect()
      const dropdown = panel().getBoundingClientRect()
      return dropdown.top >= trigger.bottom &&
        Math.abs(dropdown.left + dropdown.width / 2 - trigger.left - trigger.width / 2) < 1
    })()`)
    const link = new URL(await evaluate('panel().querySelector("a").href'))
    assert.equal(link.searchParams.get('reset_filters'), '1')
    assert.equal(link.searchParams.has('tag_ids'), false)
    assert.equal(link.searchParams.get('page'), '1')
    const length = await evaluate('history.length')
    await evaluate('panel().querySelector("a").click()')
    await waitFor(
      `!panel() && ${search}.value==='first' && location.search.includes('favorite_rating_min=4')`
    )
    assert.equal(await evaluate('history.length'), length + 1)
    assert.deepEqual(await evaluate('testStore.getState().javTags'), [])
    assert.equal(await evaluate('testStore.getState().javRandomMode'), false)
    assert.deepEqual(await evaluate("testStore.getState().pinnedFilters['jav-list']"), {})
    await evaluate('history.back()')
    await waitFor(
      `testStore.getState().pinnedFilters['jav-list']?.['jav-tag-11'] && ${search}.value==='second'`
    )
    await click('Quick filters')
    await manage('New name', 'Replace with current filters')
    await click('Replace')
    await waitFor(
      `saved[0].filters.search==='second' && panel()?.textContent.includes('Unavailable')`
    )
    await evaluate(`panel().querySelector('li button').click()`)
    await waitFor("button('Apply remaining filters')")
    assert.equal(await evaluate('testStore.getState().javTags.length'), 1)
    await click('Apply remaining filters')
    await waitFor('!panel() && !testStore.getState().javTags.length')
    assert.deepEqual(await evaluate('saved[0].filters.tag_ids'), [11])
    await click('Quick filters')
    await manage('New name', 'Delete')
    await waitFor('document.querySelector("form[role=dialog] button[type=submit]")')
    await evaluate('document.querySelector("form[role=dialog] button[type=submit]").click()')
    await waitFor('!saved.length && !panel().querySelector("li")')
    assert.equal(await evaluate('testStore.getState().javSearchTerm'), 'second')
    await evaluate("testStore.getState().updateQuery({ javSearchTerm: '' })")
    await waitFor(`!panel() && !document.querySelector('[aria-label="Active filters"]')`)
    await click('Quick filters')
    await waitFor("panel() && button('Save current')?.disabled")
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
