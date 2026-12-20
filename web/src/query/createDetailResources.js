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
  const mounted = new Set()
  let evicted = false

  function retain(type, item) {
    const entry = { type, item }
    mounted.add(entry)
    return () => mounted.delete(entry)
  }
  function visitReferences(visit) {
    for (const entries of [rows.values(), pending.values(), mounted]) {
      for (const { type, item } of entries) visit(type, item)
    }
    evicted = false
  }
  const keyFor = (type, id) => type + ':' + id + '|' + directoryScopeKey(get())
  function remember(type, item, complete = false) {
    if (!item?.id) return
    const key = keyFor(type, item.id)
    if (!complete && rows.get(key)?.complete) return
    rows.delete(key)
    rows.set(key, { type, item, complete })
    if (rows.size > 128) {
      rows.delete(rows.keys().next().value)
      evicted = true
    }
  }
  function peek(type, id) {
    const row = rows.get(keyFor(type, id))
    if (!row) return
    row.item = resolveEntity(get().entities, type, row.item)
    return row.item
  }
  function invalidate(types = Object.keys(fetchers)) {
    for (const map of [pending, rows]) {
      for (const [key, entry] of map) {
        if (!types.includes(entry.type)) continue
        map.delete(key)
        evicted = true
      }
    }
  }
  async function load(type, seed, { force = false } = {}) {
    if (!(seed?.id > 0)) return seed || null
    const key = keyFor(type, seed.id)
    const cached = rows.get(key)
    if (!force && cached?.complete) return resolveEntity(get().entities, type, cached.item)
    if (pending.has(key)) return pending.get(key).promise
    const started = get().entities
    const request = { type, item: seed }
    request.promise = fetchers[type](seed.id)
      .then((item) => {
        if (pending.get(key) !== request || key !== keyFor(type, seed.id)) return null
        if (!item) return null
        remember(type, item, true)
        get().acceptMediaResponse(type, [item], started)
        return peek(type, seed.id)
      })
      .finally(() => {
        if (pending.get(key) === request) pending.delete(key)
      })
    pending.set(key, request)
    return request.promise
  }
  return {
    load,
    peek,
    remember,
    invalidate,
    retain,
    visitReferences,
    get needsPruning() {
      return evicted
    },
  }
}
