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
    const rebuild = `[...document.querySelectorAll('button')].find(b=>/^(重置片商数据|Reset studio data)$/.test(b.textContent.trim()))`
    const calls = `window.requests.filter(r=>r.url==='/jav/studios/rebuild')`
    await waitFor('!!' + settings)
    await evaluate(settings + '.click()')
    await waitFor('!!' + tools)
    await evaluate(tools + '.click()')
    const maintenance = `[...document.querySelectorAll('button')].find(b=>/^(数据维护|Data Maintenance)$/.test(b.textContent.trim()))`
    const runtime = `[...document.querySelectorAll('button')].find(b=>/^(运行工具|Runtime Tools)$/.test(b.textContent.trim()))`
    const ffmpeg = `[...document.querySelectorAll('h4')].find(h=>h.textContent==='FFmpeg')`
    await waitFor('!!' + maintenance)
    assert.equal(await evaluate(ffmpeg + '.checkVisibility()'), true)
    assert.equal(await evaluate(rebuild + '.checkVisibility()'), false)
    await evaluate(runtime + '.focus()')
    const translation = `[...document.querySelectorAll('[role="tab"]')].find(b=>/^(AI 翻译|AI Translation)$/.test(b.textContent.trim()))`
    for (const nextTab of [translation, maintenance]) {
      for (const type of ['keyDown', 'keyUp']) {
        await command('Input.dispatchKeyEvent', { type, key: 'ArrowRight', code: 'ArrowRight' })
      }
      await waitFor(nextTab + ".getAttribute('aria-selected') === 'true'")
    }
    await waitFor(rebuild + '.checkVisibility()')
    assert.equal(await evaluate(ffmpeg + '.checkVisibility()'), false)
    const dialog = `document.querySelector('[role="dialog"][aria-labelledby="studio-reset-title"]')`
    const cancel = `[...${dialog}.querySelectorAll('button')].find(b=>/^(取消|Cancel)$/.test(b.textContent))`
    const confirm = `[...${dialog}.querySelectorAll('button')].find(b=>/^(确认重置|Confirm reset)$/.test(b.textContent))`
    await evaluate(rebuild + '.click()')
    await waitFor(dialog)
    await waitFor(`${dialog}.contains(document.activeElement)`)
    await evaluate(cancel + '.click()')
    await waitFor('!' + dialog)
    assert.equal(await evaluate(calls + '.length'), 0)
    await evaluate(rebuild + '.click()')
    await waitFor(dialog)
    await command('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape' })
    await command('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Escape', code: 'Escape' })
    await waitFor('!' + dialog)
    assert.equal(await evaluate(calls + '.length'), 0)
    await evaluate(rebuild + '.click()')
    await waitFor(dialog)
    await evaluate(confirm + '.click()')
    await waitFor('!' + dialog)
    await waitFor(`/已清空片商数据|Studio data cleared/.test(document.body.innerText)`)
    assert.deepEqual(await evaluate(calls), [{ url: '/jav/studios/rebuild', method: 'POST' }])
    await evaluate(runtime + '.click()')
    await waitFor(ffmpeg + '.checkVisibility()')
    assert.equal(await evaluate(rebuild + '.checkVisibility()'), false)
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
