import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'stop scan supports retry, stays busy until actual exit, and allows a later manual scan',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    const settings = `document.querySelector('aside button[aria-label="Settings"]')`
    await waitFor(`${settings} && window.testStore.getState().config.video_page_size`)
    await evaluate(`{
      window.scanDirectory = {
        id: 1, path: '/cloud', enabled: true, cloud_scan_mode: true,
        work_status: 'scanning', is_scanning: true, scanned_file_count: 5,
      };
      window.stopRequests = 0;
      window.startRequests = 0;
      const originalFetch = window.fetch;
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/directories/1/scan/stop' && init.method === 'POST') {
          window.stopRequests++;
          if (window.stopRequests === 1) {
            await new Promise(resolve => { window.releaseStopRequest = resolve; });
            return Response.json({ error_en: 'Stop failed' }, { status: 500 });
          }
          window.scanDirectory.work_status = 'stopping';
          return Response.json({ work_status: 'stopping' }, { status: 202 });
        }
        if (path === '/directories/1/scan' && init.method === 'POST') {
          window.startRequests++;
          window.scanOptions=JSON.parse(init.body);
          window.scanDirectory.work_status = 'scanning';
          window.scanDirectory.is_scanning = true;
          return Response.json({ work_status: 'scanning' }, { status: 202 });
        }
        if (path === '/directories') return Response.json([window.scanDirectory]);
        return originalFetch(input, init);
      };
      window.testStore.setState(s => ({ config: { ...s.config, runtime_os: 'linux' } }));
      ${settings}.click();
    }`)
    const modal = `document.querySelector('[aria-labelledby="global-settings-title"]')`
    const stop = `${modal}.querySelector('button[aria-label="Stop scan"]')`
    const stopping = `${modal}.querySelector('button[aria-label="Stopping..."]')`
    const start = `${modal}.querySelector('button[aria-label^="Start scan"]')`
    await waitFor(stop)
    const text = await evaluate(`${modal}.textContent`)
    assert.match(text, /Status: Scanning and scraping/)
    assert.match(text, /Scraped videos/)
    const taskPlacement = `(() => {
      const settings = ${modal}.querySelector('button[aria-label="Edit scan settings"]').getBoundingClientRect()
      const tasks = [...${modal}.querySelectorAll('button')].find(b => b.textContent === 'Scrape tasks').getBoundingClientRect()
      return tasks.left > settings.right && tasks.top < settings.bottom && tasks.bottom > settings.top && tasks.right <= innerWidth
    })()`
    for (const width of [1280, 375]) {
      await command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 800,
        deviceScaleFactor: 1,
        mobile: false,
      })
      await waitFor(taskPlacement)
    }
    await command('Emulation.clearDeviceMetricsOverride')
    await evaluate(`${stop}.click()`)
    await waitFor(`${stopping}?.disabled && window.releaseStopRequest`)
    assert.equal(await evaluate(`Boolean(${start})`), false)
    await evaluate(`${stopping}.click()`)
    assert.equal(await evaluate('window.stopRequests'), 1)
    await evaluate('window.releaseStopRequest()')
    await waitFor(`${stop} && ${modal}.textContent.includes('Stop failed')`)
    await evaluate(`${stop}.click()`)
    await waitFor(`window.stopRequests === 2 && ${stopping}?.disabled`)
    await evaluate('window.testStore.getState().loadDirectories()')
    await waitFor(`${stopping}?.disabled`)
    assert.equal(await evaluate(`${modal}.textContent.includes('Status: Stopping...')`), true)
    assert.equal(await evaluate(`Boolean(${start})`), false)
    await evaluate(`(async () => {
      window.scanDirectory.work_status = 'idle';
      window.scanDirectory.is_scanning = false;
      await window.testStore.getState().loadDirectories();
    })()`)
    await waitFor(`${start} && !${start}.disabled && !${stopping}`)
    await evaluate(`${start}.click()`)
    const prompt = `document.querySelector('[aria-labelledby="directory-manual-scan-title"]')`
    const checkbox = `${prompt}?.querySelector('input[name="skip_existing_enrichment"]')`
    const submit = `${prompt}.querySelector('button[type="submit"]')`
    await waitFor(checkbox)
    assert.equal(await evaluate(`${checkbox}.checked`), false)
    await evaluate(`${checkbox}.click(); ${prompt}.querySelector('button[type="button"]').click()`)
    await waitFor(`!${prompt}`)
    assert.equal(await evaluate('window.startRequests'), 0)
    await evaluate(`${start}.click()`)
    await waitFor(checkbox)
    assert.equal(await evaluate(`${checkbox}.checked`), false)
    await evaluate(`${checkbox}.click(); ${submit}.click()`)
    await waitFor(`window.startRequests === 1 && ${stop}`)
    assert.deepEqual(await evaluate('window.scanOptions'), { skip_existing_enrichment: true })
    await evaluate(
      `window.scanDirectory.work_status='idle'; window.scanDirectory.is_scanning=false; window.testStore.getState().loadDirectories()`
    )
    await waitFor(start)
    await evaluate(`${start}.click()`)
    await waitFor(checkbox)
    assert.equal(await evaluate(`${checkbox}.checked`), false)
    await evaluate(`${submit}.click()`)
    await waitFor(`window.startRequests === 2 && ${stop}`)
    assert.deepEqual(await evaluate('window.scanOptions'), { skip_existing_enrichment: false })
  }
)
