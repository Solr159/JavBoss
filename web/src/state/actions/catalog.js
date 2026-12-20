import {
  translateJavSeriesNames,
  translateJavTitles,
  updateJavSeriesTranslation,
  updateJavIdol,
  updateJavIdolCover,
  updateJavStudio,
  mergeJavIdols,
  mergeJavStudios,
} from '@/features/jav/api'
import { entityBatch, emptyEntities } from '@/state/entities/library'
import { createDetailResources } from '@/query/createDetailResources'
import { createMutationEffects, refreshLibrary } from '@/query/mutationEffects'

export function createLibraryActions({ set, get, lists }) {
  const details = createDetailResources(get)
  const reconcile = createMutationEffects({ set, get, lists, details })
  function acceptMediaResponse(
    type,
    items,
    started,
    complete = type === 'jav' || type === 'video'
  ) {
    const batch = entityBatch(get().entities, started)
    for (const item of items) batch.ingest(type, item, complete)
    set({ entities: batch.entities })
  }
  function patch(type, item) {
    acceptMediaResponse(type, [item], undefined, false)
  }
  async function saveProfile(type, save, id, payload) {
    const data = await save(id, payload)
    const updated = { ...data, aliases: data.aliases || [] }
    patch(type, updated)
    void reconcile(type)
    return updated
  }
  async function merge(type, save, payload) {
    const updated = await save(payload)
    const removed = new Set(payload.mergeIds.map(Number))
    const id = Number(payload.canonicalId)
    const state = get()
    const changes = {}
    if (type === 'idol' && state.javIdolIds.some((value) => removed.has(value))) {
      changes.javIdolIds = [
        ...new Set(state.javIdolIds.map((value) => (removed.has(value) ? id : value))),
      ]
    }
    if (type === 'studio' && removed.has(state.javStudioId)) {
      changes.javStudioId = id
      changes.javStudioName = updated.name
    }
    const pins = { ...state.pinnedFilters['jav-list'] }
    if (type === 'idol') {
      for (const source of removed) {
        if (!pins['jav-idol-' + source]) continue
        delete pins['jav-idol-' + source]
        pins['jav-idol-' + id] = { javIdolIds: [id] }
        changes.pinnedFilters = { ...state.pinnedFilters, 'jav-list': pins }
      }
    } else if (removed.has(pins['jav-studio']?.javStudioId)) {
      pins['jav-studio'] = { javStudioId: id, javStudioName: updated.name }
      changes.pinnedFilters = { ...state.pinnedFilters, 'jav-list': pins }
    }
    const table = { ...state.entities[type] }
    for (const key of removed) delete table[key]
    const batch = entityBatch({ ...state.entities, [type]: table })
    batch.ingest(type, updated)
    for (const work of Object.values(state.entities.jav)) {
      if (type === 'idol' && work.idols?.some((ref) => removed.has(ref.id))) {
        const ids = new Set(work.idols.map((ref) => (removed.has(ref.id) ? id : ref.id)))
        batch.ingest('jav', { id: work.id, idols: [...ids].map((id) => ({ id })) })
      }
      if (type === 'studio' && removed.has(work.studio?.id ?? work.studio_id)) {
        batch.ingest('jav', { id: work.id, studio_id: id, studio: { id } })
      }
    }
    if (type === 'studio') {
      for (const series of Object.values(state.entities.series)) {
        if (removed.has(series.studio_id)) batch.ingest('series', { id: series.id, studio_id: id })
      }
    }
    set({ ...changes, entities: batch.entities }, false, { history: 'replace' })
    state.invalidateJavFavoriteCounts(type)
    void reconcile('library', { remove: { [type]: (item) => removed.has(item.id) } })
    return updated
  }
  return {
    entities: emptyEntities(),
    details,
    acceptMediaResponse,
    optionsRevision: 0,
    detailRevisions: { jav: 0, studio: 0, idol: 0, series: 0 },
    reconcileMedia: reconcile,
    refreshLibrary: () => refreshLibrary(get),
    patchJavSeries: (item) => patch('series', item),
    patchJavItem: (item) => patch('jav', item),
    patchJavIdol: (item) => patch('idol', item),
    // Streaming translation can outlive the initiating card or dialog.
    translateMedia: async (type, ids, onItem) => {
      const started = get().entities
      const series = type === 'series'
      const translate = series ? translateJavSeriesNames : translateJavTitles
      let changed = false
      try {
        return await translate(ids, {
          onItem: (item) => {
            const before = started[type][item.id]
            const current = get().entities[type][item.id]
            const source = series ? 'name' : 'title'
            const target = series ? 'zh_name' : 'zh_title'
            if (current?.[source] === before?.[source] && current?.[target] === before?.[target]) {
              patch(type, { id: item.id, [target]: item[target] })
              changed = true
            }
            onItem(item)
          },
        })
      } finally {
        if (changed) void reconcile(series ? 'autoSeries' : 'autoTitle')
      }
    },
    saveJavSeries: async (original, draft) => {
      const updated = await updateJavSeriesTranslation(original.id, {
        original_name: original.name,
        original_zh_name: original.zh_name ?? '',
        name: draft.source.trim(),
        zh_name: draft.translation.trim(),
      })
      patch('series', updated)
      void reconcile('series')
      return updated
    },
    saveJavStudio: (id, data) => saveProfile('studio', updateJavStudio, id, data),
    saveJavIdol: (id, data) => saveProfile('idol', updateJavIdol, id, data),
    saveJavIdolCover: async (id, data) => {
      const updated = await updateJavIdolCover(id, data)
      patch('idol', updated)
      return updated
    },
    mergeJavIdols: (payload) => merge('idol', mergeJavIdols, payload),
    mergeJavStudios: (payload) => merge('studio', mergeJavStudios, payload),
  }
}
