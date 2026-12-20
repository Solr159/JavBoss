import { createTagCategories } from '@/state/actions/tagCategories'
import { entityBatch } from '@/state/entities/library'
import {
  fetchTags,
  createTag,
  deleteTag,
  renameTag,
  addTagsToVideos,
  removeTagsFromVideos,
  replaceTagsForVideos,
} from '@/features/tags/api'
import {
  fetchJavTags,
  deleteJavTag as deleteJavTagRequest,
  createJavTag,
  renameJavTag,
  addJavTagsToJavs,
} from '@/features/jav/api'
import { reconcileTagPins } from '@/features/tags/tagFilterMutations'
import { getErrorMessage } from '@/utils/errors'
import { selectedVideoContentIds } from '@/state/model'

export function createTagSlice({ get, set }) {
  function tagResource(jav) {
    let lastKey, pending
    function invalidate() {
      lastKey = pending = undefined
    }
    function load({ force, skipUnchanged } = {}) {
      const key = jav ? 'jav' : Boolean(get().videoHideJav)
      if (!force && pending?.key === key) return pending.promise
      if (!force && skipUnchanged && lastKey === key && !pending) return Promise.resolve(null)
      const request = { key }
      pending = request
      request.promise = (jav ? fetchJavTags() : fetchTags({ hideJav: key }))
        .then((tags) => {
          if (pending !== request) return null
          lastKey = key
          const batch = entityBatch(get().entities)
          for (const tag of tags) batch.ingest(jav ? 'javTag' : 'tag', tag)
          set({ [jav ? 'javTagOptions' : 'tags']: tags, entities: batch.entities })
          return tags
        })
        .catch((error) => {
          if (pending === request) set({ [jav ? 'javError' : 'error']: getErrorMessage(error) })
          return null
        })
        .finally(() => {
          if (pending === request) pending = undefined
        })
      return request.promise
    }
    return { load, invalidate }
  }
  const videoTags = tagResource(false)
  const javTags = tagResource(true)
  function removeTag(entities, type, id) {
    const field = type === 'jav' ? 'javTag' : 'tag'
    const tags = { ...entities[field] }
    delete tags[id]
    const batch = entityBatch({ ...entities, [field]: tags })
    for (const item of Object.values(entities[type])) {
      if (item.tags?.some((tag) => tag.id === id))
        batch.ingest(type, { id: item.id, tags: item.tags.filter((tag) => tag.id !== id) })
    }
    return batch.entities
  }
  return {
    tagCategories: [],
    javTagCategories: [],
    videoTagManager: createTagCategories({ get, set }, 'video'),
    javTagManager: createTagCategories({ get, set }, 'jav'),
    saveVideoTags: async (ids, tagIds, mode) => {
      if (mode === 'replace') await replaceTagsForVideos(ids, tagIds)
      else if (mode === 'remove') await removeTagsFromVideos(tagIds, ids)
      else await addTagsToVideos(tagIds, ids)
      const state = get()
      const chosen = new Set(tagIds)
      const additions = state.tags.filter((tag) => chosen.has(tag.id))
      const items = ids.map((id) => {
        const previous = state.entities.video[id]?.tags || []
        const tags =
          mode === 'replace'
            ? additions
            : mode === 'remove'
              ? previous.filter((tag) => !chosen.has(tag.id))
              : [...new Map([...previous, ...additions].map((tag) => [tag.id, tag])).values()]
        return { id, tags }
      })
      state.acceptMediaResponse('video', items, undefined, false)
      await state.reconcileMedia('videoTags')
    },
    addJavTags: async (ids, tagIds) => {
      await addJavTagsToJavs(tagIds, ids)
      const state = get()
      const additions = state.javTagOptions.filter((tag) => tagIds.includes(Number(tag.id)))
      const items = ids.map((id) => {
        const previous = state.entities.jav[id]?.tags || []
        const existing = new Set(previous.map((tag) => tag.id))
        return { id, tags: [...previous, ...additions.filter((tag) => !existing.has(tag.id))] }
      })
      state.acceptMediaResponse('jav', items, undefined, false)
      await state.reconcileMedia('javTags')
    },
    createJavTag: async (name) => {
      const tag = await createJavTag(name)
      void get().loadJavTags({ force: true })
      return tag
    },
    renameJavTag: async (id, name) => {
      await renameJavTag(id, name)
      javTags.invalidate()
      const state = get()
      const batch = entityBatch(state.entities)
      batch.ingest('javTag', { id, name })
      set({ entities: batch.entities, optionsRevision: state.optionsRevision + 1 })
    },
    tags: [],
    javTagOptions: [],
    tagFilterMutations: [],
    loadTags: videoTags.load,
    loadJavTags: javTags.load,
    createTag: async (name) => {
      const tag = await createTag(name)
      videoTags.invalidate()
      const batch = entityBatch(get().entities)
      batch.ingest('tag', tag)
      set({ tags: [...get().tags, tag], entities: batch.entities })
      return tag
    },
    deleteTag: async (id) => {
      const oldName = get().tags.find((tag) => tag.id === id)?.name
      await deleteTag(id)
      // Filter IDs, pins and relations change in one commit. A changed query
      // key already triggers its own list load through the navigation adapter.
      videoTags.invalidate()
      set(
        (state) => {
          const mutation = { kind: 'video', id, from: oldName, to: null }
          return {
            tags: state.tags.filter((tag) => tag.id !== id),
            entities: removeTag(state.entities, 'video', id),
            videoTagIds: state.videoTagIds.filter((tagId) => tagId !== id),
            pinnedFilters: reconcileTagPins(state.pinnedFilters, [mutation]),
            tagFilterMutations: [...state.tagFilterMutations, mutation],
          }
        },
        false,
        { history: 'replace' }
      )
    },
    renameTag: async (id, name) => {
      const oldName = get().tags.find((tag) => tag.id === id)?.name
      await renameTag(id, name)
      videoTags.invalidate()
      set(
        (state) => {
          const mutation = { kind: 'video', id, from: oldName, to: name }
          const batch = entityBatch(state.entities)
          batch.ingest('tag', { id, name })
          return {
            entities: batch.entities,
            pinnedFilters: reconcileTagPins(state.pinnedFilters, [mutation]),
            tagFilterMutations: [...state.tagFilterMutations, mutation],
          }
        },
        false,
        { history: 'replace' }
      )
    },
    deleteJavTag: async (id) => {
      await deleteJavTagRequest(id)
      javTags.invalidate()
      set(
        (state) => {
          const mutation = { kind: 'jav', id, to: null }
          return {
            optionsRevision: state.optionsRevision + 1,
            javTagOptions: state.javTagOptions.filter((tag) => tag.id !== id),
            entities: removeTag(state.entities, 'jav', id),
            javTags: state.javTags.filter((tagId) => tagId !== id),
            pinnedFilters: reconcileTagPins(state.pinnedFilters, [mutation]),
            tagFilterMutations: [...state.tagFilterMutations, mutation],
          }
        },
        false,
        { history: 'replace' }
      )
    },
    addTagToSelection: async (tagId) => {
      const ids = selectedVideoContentIds(get())
      if (ids.length === 0) return
      await get().saveVideoTags(ids, [tagId], 'add')
    },
    removeTagFromSelection: async (tagId) => {
      const ids = selectedVideoContentIds(get())
      if (ids.length === 0) return
      await get().saveVideoTags(ids, [tagId], 'remove')
    },
    invalidateTagRequests: () => {
      videoTags.invalidate()
      javTags.invalidate()
    },
  }
}
