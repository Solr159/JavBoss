import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'sidebar reuses unchanged rows while keeping links and names current',
  {
    skip: browserUnavailable,
    timeout: 60000,
  },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-idol-sidebar-rendering-test',
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/javIdolSidebarRendering.html` })
    const row = (id) => `document.querySelector('a[title="Idol ${id}"]')`
    await waitFor(`document.querySelectorAll('.jav-idol-sidebar-item').length === 120`)
    await evaluate('window.sidebarLinkBuilds = []')
    await evaluate(`${row(2)}.click()`)
    await waitFor(`${row(2)}.getAttribute('aria-current') === 'true'`)
    assert.deepEqual(
      await evaluate('[...new Set(window.sidebarLinkBuilds)].sort((a,b) => a-b)'),
      [1, 2]
    )
    assert.ok(
      await evaluate('window.sidebarLinkBuilds.length <= 4'),
      'StrictMode may render each changed row twice'
    )

    await evaluate('window.sidebarLinkBuilds = []; window.testStore.setState({ javLoading: true })')
    await waitFor(`document.querySelector('section').getAttribute('aria-busy') === 'true'`)
    await evaluate('window.testStore.setState({ javLoading: false })')
    await waitFor(`document.querySelector('section').getAttribute('aria-busy') === 'false'`)
    await evaluate(`(() => {
    const input = document.querySelector('input[type="search"]');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Draft');
    input.dispatchEvent(new Event('input', { bubbles: true }));
  })()`)
    await waitFor(`document.querySelector('input[type="search"]').value === 'Draft'`)
    assert.deepEqual(
      await evaluate('window.sidebarLinkBuilds'),
      [],
      'loading and search drafts do not rebuild rows'
    )

    await evaluate(
      `window.testStore.getState().updateQuery({ javTags: [7], javSearchTerm: 'current', javPage: 5, javTempSort: 'title' })`
    )
    await waitFor(`new URL(${row(3)}.href).searchParams.get('tag_ids') === '7'`)
    assert.deepEqual(
      await evaluate(`(() => {
    const params = new URL(${row(3)}.href).searchParams;
    return [params.get('search'), params.get('page'), params.get('idol_ids')];
  })()`),
      ['current', '1', '3']
    )
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-idol-2')`)
    await waitFor(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').includes('2')`)
    assert.deepEqual(
      await evaluate(`new URL(${row(3)}.href).searchParams.get('idol_ids').split(',').sort()`),
      ['2', '3']
    )
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-idol-2')`)
    await waitFor(`new URL(${row(3)}.href).searchParams.get('idol_ids') === '3'`)

    await evaluate(
      `window.testStore.setState({ config: { jav_idol_prefer_chinese_name: 'true' } })`
    )
    await waitFor(`document.querySelector('a[title="Chinese 3"]')`)
    assert.equal(await evaluate(`document.querySelectorAll('.jav-idol-sidebar-item').length`), 120)
  }
)
