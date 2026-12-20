// Query rows own counts, ordering, samples and visibility. Only fields shared
// across queries belong here. File identity and content identity are distinct.
const fields = {
  series: ['name', 'zh_name', 'studio_id'],
  studio: ['name', 'aliases'],
  idol: [
    'name',
    'aliases',
    'chinese_name',
    'roman_name',
    'height_cm',
    'birth_date',
    'bust',
    'waist',
    'hips',
    'cup',
    'cover_jav_id',
    'cover_code',
    'cover_crop_left',
  ],
  jav: [
    'code',
    'title',
    'zh_title',
    'series_id',
    'studio_id',
    'no_series',
    'favorite_rating',
    'cover_crop_position',
    'is_uncensored',
    'duration_min',
    'release_unix',
    'sample_images',
  ],
  video: [
    'updated_at',
    'size',
    'duration_sec',
    'fingerprint',
    'jav_scrape_override',
    'cover_screenshot_name',
    'manual_scraped_at',
    'subtitle_settings',
    'play_count',
  ],
  location: ['video_id', 'filename', 'path', 'directory_id', 'modified_at', 'jav_id'],
  tag: ['name'],
  // Category and usage belong to the tag options response. The default
  // category is represented by an omitted category_id.
  javTag: ['name', 'simplified_name', 'is_user'],
}
const relations = {
  jav: {
    series: 'series',
    studio: 'studio',
    idols: 'idol',
    tags: 'javTag',
    videos: 'video',
  },
  studio: { series: 'series' },
  video: { jav: 'jav', tags: 'tag', locations: 'location' },
  location: { jav: 'jav' },
}
const listTypes = {
  videos: 'video',
  javItems: 'jav',
  seriesItems: 'series',
  studioItems: 'studio',
  idolItems: 'idol',
  tags: 'tag',
  javTagOptions: 'javTag',
}

export const emptyEntities = () => Object.fromEntries(Object.keys(fields).map((type) => [type, {}]))

// Copy each affected table at most once per response. A read started before a
// local edit may fill other fields, but cannot replace that edit.
export function entityBatch(current, started = current) {
  const next = { ...current }
  function put(type, id, values, keys) {
    if (!(id > 0)) return
    const previous = next[type][id]
    const before = started[type][id]
    let entry = previous
    for (const key of keys) {
      if (!Object.hasOwn(values, key) || previous?.[key] === values[key]) continue
      if (before?.[key] !== current[type][id]?.[key]) continue
      if (entry === previous) entry = { ...previous, id }
      entry[key] = values[key]
    }
    if (entry === previous) return
    if (next[type] === current[type]) next[type] = { ...current[type] }
    next[type][id] = entry
  }
  function ingest(type, item, complete = false) {
    if (!item?.id) return
    if (type !== 'location') put(type, item.id, item, fields[type])
    if (type === 'location' || (type === 'video' && item.location_id)) {
      const location = type === 'video' ? { ...item, video_id: item.id } : { ...item }
      if ('jav_id' in item || 'jav' in item) {
        location.jav_id = 'jav_id' in item ? item.jav_id : (item.jav?.id ?? null)
        // Some responses carry only a code. Keep it local to the location.
        location.jav = location.jav_id
          ? { id: location.jav_id }
          : item.jav?.id
            ? null
            : (item.jav ?? null)
      }
      put('location', type === 'video' ? item.location_id : item.id, location, [
        ...fields.location,
        'jav',
      ])
    }
    for (const [field, child] of Object.entries(relations[type] || {})) {
      const value = item[field]
      if (Array.isArray(value)) {
        for (const record of value) ingest(child, record)
      } else if (value) ingest(child, value)
    }
    // A full JAV response omits empty associations. A partial response
    // (translation, cover, etc.) must leave unspecified associations alone.
    if (type === 'jav' || type === 'video') {
      const links = {}
      for (const key of type === 'jav' ? ['studio', 'series', 'idols', 'tags'] : ['tags']) {
        if (!complete && !Object.hasOwn(item, key)) continue
        const value = item[key] ?? (item[key + '_id'] ? { id: item[key + '_id'] } : null)
        links[key] = Array.isArray(value)
          ? value.map(({ id, provider }) => (provider == null ? { id } : { id, provider }))
          : value
            ? { id: value.id }
            : null
      }
      put(type, item.id, links, Object.keys(links))
    }
  }
  return { ingest, entities: next }
}

function mapShared(items, select) {
  let result = items
  for (let i = 0; i < items.length; i++) {
    const value = select(items[i], i)
    if (value === items[i]) continue
    if (result === items) result = items.slice()
    result[i] = value
  }
  return result
}

// Materialize a row with its query-specific data. Preserve identity when
// nothing changed so appending a waterfall page does not rerender old cards.
export function resolveEntity(entities, type, item, previous) {
  if (!item?.id) return item
  let result = item
  function assign(key, value) {
    if (item[key] === value) return
    if (result === item) result = { ...item }
    if (value === undefined) delete result[key]
    else result[key] = value
  }
  const entity = entities[type][item.id]
  const location = type === 'video' ? entities.location[item.location_id] : null
  function applyFields(source, prior) {
    if (!source || source === prior) return
    for (const key of Object.keys(source)) {
      if (key === 'id' || key === 'video_id' || relations[type]?.[key]) continue
      assign(key, source[key])
    }
  }
  applyFields(entity, previous?.[type][item.id])
  if (location) applyFields(location, previous?.location[item.location_id])
  if (type === 'series' && result.studio_id && entities.studio[result.studio_id]?.name)
    assign('studio_name', entities.studio[result.studio_id].name)
  for (const [key, child] of Object.entries(relations[type] || {})) {
    const source = type === 'video' && key === 'jav' ? location : entity
    const original = item[key]
    const value = source && Object.hasOwn(source, key) ? source[key] : original
    if (Array.isArray(value)) {
      const same =
        Array.isArray(original) &&
        original.length === value.length &&
        value.every(
          (ref, index) => ref.id === original[index].id && ref.provider === original[index].provider
        )
      assign(
        key,
        mapShared(same ? original : value, (row) => resolveEntity(entities, child, row))
      )
    } else if (value) {
      assign(
        key,
        resolveEntity(entities, child, value.id && original?.id === value.id ? original : value)
      )
    } else if (original) assign(key, undefined)
  }
  return result
}

