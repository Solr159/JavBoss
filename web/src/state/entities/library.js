import { directoryScopeKey } from '@/query/listQueries'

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
  location: ['video_id', 'filename', 'path', 'directory_id', 'modified_at', 'jav_id', 'jav_code'],
  tag: ['name'],
  // Category and usage belong to the tag options response. The default
  // category is represented by an omitted category_id.
  javTag: ['name', 'simplified_name', 'is_user'],
}
// Embedded field, entity type and (for single links) the owning foreign key.
const relations = {
  jav: [
    ['series', 'series', 'series_id'],
    ['studio', 'studio', 'studio_id'],
    ['idols', 'idol'],
    ['tags', 'javTag'],
    ['videos', 'video'],
  ],
  studio: [['series', 'series']],
  video: [
    ['jav', 'jav', 'jav_id'],
    ['tags', 'tag'],
    ['locations', 'location'],
  ],
  location: [['jav', 'jav', 'jav_id']],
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

function sameLinks(a, b) {
  return (
    Array.isArray(a) &&
    Array.isArray(b) &&
    a.length === b.length &&
    a.every((ref, i) => ref.id === b[i].id && ref.provider === b[i].provider)
  )
}

// A single link has one authoritative ID. A summary may only supply the nested
// object, while full responses omit empty associations.
function linkId(row, key) {
  return Object.hasOwn(row, key + '_id') ? row[key + '_id'] : (row[key]?.id ?? null)
}

export function entityBatch(current, started = current) {
  const next = { ...current }
  function put(type, id, values, keys) {
    if (!(id > 0)) return
    const previous = next[type][id]
    const before = started[type][id]
    const now = current[type][id]
    let entry = previous
    for (const key of keys) {
      if (!Object.hasOwn(values, key) || previous?.[key] === values[key]) continue
      // Only overlapping writes need a conflict check. Equal link lists share
      // their original reference, so a repeated read doesn't count as an edit.
      if (before !== now && before?.[key] !== now?.[key]) continue
      if ((key === 'tags' || key === 'idols') && sameLinks(previous?.[key], values[key])) continue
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
      // A video and its nested location expose the same relative path under different keys.
      if (type === 'location' && 'relative_path' in item) location.path = item.relative_path
      if ('jav_id' in item || 'jav' in item) {
        location.jav_id = linkId(item, 'jav')
        // Some responses carry just a code with no linked work.
        location.jav_code = !location.jav_id && !item.jav?.id ? item.jav?.code : undefined
      }
      put('location', type === 'video' ? item.location_id : item.id, location, fields.location)
    }
    if (type === 'jav' || type === 'video') {
      const links = {}
      if (type === 'jav') {
        for (const key of ['studio', 'series']) {
          if (complete || key in item || key + '_id' in item) links[key + '_id'] = linkId(item, key)
        }
      }
      for (const key of type === 'jav' ? ['idols', 'tags'] : ['tags']) {
        if (!complete && !(key in item)) continue
        links[key] =
          item[key]?.map(({ id, provider }) => (provider == null ? { id } : { id, provider })) ??
          null
      }
      put(type, item.id, links, Object.keys(links))
    }
    for (const [field, child] of relations[type] || []) {
      const value = item[field]
      if (Array.isArray(value)) {
        // Full works preload video tags. Other nested objects are summaries.
        for (const record of value)
          ingest(child, record, complete && type === 'jav' && field === 'videos')
      } else if (value) ingest(child, value)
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
      if (
        key === 'id' ||
        key === 'video_id' ||
        key === 'jav_code' ||
        key === 'tags' ||
        key === 'idols'
      )
        continue
      assign(type === 'location' && key === 'path' ? 'relative_path' : key, source[key])
    }
  }
  applyFields(entity, previous?.[type][item.id])
  if (location) applyFields(location, previous?.location[item.location_id])
  if (type === 'series' && result.studio_id && entities.studio[result.studio_id]?.name)
    assign('studio_name', entities.studio[result.studio_id].name)
  for (const [key, child, idKey] of relations[type] || []) {
    const source = type === 'video' && key === 'jav' ? location : entity
    const original = item[key]
    const id = idKey && source?.[idKey]
    let value = source && Object.hasOwn(source, key) ? source[key] : original
    if (id !== undefined) {
      value = id ? (original?.id === id ? original : { id }) : null
      if (!id && key === 'jav' && source.jav_code)
        value =
          original?.code === source.jav_code && !original.id ? original : { code: source.jav_code }
    }
    if (Array.isArray(value)) {
      const same = original === value || sameLinks(original, value)
      assign(
        key,
        mapShared(same ? original : value, (row) => resolveEntity(entities, child, row))
      )
    } else if (value) {
      assign(key, resolveEntity(entities, child, value))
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
  const retained = emptyEntities()
  function keep(type, id) {
    const entity = entities[type][id]
    if (!entity || retained[type][id]) return
    retained[type][id] = entity
    walk(type, entity)
  }
  function walk(type, row) {
    if (type === 'video') keep('location', row.location_id)
    if (type === 'series') keep('studio', row.studio_id)
    for (const [key, child, idKey] of relations[type] || []) {
      if (idKey) keep(child, row[idKey])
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
    if (Object.keys(table).length === Object.keys(retained[type]).length) continue
    if (result === entities) result = { ...entities }
    result[type] = retained[type]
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
    const entities = patch.entities || state.entities
    const scopeReset = patch.directories && directoryScopeKey(patch) !== directoryScopeKey(state)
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
      Object.keys(listTypes).some((key) => {
        const rows = patch[key]
        if (!rows || rows === state[key] || !state[key].length) return false
        // A page load publishes its query key. Appending a waterfall page doesn't.
        return (
          rows.length < state[key].length ||
          Object.hasOwn(patch, key + 'Key') ||
          (patch.entities && rows.length <= state[key].length)
        )
      })
    // List order, totals and favorite counts are query data. Only explicit
    // entity writes can change other views of the same record.
    if (entities === state.entities && !collect) return set(patch, replace)
    const update = { ...patch, entities }
    if (entities !== state.entities) {
      for (const [key, type] of Object.entries(listTypes)) {
        const rows = patch[key] ?? state[key]
        const previous = state[key]
        if (
          rows === previous &&
          !relations[type] &&
          type !== 'series' &&
          entities[type] === state.entities[type]
        )
          continue
        const projected = mapShared(rows, (item, index) =>
          resolveEntity(entities, type, item, previous[index] === item ? state.entities : undefined)
        )
        if (projected !== rows) update[key] = projected
      }
    }
    if (collect) update.entities = pruneEntities({ ...state, ...update }, recentFilters)
    set(update, replace)
  }
  return createState(write, get, api)
}
