// Pins belong to a library page, since JAV tabs share search state.
export const filterPinScope = (state) =>
  state.viewMode === 'jav' ? `jav-${state.javTab}` : 'video'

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

const additiveFields = new Set(['selectedTags', 'javTags', 'javIdolIds'])

function snapshotFilter(state, key) {
  for (const [prefix, field] of [
    ['video-tag-', 'selectedTags'],
    ['jav-tag-', 'javTags'],
    ['jav-idol-', 'javIdolIds'],
  ]) {
    if (!key.startsWith(prefix)) continue
    const value =
      field === 'selectedTags' ? key.slice(prefix.length) : Number(key.slice(prefix.length))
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

// Filter mutations come from both slice actions and navigation's setState calls.
// Enforce pins at this shared boundary so no reset path silently drops a pin.
export const withPinnedFilters = (createState) => (set, get, api) => {
  const setWithPins = (update, replace) =>
    set((state) => {
      const partial = typeof update === 'function' ? update(state) : update
      if (partial === state) return state
      const next = replace ? partial : { ...state, ...partial }
      const pins = next.pinnedFilters?.[filterPinScope(next)]
      return pins ? mergePinnedFilterValues(next, pins) : partial
    }, replace)
  api.setState = setWithPins
  return {
    ...createState(setWithPins, get, api),
    pinnedFilters: {},
    applyFilterSelection: (updates, { resetPins = false } = {}) => {
      if (!resetPins) {
        setWithPins(updates)
        return
      }
      // Catalog navigation resets the destination's pins together with its filters.
      const state = get()
      const next = { ...state, ...updates }
      const scope = filterPinScope(next)
      setWithPins({ ...updates, pinnedFilters: { ...state.pinnedFilters, [scope]: {} } })
    },
    toggleFilterPin: (key) => {
      const state = get()
      const scope = filterPinScope(state)
      const pins = { ...state.pinnedFilters[scope] }
      if (pins[key]) delete pins[key]
      else {
        const value = snapshotFilter(state, key)
        if (!value) return
        pins[key] = value
      }
      setWithPins({ pinnedFilters: { ...state.pinnedFilters, [scope]: pins } })
    },
  }
}
