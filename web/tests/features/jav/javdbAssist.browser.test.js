import assert from 'node:assert/strict'
import test from 'node:test'
import { cp, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'
import { chromePath } from '../../helpers/chrome.js'

for (const { invalidateBridge = false, slowResources = false } of [
  {},
  { invalidateBridge: true },
  { slowResources: true },
])
  test(
    `the real extension follows the app mirror${invalidateBridge ? ' after bridge invalidation without refreshing JavBoss' : ''}${slowResources ? ' without waiting for stalled cover images' : ''}`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const extensionDir = await mkdtemp(path.join(os.tmpdir(), 'javboss-assist-test-'))
      t.after(() => rm(extensionDir, { recursive: true, force: true }))
      const source = fileURLToPath(new URL('../../../../browser-extension/', import.meta.url))
      await cp(source, extensionDir, {
        recursive: true,
        filter: (entry) => !entry.includes(`${path.sep}tests`),
      })
      const bridgePath = path.join(extensionDir, 'bridge.js')
      // Model a stale iframe while leaving the installed extension available.
      // The replacement iframe gets a fresh, working runtime context.
      await writeFile(
        bridgePath,
        (await readFile(bridgePath, 'utf8')) +
          `
      const originalSendMessage = chrome.runtime.sendMessage.bind(chrome.runtime);
      let invalidated = false;
      chrome.runtime.sendMessage = (...args) => {
        if (invalidated) throw new Error('Extension context invalidated.');
        return originalSendMessage(...args);
      };
      window.addEventListener('message', event => {
        if (event.source === window.parent && event.data?.type === 'JAVBOSS_TEST_INVALIDATE') {
          invalidated = true;
        }
      });
    `
      )
      const manifestPath = path.join(extensionDir, 'manifest.json')
      const manifest = JSON.parse(await readFile(manifestPath, 'utf8'))
      // Grant the local fixture and a conflicting plugin mirror at install time.
      // The production manifest continues to request custom hosts only when needed.
      manifest.host_permissions.push('http://127.0.0.1/*', 'https://extension.example/*')
      await writeFile(manifestPath, JSON.stringify(manifest))
      const visited = []
      const { origin, command, evaluate, waitFor } = await openBrowser(t, {
        cacheDir: 'node_modules/.vite-javdb-assist-test',
        chromeArgs: [`--load-extension=${extensionDir}`],
        plugins: [
          {
            name: 'local-javdb',
            configureServer(server) {
              server.middlewares.use((request, response, next) => {
                const url = new URL(request.url, 'http://localhost')
                if (url.pathname === '/slow-cover') {
                  response.writeHead(200, { 'Content-Type': 'image/png' })
                  response.flushHeaders()
                  t.after(() => response.destroy())
                  return
                }
                if (!['/search', '/v/test-movie'].includes(url.pathname)) return next()
                visited.push(url.pathname)
                response.setHeader('Content-Type', 'text/html')
                response.end(
                  url.pathname === '/search'
                    ? `<!doctype html><html><body><div class="movie-list"><div class="item"><a href="/v/test-movie"><div class="video-title"><strong>ABC-123</strong></div></a></div></div>${slowResources ? '<img src="/slow-cover">' : ''}</body></html>`
                    : '<!doctype html><html><body>Movie details</body></html>'
                )
              })
            },
          },
        ],
      })
      const { result: browserVersion } = await command('Browser.getVersion')
      try {
        const navigation = await command('Page.navigate', {
          url: 'chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/popup.html',
        })
        assert.ok(
          !navigation.error && !navigation.result?.errorText,
          `Could not open the extension popup: ${JSON.stringify(navigation)}`
        )
        await waitFor(
          `typeof JavBossSettings !== 'undefined' && !document.querySelector('#ownership-enabled').disabled`
        )
      } catch (error) {
        throw new Error(
          `${error.message}\nBrowser: ${browserVersion.product}; executable: ${chromePath}. ` +
            'Extension tests require Chrome for Testing or Chromium with --load-extension support; set CHROME_BIN accordingly.',
          { cause: error }
        )
      }
      await evaluate(
        `chrome.storage.local.set({'javboss:metadata-mirrors': {javdb: 'https://extension.example'}})`
      )
      await command('Page.navigate', { url: `${origin}/tests/fixtures/externalLinkSettings.html` })
      await waitFor(
        `document.querySelector('[data-category="censored"] a[aria-label="Open in JavDB"]')`
      )
      await evaluate(`(async () => {
      window.assist = await import('/src/utils/javdb.js');
      const {defaultExternalLinks} = await import('/src/features/jav/externalLinks.js');
      const config = defaultExternalLinks();
      config.sites.find(site => site.id === 'javdb').mirror = location.origin;
      window.testStore.setState({config: {jav_external_links: JSON.stringify(config)}});
    })()`)
      await waitFor('window.assist.isJavBossExtensionReady()')
      const selector = `document.querySelector('[data-category="censored"] a[aria-label="Open in JavDB"]')`
      await waitFor(`${selector}.href.startsWith(location.origin)`)
      if (invalidateBridge) {
        await evaluate(`window.bridgeEvents = []; window.addEventListener('message', event => window.bridgeEvents.push(event.data));
        window.originalBridge = document.querySelector('iframe[src$="/bridge.html"]');
        window.originalBridge.contentWindow.postMessage({type: 'JAVBOSS_TEST_INVALIDATE'}, 'chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn')`)
        await evaluate('new Promise(resolve => setTimeout(resolve, 500))')
      }
      await evaluate(`${selector}.click()`)
      if (invalidateBridge)
        await waitFor(
          `document.querySelector('iframe[src$="/bridge.html"]') !== window.originalBridge`
        )

      let target
      for (let attempt = 0; attempt < 100; attempt++) {
        const { result } = await command('Target.getTargets')
        target = result.targetInfos.find((tab) => tab.url === `${origin}/v/test-movie`)
        if (target) break
        await new Promise((resolve) => setTimeout(resolve, 50))
      }
      assert.ok(
        target,
        `the configured HTTP mirror must reach the movie details page: ${JSON.stringify({ visited, targets: (await command('Target.getTargets')).result.targetInfos, events: await evaluate('window.bridgeEvents') })}`
      )
      assert.deepEqual(visited, ['/search', '/v/test-movie'])
      const { result } = await command('Target.getTargets')
      assert.ok(!result.targetInfos.some((tab) => tab.url.startsWith('https://extension.example')))
    }
  )
