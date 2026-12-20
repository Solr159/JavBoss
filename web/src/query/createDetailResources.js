import {
  fetchJavIdolPreview,
  fetchJavStudioPreview,
  fetchJavSeriesPreview,
  fetchJavItem,
} from '@/features/jav/api'
import { directoryScopeKey } from '@/query/listQueries'
import { resolveEntity } from '@/state/entities/library'

const fetchers = {
  idol: fetchJavIdolPreview,
  series: fetchJavSeriesPreview,
  studio: fetchJavStudioPreview,
  jav: fetchJavItem,
}

// Hover cards and navigation share the same bounded, directory-scoped resources.
// A list row can seed a dialog without masquerading as a complete server preview.
export function createDetailResources(get) {
  const rows = new Map()
  const pending = new Map()
  const keyFor = (type, id) => type + ':' + id + '|' + directoryScopeKey(get())
  function remember(type, item, complete = false) {
    if (!item?.id) return
    const key = keyFor(type, item.id)
    if (!complete && rows.get(key)?.complete) return
    rows.delete(key)
    rows.set(key, { item, complete })
    if (rows.size > 128) rows.delete(rows.keys().next().value)
  }
  function peek(type, id) {
    const row = rows.get(keyFor(type, id))
    if (!row) return
    row.item = resolveEntity(get().entities, type, row.item)
    return row.item
  }
  function invalidate(types = Object.keys(fetchers)) {
    for (const map of [pending, rows]) {
      for (const key of map.keys()) if (types.includes(key.split(':')[0])) map.delete(key)
    }
  }
  async function load(type, seed, { force = false } = {}) {
    if (!(seed?.id > 0)) return seed || null
    const key = keyFor(type, seed.id)
    const cached = rows.get(key)
    if (!force && cached?.complete) return resolveEntity(get().entities, type, cached.item)
    if (pending.has(key)) return pending.get(key)
    const started = get().entities
    const request = fetchers[type](seed.id)
      .then((item) => {
        if (pending.get(key) !== request || key !== keyFor(type, seed.id)) return null
        if (!item) return null
        get().acceptMediaResponse(type, [item], started)
        const resolved = resolveEntity(get().entities, type, item)
        remember(type, resolved, true)
        return resolved
      })
      .finally(() => {
        if (pending.get(key) === request) pending.delete(key)
      })
    pending.set(key, request)
    return request
  }
  return { load, peek, remember, invalidate }
}
