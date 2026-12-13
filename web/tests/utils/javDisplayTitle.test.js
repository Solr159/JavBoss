import assert from 'node:assert/strict'
import test from 'node:test'
import { loadModules } from '../helpers/modules.js'

test('JAV cards and page titles fall back to the available title', async (t) => {
  const [{ getJavDisplayTitle }, { buildJavDetailPageTitle }] = await loadModules(t, [
    'utils/jav.js',
    'navigation/pageTitle.js',
  ])
  for (const [title, chinese, enabled, want] of [
    ['', '中文', false, '中文'],
    [' ', '中文', true, '中文'],
    ['Original', '中文', false, 'Original'],
    ['Original', '中文', true, '中文'],
    ['Original', '', true, 'Original'],
    ['', '', false, ''],
  ]) {
    const item = { code: 'ABC-123', title, zh_title: chinese }
    assert.equal(getJavDisplayTitle(item, enabled), want || item.code)
    assert.equal(
      buildJavDetailPageTitle(item, enabled),
      [item.code, want].filter(Boolean).join(' ')
    )
  }
})
