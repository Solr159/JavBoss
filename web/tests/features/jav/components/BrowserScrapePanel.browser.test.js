import assert from 'node:assert/strict'
import test from 'node:test'
import { execFileSync } from 'node:child_process'
import { createHash, X509Certificate } from 'node:crypto'
import { createServer } from 'node:https'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { browserUnavailable, openBrowser } from '../../../helpers/browser.js'

test(
  'the assistant fills a JAV edit draft through a local JavBus fixture and only persists on save',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const dir = await mkdtemp(path.join(os.tmpdir(), 'javboss-edit-assist-'))
    t.after(() => rm(dir, { recursive: true, force: true }))
    const extension = fileURLToPath(new URL('../../../../../browser-extension/', import.meta.url))
    const key = path.join(dir, 'key.pem')
    const cert = path.join(dir, 'cert.pem')
    execFileSync(
      'openssl',
      [
        'req',
        '-x509',
        '-newkey',
        'rsa:2048',
        '-nodes',
        '-subj',
        '/CN=www.javbus.com',
        '-days',
        '1',
        '-keyout',
        key,
        '-out',
        cert,
      ],
      { stdio: 'ignore' }
    )
    // Trust only this test server's short-lived certificate in the isolated Chrome profile.
    const certificate = await readFile(cert)
    const publicKey = new X509Certificate(certificate).publicKey.export({
      type: 'spki',
      format: 'der',
    })
    const fingerprint = createHash('sha256').update(publicKey).digest('base64')
    let sourceCode = 'ABC-001'
    const site = createServer({ key: await readFile(key), cert: certificate }, (req, res) => {
      if (req.url !== '/ABC-001') return res.writeHead(404).end()
      res.setHeader('Content-Type', 'text/html; charset=utf-8')
      res.setHeader('Cache-Control', 'no-store')
      res.end(`<!doctype html><meta property="og:image" content="/cover.jpg">
        <h3>${sourceCode} Imported title</h3>
        <p><span>ID</span>${sourceCode}</p>
        <p><span>Release date</span>2024-03-05</p>
        <p><span>Duration</span>108 min</p>
        <p><span>Label</span>New Studio</p>
        <p><span>Series</span>New Series</p>
        <span class="genre"><a>剧情</a><a>New tag</a></span>
        <a href="/star/1">Alias</a><a href="/star/2">New actor</a>
        <script>
          new MutationObserver((_, observer) => {
            const fill = document.getElementById('javboss-browser-scrape-fill-button')
            if (fill) {
              observer.disconnect()
              fill.click()
            }
          }).observe(document.documentElement, {childList: true, subtree: true})
        </script>`)
    })
    await new Promise((resolve) => site.listen(0, '127.0.0.1', resolve))
    t.after(() => site.close())
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-edit-assist-test',
      chromeArgs: [
        `--load-extension=${extension}`,
        `--host-resolver-rules=MAP www.javbus.com 127.0.0.1:${site.address().port}`,
        '--no-proxy-server',
        `--ignore-certificate-errors-spki-list=${fingerprint}`,
      ],
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=jav' })
    const edit = `document.querySelector('.jav-card [aria-label="Edit JAV"]')`
    await waitFor(edit)
    await evaluate(`(() => {
      const fetch = window.fetch
      window.writes = []
      window.fetch = (url, init = {}) => {
        if (init.method === 'PUT') window.writes.push(JSON.parse(init.body))
        return fetch(url, init)
      }
      window.testStore.setState(state => ({
        javItems: state.javItems.map(item => ({
          ...item,
          idols: [{id: 5, name: 'Known', aliases: ['Alias']}],
          tags: [{id: 7, name: 'Custom', provider: 3}]
        })),
        javTagOptions: [{id: 6, name: '劇情', simplified_name: '剧情', provider: 1}],
        loadJavTags: async () => {}
      }))
    })()`)
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    const button = (label) =>
      `[...${modal}.querySelectorAll('button')].find(b=>b.textContent==='${label}')`
    const title = `document.querySelector('#jav-title-1').value`
    const launch = async () => {
      await evaluate(`${edit}.click()`)
      await waitFor(`${modal} && ${button('Open JavBus')}?.disabled === false`)
      await evaluate(`${button('Open JavBus')}.click()`)
    }
    await launch()
    await waitFor(`${title} === 'Imported title'`)
    await waitFor(`${modal}.querySelector('[aria-label="Remove New actor"]')`)
    assert.deepEqual(await evaluate('window.writes'), [])
    await evaluate(`${button('Cancel')}.click()`)
    await waitFor(`!${modal}`)
    sourceCode = 'DIFFERENT-123'
    await launch()
    await waitFor(button('Apply metadata'))
    assert.equal(await evaluate(title), 'Test JAV')
    await evaluate(`${button('Apply metadata')}.click()`)
    await waitFor(`${title} === 'Imported title'`)
    await evaluate(`${button('Save')}.click()`)
    await waitFor('window.writes.length===1')
    assert.deepEqual(await evaluate('window.writes[0]'), {
      title: 'Imported title',
      release_date: '2024-03-05',
      duration_min: 108,
      cover_url: 'https://www.javbus.com/cover.jpg',
      is_uncensored: false,
      studio_name: 'New Studio',
      series_name: 'New Series',
      idol_ids: [5],
      idol_names: ['New actor'],
      tag_ids: [7],
      scraped_tag_ids: [6],
      scraped_tag_names: ['New tag'],
    })

    // The same panel must still populate the video manual scrape form.
    await command('Page.navigate', {
      url: origin + '/tests/fixtures/formFields.html?dialog=scrape',
    })
    const manual = `document.querySelector('input[value="manual"]')`
    await waitFor(manual)
    await evaluate(`${manual}.click()`)
    await waitFor(`document.body.textContent.includes('JavBoss Assistant connected')`)
    const state = `document.querySelector('[aria-label="Scrape Settings"] select')`
    assert.equal(await evaluate(`${state}.selectedOptions[0].text`), 'Unknown')
    assert.equal(await evaluate(`${state}.required`), false)
    await evaluate(
      `[...document.querySelectorAll('button')].find(b => b.textContent === 'Open JavBus').click()`
    )
    await waitFor(
      `document.querySelector('input[placeholder="IPX-001"]').value === 'DIFFERENT-123'`
    )
    assert.equal(
      await evaluate(`document.querySelector('input[type="text"][required]').value`),
      'Imported title'
    )
    assert.equal(await evaluate(`document.querySelector('input[type="date"]').value`), '2024-03-05')
    assert.equal(await evaluate(`${state}.value`), 'false')
    const submit = `[...document.querySelectorAll('button')].find(b => b.textContent === 'Manual Scrape')`
    for (const value of [false, true, null]) {
      await evaluate(`
        window.manualSubmission = undefined
        ${state}.value = '${value ?? ''}'
        ${state}.dispatchEvent(new Event('change', {bubbles:true}))
      `)
      assert.equal(await evaluate(`${submit}.disabled`), false)
      await evaluate(`${submit}.click()`)
      const payload = await evaluate('window.manualSubmission')
      assert.equal(payload.is_uncensored, value)
    }
  }
)

