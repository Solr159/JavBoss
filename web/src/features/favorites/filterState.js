export const favoriteGroupFilters = {
  list: { type: 'jav', field: 'javFavoriteGroupId', page: 'javPage' },
  idol: { type: 'idol', field: 'idolFavoriteGroupId', page: 'idolPage' },
  studio: { type: 'studio', field: 'studioFavoriteGroupId', page: 'studioPage' },
  series: { type: 'series', field: 'seriesFavoriteGroupId', page: 'seriesPage' },
}

// Only confirmed deletions invalidate IDs; an empty or delayed catalogue does not.
export function reconcileFavoriteGroupPins(pins, deleted = {}) {
  let result = pins
  for (const [tab, { type, field }] of Object.entries(favoriteGroupFilters)) {
    const scope = `jav-${tab}`
    if (!deleted[type]?.includes(pins?.[scope]?.['favorite-group']?.[field])) continue
    const next = { ...result[scope] }
    delete next['favorite-group']
    result = { ...result, [scope]: next }
  }
  return result
}

export function reconcileFavoriteGroupRoute(route, deleted = {}) {
  const type = route.view === 'jav' && favoriteGroupFilters[route.jav.tab]?.type
  return type && deleted[type]?.includes(route.jav.favoriteGroupId)
    ? { ...route, jav: { ...route.jav, favoriteGroupId: null, page: 1 } }
    : route
}
