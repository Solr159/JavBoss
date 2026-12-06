// Apply only mutations newer than a history snapshot. Replaying old renames
// against newer snapshots would corrupt a newly created tag reusing that name.
export function reconcileTagPins(pinnedFilters, mutations) {
  let result = pinnedFilters
  for (const mutation of mutations) {
    const oldKey =
      mutation.kind === 'video' ? `video-tag-${mutation.from}` : `jav-tag-${mutation.id}`
    for (const [scope, pins] of Object.entries(result || {})) {
      if (!pins[oldKey]) continue
      const nextPins = { ...pins }
      const snapshot = nextPins[oldKey]
      delete nextPins[oldKey]
      if (mutation.kind === 'video' && mutation.to !== null) {
        nextPins[`video-tag-${mutation.to}`] = { ...snapshot, selectedTags: [mutation.to] }
      }
      result = { ...result, [scope]: nextPins }
    }
  }
  return result
}

// URLs use stable tag IDs, so only deletions need to change saved URL filters.
// Use explicit successful deletions, not a possibly unloaded or filtered tag list.
export function reconcileTagFilterRoute(route, mutations) {
  const kind = route.view === 'jav' ? 'jav' : 'video'
  const deletedIds = new Set(
    mutations.filter((m) => m.kind === kind && m.to === null).map((m) => m.id)
  )
  const tagIds = route[kind].tagIds.filter((id) => !deletedIds.has(id))
  if (tagIds.length === route[kind].tagIds.length) return route
  return { ...route, [kind]: { ...route[kind], tagIds, page: 1 } }
}