export function withoutLocations(entities, remove) {
  const location = { ...entities.location }
  for (const row of Object.values(location)) if (remove(row)) delete location[row.id]
  return { ...entities, location }
}

function visitFilterIds(query, visit) {
  for (const id of query.idolIds) visit('idol', id)
  visit('studio', query.studioId)
  visit('series', query.seriesId)
}

// Follow canonical links as well as embedded query-only rows (e.g. a work's
// visible files). Selections and details can outlive the page they came from.
function pruneEntities(state, recentFilters) {
  const { entities, navigation, details } = state
  const live = Object.fromEntries(Object.keys(fields).map((type) => [type, new Set()]))
  function keep(type, id) {
    id = Number(id)
    if (!(id > 0) || live[type].has(id)) return
    live[type].add(id)
    const entity = entities[type][id]
    if (entity) walk(type, entity)
  }
  function walk(type, row) {
    if (type === 'video') keep('location', row.location_id)
    if (type === 'series') keep('studio', row.studio_id)
    for (const [key, child] of Object.entries(relations[type] || {})) {
      const value = row[key]
      if (Array.isArray(value)) {
        for (const item of value) visit(child, item)
      } else if (value) visit(child, value)
    }
  }
  function visit(type, item) {
    if (!item?.id) return
    keep(type, item.id)
    walk(type, item)
  }
  for (const [key, type] of Object.entries(listTypes)) {
    for (const row of state[key]) visit(type, row)
  }
  for (const row of state.selectedJavItems.values()) visit('jav', row)
  for (const meta of Object.values(state.selectedVideoMeta)) {
    keep('video', meta?.video_id)
    keep('location', meta?.location_id)
  }
  details.visitReferences(visit)
  visitFilterIds(navigation.pages['jav-list'], keep)
  for (const [type, id] of recentFilters.values()) keep(type, id)
  for (const pin of Object.values(navigation.pins['jav-list'] || {})) {
    for (const id of pin.javIdolIds || []) keep('idol', id)
    keep('studio', pin.javStudioId)
    keep('series', pin.javSeriesId)
  }

  let result = entities
  for (const [type, table] of Object.entries(entities)) {
    const ids = Object.keys(table)
    if (ids.every((id) => live[type].has(Number(id)))) continue
    if (result === entities) result = { ...entities }
    const retained = {}
    for (const id of ids) if (live[type].has(Number(id))) retained[id] = table[id]
    result[type] = retained
  }
  return result
}

// Keep the public list shape used by the existing query/navigation adapters.
// All data-bearing writes publish the entity index and its projections together.
export const withLibraryEntities = (createState) => (set, get, api) => {
  // History restores filter IDs. Keep recent labels available synchronously
  // without retaining the pages or storing a second copy of the names.
  const recentFilters = new Map()
  function rememberFilter(type, id) {
    if (!(id > 0)) return
    const key = type + ':' + id
    recentFilters.delete(key)
    recentFilters.set(key, [type, id])
    if (recentFilters.size > 64) recentFilters.delete(recentFilters.keys().next().value)
  }
  const write = (patch, replace) => {
    const state = get()
    if (!state || !patch) return set(patch, replace)
    let entities = patch.entities || state.entities
    const inputs = Object.keys(listTypes).filter(
      (key) => Array.isArray(patch[key]) && patch[key] !== state[key]
    )
    const scopeReset = patch.directories && inputs.length > 0
    const previousQuery = state.navigation.pages['jav-list']
    if (scopeReset) recentFilters.clear()
    else if (patch.navigation && patch.navigation.pages['jav-list'] !== previousQuery)
      visitFilterIds(previousQuery, rememberFilter)
    // Avoid a full reachability pass for individual edits and streaming translations.
    const collect =
      scopeReset ||
      state.details.needsPruning ||
      patch.selectedJavItems?.size < state.selectedJavItems.size ||
      patch.selectedVideoIds?.size < state.selectedVideoIds.size ||
      inputs.some(
        (key) =>
          state[key].length &&
          (patch[key].length <= state[key].length ||
            !state[key].every((row, i) => patch[key][i] === row))
      )
    if (!inputs.length && entities === state.entities && !collect) return set(patch, replace)
    if (inputs.length && !patch.entities) {
      const batch = entityBatch(entities)
      for (const key of inputs) {
        const existing = new Set(state[key])
        for (const row of patch[key]) if (!existing.has(row)) batch.ingest(listTypes[key], row)
      }
      entities = batch.entities
    }
    const update = { ...patch, entities }
    for (const [key, type] of Object.entries(listTypes)) {
      const rows = patch[key] ?? state[key]
      const previous = state[key]
      const projected = mapShared(rows, (item, index) =>
        resolveEntity(entities, type, item, previous[index] === item ? state.entities : undefined)
      )
      if (projected !== rows) update[key] = projected
    }
    if (collect) update.entities = pruneEntities({ ...state, ...update }, recentFilters)
    set(update, replace)
  }
  return createState(write, get, api)
}
