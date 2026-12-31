import { createTagCategories } from '@/state/actions/tagCategories'
import { entityBatch } from '@/state/entities/library'
import {
  fetchTags,
  createTag,
  deleteTag,
  deleteTagsBatch,
  renameTag,
  addTagsToVideos,
  removeTagsFromVideos,
  replaceTagsForVideos,
} from '@/features/tags/api'
import {
  fetchJavTags,
  deleteJavTagsBatch,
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
  function removeTags(entities, type, ids) {
    const field = type === 'jav' ? 'javTag' : 'tag'
    const tags = { ...entities[field] }
    for (const id of ids) delete tags[id]
    const batch = entityBatch({ ...entities, [field]: tags })
    for (const item of Object.values(entities[type])) {
      if (item.tags?.some((tag) => ids.has(tag.id)))
        batch.ingest(type, { id: item.id, tags: item.tags.filter((tag) => !ids.has(tag.id)) })
    }
    return batch.entities
  }

  function commitDeletedTags(kind, tagIds) {
    const jav = kind === 'jav'
    const ids = new Set(tagIds)
    const options = jav ? 'javTagOptions' : 'tags'
    const filters = jav ? 'javTags' : 'videoTagIds'
    const resource = jav ? javTags : videoTags
    resource.invalidate()
    // Update filters, pins and relations together so navigation sees only the final query.
    set(
      (state) => {
        const names = new Map(state[options].map((tag) => [tag.id, tag.name]))
        const mutations = tagIds.map((id) =>
          jav ? { kind, id, to: null } : { kind, id, from: names.get(id), to: null }
        )
        return {
          ...(jav && { optionsRevision: state.optionsRevision + 1 }),
          [options]: state[options].filter((tag) => !ids.has(tag.id)),
          [filters]: state[filters].filter((id) => !ids.has(id)),
          entities: removeTags(state.entities, kind, ids),
          pinnedFilters: reconcileTagPins(state.pinnedFilters, mutations),
          tagFilterMutations: [...state.tagFilterMutations, ...mutations],
        }
      },
      false,
      { history: 'replace' }
    )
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
      await deleteTag(id)
      commitDeletedTags('video', [id])
    },
    deleteTagsBatch: async (ids) => {
      await deleteTagsBatch(ids)
      commitDeletedTags('video', ids)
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
      commitDeletedTags('jav', [id])
    },
    deleteJavTagsBatch: async (ids) => {
      await deleteJavTagsBatch(ids)
      commitDeletedTags('jav', ids)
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
