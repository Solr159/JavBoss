import { favoriteGroupFilters } from '@/features/favorites/filterState'

// Pins belong to a library page and are restored with its history entry.
export const filterPinScope = (state) =>
  state.viewMode === 'jav' ? (state.javTab === 'list' ? 'jav-list' : null) : 'video'

export function normalizePinnedFilters(pins) {
  pins = pins || {}
  const entries = Object.entries(pins)
  const supported = entries.filter(([scope]) => scope === 'video' || scope === 'jav-list')
  return supported.length === entries.length ? pins : Object.fromEntries(supported)
}

const fieldsByKey = {
  'video-search': ['searchTerm'],
  'video-random': ['randomMode', 'randomSeed'],
  'jav-search': ['javSearchTerm'],
  'jav-studio': ['javStudioId', 'javStudioName'],
  'jav-series': ['javSeriesId', 'javSeriesName'],
  'jav-prefix': ['javPrefix'],
  'jav-movie-type': ['javMovieType'],
  'jav-actor-counts': ['javActorCounts', 'javSoloOnly'],
  'jav-solo': ['javSoloOnly', 'javActorCounts'],
  'jav-favorite-rating': [
    'javFavoriteRatingEnabled',
    'javFavoriteRatingMin',
    'javFavoriteRatingMax',
  ],
  'jav-random': ['javRandomMode', 'javRandomSeed'],
}

const additiveFields = new Set(['videoTagIds', 'javTags', 'javIdolIds'])

export function snapshotFilter(state, key) {
  if (!filterPinScope(state)) return null
  if (key === 'favorite-group') {
    const field = state.viewMode === 'jav' && favoriteGroupFilters[state.javTab]?.field
    return field && state[field] > 0 ? { [field]: state[field] } : null
  }
  for (const [prefix, field] of [
    ['video-tag-', 'videoTagIds'],
    ['jav-tag-', 'javTags'],
    ['jav-idol-', 'javIdolIds'],
  ]) {
    if (!key.startsWith(prefix)) continue
    const value = Number(key.slice(prefix.length))
    return state[field].includes(value) ? { [field]: [value] } : null
  }
  const fields = fieldsByKey[key]
  return fields ? Object.fromEntries(fields.map((field) => [field, state[field]])) : null
}

export function mergePinnedFilterValues(target, pins, fieldMap) {
  const result = { ...target }
  for (const values of Object.values(pins || {})) {
    for (const [field, value] of Object.entries(values)) {
      const targetField = fieldMap ? fieldMap[field] : field
      if (!targetField) continue
      if (additiveFields.has(field)) {
        const current = result[targetField] || []
        const missing = value.filter((item) => !current.includes(item))
        if (missing.length) result[targetField] = [...current, ...missing]
      } else {
        result[targetField] = value
      }
    }
  }
  return result
}
