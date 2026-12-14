import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'studio rebuild requires confirmation and sends a single request',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-studio-rebuild',
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html' })
    const settings = `[...document.querySelectorAll('button')].find(b=>/^(设置|Settings)$/.test(b.textContent.trim()) || /^(设置|Settings)$/.test(b.getAttribute('aria-label')))`
    const tools = `[...document.querySelectorAll('aside button')].find(b=>/^(工具|Tools)/.test(b.textContent.trim()))`
    const rebuild = `[...document.querySelectorAll('button')].find(b=>/^(重建片商数据|Rebuild studios)$/.test(b.textContent.trim()))`
    const calls = `window.requests.filter(r=>r.url==='/jav/studios/rebuild')`
    await waitFor('!!' + settings)
    await evaluate(settings + '.click()')
    await waitFor('!!' + tools)
    await evaluate(tools + '.click()')
    await waitFor('!!' + rebuild)
    await evaluate(`window.confirm=()=>false; ${rebuild}.click()`)
    assert.equal(await evaluate(calls + '.length'), 0)
    await evaluate(`window.confirm=()=>true; ${rebuild}.click()`)
    await waitFor(`/已清空片商数据|Studio data cleared/.test(document.body.innerText)`)
    assert.deepEqual(await evaluate(calls), [{ url: '/jav/studios/rebuild', method: 'POST' }])
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