test(
  'manual scrape shows setup instructions immediately and enables links when the assistant replies',
  { skip: browserUnavailable, timeout: 30000 },
  async (t) => {
    const extension = fileURLToPath(new URL('../../../../../browser-extension/', import.meta.url))
    const { origin, command, evaluate, waitFor } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-jav-edit-assist-test',
      chromeArgs: [`--load-extension=${extension}`],
    })
    await command('Page.navigate', {
      url: origin + '/tests/fixtures/formFields.html?dialog=scrape',
    })
    const manual = `document.querySelector('input[value="manual"]')`
    await waitFor(manual)
    // Hold the extension's real replies to check the initial state.
    await evaluate(`{
      window.holdReady = event => {
        if (event.data?.type !== 'JAVBOSS_EXTENSION_READY') return
        event.stopImmediatePropagation()
        window.delayedReady = event
      }
      window.addEventListener('message', window.holdReady, true)
      ${manual}.click()
    }`)
    const messages = `[...document.querySelectorAll('[role="status"]')].map(node => node.textContent)`
    const buttons = `[...document.querySelectorAll('button')].filter(b => b.textContent.startsWith('Open '))`
    const setupHint = `document.body.textContent.includes('Install and enable JavBoss Assistant')`
    assert.ok(await evaluate(setupHint))
    assert.deepEqual(await evaluate(messages), ['Not connected to JavBoss Assistant'])
    assert.equal(await evaluate(`${buttons}.length`), 4)
    assert.ok(await evaluate(`${buttons}.every(b => b.disabled)`))
    await evaluate(`${buttons}[0].click()`)
    await waitFor('window.delayedReady')
    assert.deepEqual(await evaluate(messages), ['Not connected to JavBoss Assistant'])
    await evaluate(`{
      window.removeEventListener('message', window.holdReady, true)
      window.dispatchEvent(new MessageEvent('message', window.delayedReady))
    }`)
    await waitFor(`${buttons}.every(b => !b.disabled)`)
    assert.equal(await evaluate(setupHint), false)
    assert.deepEqual(await evaluate(messages), ['JavBoss Assistant connected'])
    assert.ok(await evaluate(`document.body.textContent.includes('Follow a link below')`))
  }
)

test(
  'JAV editor hides the assistant panel without the extension',
  { skip: browserUnavailable, timeout: 30000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/formFields.html?dialog=jav' })
    const modal = `document.querySelector('[aria-label="Edit JAV info"]')`
    await waitFor(modal)
    assert.equal(await evaluate(`${modal}.textContent.includes('JavBoss Assistant')`), false)
    assert.equal(await evaluate(`${modal}.textContent.includes('Open JavBus')`), false)
  }
)
