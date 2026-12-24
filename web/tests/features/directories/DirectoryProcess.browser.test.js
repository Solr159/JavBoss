import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'directory tools preserve attachment and NFO choices before running',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/directoryCleanup.html` })
    await waitFor(`document.querySelector('button[aria-label="Tools"]')`)
    const modal = `document.querySelector('[aria-labelledby="directory-tools-title"]')`
    const button = (label) =>
      `[...${modal}.querySelectorAll('button')].find(b => b.textContent === ${JSON.stringify(label)})`
    const overwrite = `document.querySelector('#directory-process-overwrite-nfo')`
    const attachments = `document.querySelector('#directory-process-move-attachments')`
    const generate = `document.querySelector('#directory-process-generate-sidecar')`
    const fanart = `document.querySelector('#directory-process-export-fanart')`
    const folder = `document.querySelector('#directory-process-target-folder')`
    const setFolder = async (value) => {
      await evaluate(`
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(${folder}, ${JSON.stringify(value)});
        ${folder}.dispatchEvent(new Event('input', { bubbles: true }));
      `)
    }
    for (const [mode, layout, optIn, targetFolder, exportFanart, moveAttachments = true] of [
      ['sidecar', 'prefix', false, 'JAV', false],
      ['sidecar', 'prefix', false, 'JAV', true],
      ['sidecar', 'prefix', true, 'JAV', false],
      ['organize', 'code', false, '媒体库', false, false],
      ['organize_with_sidecar', 'idol', true, 'My Videos', true, false],
      ['organize_with_sidecar', 'code', false, 'JAV', false],
      ['organize', 'prefix', false, '', false],
    ]) {
      const tool = mode === 'sidecar' ? 'sidecar' : 'organize'
      const selectedTool = `document.querySelector('#directory-process-${tool}')`
      const before = await evaluate('window.cleanupRequests.length')
      await evaluate(`document.querySelector('button[aria-label="Tools"]').click()`)
      await waitFor(modal)
      assert.equal(
        await evaluate(
          `document.querySelector('#directory-process-organize_with_sidecar') === null`
        ),
        true
      )
      await evaluate(`${selectedTool}.click()`)
      assert.equal(
        await evaluate(`${modal}.querySelector('[name="directory-process-layout"]') === null`),
        true
      )
      assert.equal(await evaluate(`${overwrite} === null`), true)
      assert.equal(await evaluate(`${fanart} === null`), true)
      assert.equal(await evaluate(`${folder} === null`), true)
      assert.equal(await evaluate(`${button('Run')} === undefined`), true)
      await evaluate(`${button('Next')}.click()`)
      await waitFor(`${button('Run')}`)
      assert.equal(await evaluate('window.cleanupRequests.length'), before)
      assert.equal(
        await evaluate(`${modal}.textContent.includes('Important notes')`),
        mode !== 'sidecar'
      )
      if (mode === 'sidecar') {
        assert.equal(await evaluate(`${generate} === null`), true)
        assert.equal(await evaluate(`${attachments} === null`), true)
        assert.equal(await evaluate(`${folder} === null`), true)
        assert.equal(
          await evaluate(`${modal}.querySelector('[name="directory-process-layout"]') === null`),
          true
        )
      } else {
        assert.equal(await evaluate(`${generate}.checked`), false)
        assert.equal(await evaluate(`${overwrite} === null && ${fanart} === null`), true)
        assert.equal(await evaluate(`${attachments}.checked`), true)
        if (!moveAttachments) await evaluate(`${attachments}.click()`)
        assert.equal(await evaluate(`${folder}.value`), 'JAV')
        for (const invalid of ['../outside', 'a\\b', 'a|b', 'a?b']) {
          await setFolder(invalid)
          assert.equal(await evaluate(`${folder}.checkValidity()`), false)
          await evaluate(`${button('Run')}.click()`)
          assert.equal(await evaluate('window.cleanupRequests.length'), before)
        }
        await setFolder(targetFolder)
        assert.equal(await evaluate(`${folder}.checkValidity()`), true)
        const notes = await evaluate(
          `[...${modal}.querySelectorAll('ol li')].map(item => item.textContent)`
        )
        assert.equal(notes.length, 2)
        assert.match(notes[0], /automatically scan the folder before organizing/)
        assert.ok(notes[1].includes(`selected directory/${targetFolder || 'JAV'}`))
        assert.ok(notes[1].includes('JavBoss-整理报告.txt'))
        await evaluate(`document.querySelector('#directory-process-layout-${layout}').click()`)
        await evaluate(`${generate}.click()`)
        assert.equal(
          await evaluate(`document.querySelector('#directory-tools-title').textContent`),
          'Organize directories'
        )
        assert.equal(await evaluate(`${attachments}.checked`), moveAttachments)
        if (mode === 'organize') {
          await evaluate(`${overwrite}.click(); ${fanart}.click()`)
          await evaluate(`${generate}.click()`)
        }
      }
      if (mode === 'organize') {
        assert.equal(await evaluate(`${overwrite} === null`), true)
        assert.equal(await evaluate(`${fanart} === null`), true)
      } else {
        assert.equal(await evaluate(`${overwrite}.checked`), false)
        assert.equal(await evaluate(`${fanart}.checked`), false)
        if (optIn) await evaluate(`${overwrite}.click()`)
        if (exportFanart) await evaluate(`${fanart}.click()`)
      }
      await evaluate(`${button('Back')}.click()`)
      await waitFor(`${button('Next')}`)
      assert.equal(await evaluate(`${selectedTool}.checked`), true)
      assert.equal(await evaluate('window.cleanupRequests.length'), before)
      await evaluate(`${button('Next')}.click()`)
      await evaluate(`${button('Run')}.click()`)
      await waitFor(`window.cleanupRequests.length === ${before + 1} && !${modal}`)
      assert.deepEqual(await evaluate('window.cleanupRequests.at(-1)'), {
        path: '/directories/1/process',
        payload: {
          mode,
          layout,
          overwrite_nfo: optIn,
          target_folder: targetFolder || 'JAV',
          export_fanart: exportFanart,
          ...(mode === 'sidecar' ? {} : { move_attachments: moveAttachments }),
        },
      })
    }
  }
)
