export function javEditNameKey(value) {
  return String(value || '')
    .trim()
    .normalize('NFKC')
    .toLowerCase()
}

export function findJavEditOptionByName(options, value, getNames = (option) => [option?.name]) {
  const key = javEditNameKey(value)
  if (!key) return null

  return (
    (options || []).find((option) => javEditNameKey(option.original_name || option.name) === key) ||
    (options || []).find((option) =>
      (getNames(option) || []).some((name) => javEditNameKey(name) === key)
    ) ||
    null
  )
}

const draftPrefix = 'new:'

export function isJavEditDraft(id) {
  return typeof id === 'string' && id.startsWith(draftPrefix)
}

export function javEditDraft(name) {
  const trimmed = name.trim()
  return { id: draftPrefix + trimmed, name: trimmed }
}

// Prefer an exact original name over an alias.
export function matchJavEditNames(options, names, aliases = () => []) {
  const byName = new Map()
  for (const option of options) {
    const id = String(option.id)
    byName.set(javEditNameKey(option.original_name || option.name), id)
    for (const alias of aliases(option)) {
      const key = javEditNameKey(alias)
      if (key && !byName.has(key)) byName.set(key, id)
    }
  }
  const drafts = []
  const ids = new Set()
  for (const name of names) {
    const key = javEditNameKey(name)
    if (!key) continue
    if (!byName.has(key)) {
      const draft = javEditDraft(name)
      drafts.push(draft)
      byName.set(key, draft.id)
    }
    ids.add(byName.get(key))
  }
  return { ids: [...ids], drafts }
}

export function splitJavEditSelection(selection) {
  const ids = []
  const names = []
  for (const id of selection) {
    if (isJavEditDraft(id)) names.push(id.slice(draftPrefix.length))
    else if (Number(id) > 0) ids.push(Number(id))
  }
  return { ids, names }
}
