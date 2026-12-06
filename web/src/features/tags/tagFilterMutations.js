// ID-based pins need only deletion reconciliation. Name snapshots are supported
// solely for migration of older session storage and browser history entries.
export function reconcileTagPins(pinnedFilters, mutations) {
  let result = pinnedFilters
  for (const mutation of mutations) {
    for (const [scope, pins] of Object.entries(result || {})) {
      const next = { ...pins }
      const idKey = `${mutation.kind === 'video' ? 'video' : 'jav'}-tag-${mutation.id}`
      if (mutation.to === null && !next[idKey]?.selectedTags) delete next[idKey]
      const oldKey = `video-tag-${mutation.from}`
      if (mutation.kind === 'video' && next[oldKey]?.selectedTags) {
        delete next[oldKey]
        if (mutation.to !== null) next[`video-tag-${mutation.to}`] = { selectedTags: [mutation.to] }
      }
      if (JSON.stringify(next) !== JSON.stringify(pins)) result = { ...result, [scope]: next }
    }
  }
  return result
}
export function hasLegacyTagPins(pins) {
  return Object.values(pins || {}).some((scope) =>
    Object.values(scope).some((pin) => pin.selectedTags)
  )
}
export function migrateTagPins(pins, tags) {
  const byName = new Map(tags.map((tag) => [tag.name, tag.id]))
  return Object.fromEntries(
    Object.entries(pins || {}).map(([scope, entries]) => {
      const next = {}
      for (const [key, pin] of Object.entries(entries)) {
        if (!pin.selectedTags) {
          next[key] = pin
          continue
        }
        for (const name of pin.selectedTags) {
          const id = byName.get(name)
          if (id) next[`video-tag-${id}`] = { videoTagIds: [id] }
        }
      }
      return [scope, next]
    })
  )
}
export function reconcileTagFilterRoute(route, mutations) {
  const kind = route.view === 'jav' ? 'jav' : 'video'
  const deletedIds = new Set(
    mutations.filter((m) => m.kind === kind && m.to === null).map((m) => m.id)
  )
  const tagIds = route[kind].tagIds.filter((id) => !deletedIds.has(id))
  return tagIds.length === route[kind].tagIds.length
    ? route
    : { ...route, [kind]: { ...route[kind], tagIds, page: 1 } }
}
