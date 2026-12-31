import {
  fetchTagCategories,
  createTagCategory,
  reorderTagCategories,
  renameTagCategory,
  deleteTagCategory,
  assignTagsCategory,
  createTag,
} from '@/features/tags/api'
import {
  fetchJavTagCategories,
  createJavTagCategory,
  reorderJavTagCategories,
  renameJavTagCategory,
  deleteJavTagCategory,
  assignJavTagsCategory,
  createJavTag,
  organizeJavTags,
} from '@/features/jav/api'

export function createTagCategories({ set, get }, type) {
  const jav = type === 'jav'
  const field = jav ? 'javTagCategories' : 'tagCategories'
  let generation = 0
  async function load() {
    const request = ++generation
    const categories = await (jav ? fetchJavTagCategories : fetchTagCategories)()
    if (request === generation) set({ [field]: Array.isArray(categories) ? categories : [] })
  }
  const refresh = () => (jav ? get().loadJavTags : get().loadTags)({ force: true })
  const mutate =
    (action, refreshTags = true) =>
    async (...args) => {
      const result = await action(...args)
      await Promise.all([load(), refreshTags && refresh()])
      return result
    }
  const assign = jav ? assignJavTagsCategory : assignTagsCategory
  return {
    load,
    onCreateCategory: mutate(jav ? createJavTagCategory : createTagCategory, false),
    onReorderCategories: mutate(jav ? reorderJavTagCategories : reorderTagCategories, false),
    onRenameCategory: mutate(jav ? renameJavTagCategory : renameTagCategory),
    onDeleteCategory: mutate(jav ? deleteJavTagCategory : deleteTagCategory),
    onAssignCategory: mutate(assign),
    onOrganizeTags: jav ? mutate(organizeJavTags) : undefined,
    onCreateTag: async (name, categoryId) => {
      const tag = await (jav ? createJavTag : createTag)(name)
      try {
        await assign([tag.id], categoryId)
      } finally {
        await refresh()
      }
      return tag
    },
    onRenameTag: async (id, name) => {
      await (jav ? get().renameJavTag : get().renameTag)(id, name)
      await refresh()
    },
    onDeleteTags: async (ids) => {
      await (jav ? get().deleteJavTagsBatch : get().deleteTagsBatch)(ids)
      await refresh()
    },
    onDeleteTag: async (tag) => {
      const id = typeof tag === 'object' ? tag?.id : tag
      if (!id) return
      await (jav ? get().deleteJavTag : get().deleteTag)(id)
      await refresh()
    },
  }
}
