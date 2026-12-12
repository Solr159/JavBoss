import assert from 'node:assert/strict'
import test from 'node:test'

import {
  findJavEditOptionByName,
  isJavEditDraft,
  matchJavEditNames,
  splitJavEditSelection,
} from '../src/utils/javEdit.js'

test('finds an existing option by any supplied name', () => {
  const option = { id: 1, name: '明里つむぎ', aliases: ['明里紬'] }

  assert.equal(
    findJavEditOptionByName([option], '明里紬', (item) => [item.name, ...item.aliases]),
    option
  )
})

test('normalizes whitespace, width, and case when checking duplicate names', () => {
  const option = { id: 2, name: 'ＳＳＮＩ' }

  assert.equal(findJavEditOptionByName([option], '  ssni  '), option)
})

test('allows a new name when no option has the same name', () => {
  assert.equal(findJavEditOptionByName([{ id: 1, name: '已有标签' }], '新标签'), null)
})

test('manual input and assistant imports prefer original names and reuse unsaved options', () => {
  const options = [
    { id: 1, name: 'First', aliases: ['Second', 'Alias'] },
    { id: 2, name: 'Second' },
  ]
  const aliases = (option) => option.aliases || []
  assert.equal(findJavEditOptionByName(options, 'second', aliases).id, 2)
  const { ids, drafts } = matchJavEditNames(
    options,
    ['Second', 'Alias', ' New name ', 'Ｎｅｗ name', ' ', 'First'],
    aliases
  )
  assert.equal(drafts.length, 1)
  assert.ok(isJavEditDraft(drafts[0].id))
  assert.deepEqual(splitJavEditSelection(ids), { ids: [2, 1], names: ['New name'] })
  const merged = [...options, ...drafts]
  assert.equal(findJavEditOptionByName(merged, 'new name', aliases), drafts[0])
  assert.deepEqual(matchJavEditNames(merged, ['new name'], aliases), {
    ids: [drafts[0].id],
    drafts: [],
  })
})
