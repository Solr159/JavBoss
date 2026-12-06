import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useState, useCallback, useEffect } from 'react'
import {
  fetchTagCategories,
  assignTagsCategory,
  createTagCategory,
  reorderTagCategories,
  renameTagCategory,
  deleteTagCategory,
} from '@/features/tags/api'
import VideoTagModal from '@/features/tags/components/VideoTagModal'

export default function VideoTagManager({ open, onClose, tagModalApplyMode }) {
  const {
    tags,
    toggleTagFilter,
    createTag,
    loadTags,
    renameTag,
    deleteTag,
    setVideoTagIds,
    videoTagIds,
  } = useStore(
    useShallow((s) => ({
      tags: s.tags,
      toggleTagFilter: s.toggleTagFilter,
      createTag: s.createTag,
      loadTags: s.loadTags,
      renameTag: s.renameTag,
      deleteTag: s.deleteTag,
      setVideoTagIds: s.setVideoTagIds,
      videoTagIds: s.videoTagIds,
    }))
  )
  const [tagCategories, setTagCategories] = useState([])
  const loadTagCategories = useCallback(async () => {
    const categories = await fetchTagCategories()
    setTagCategories(Array.isArray(categories) ? categories : [])
    return categories
  }, [])
  useEffect(() => {
    loadTagCategories().catch(() => setTagCategories([]))
  }, [loadTagCategories])
  return (
    <VideoTagModal
      open={open}
      onClose={onClose}
      tags={tags}
      categories={tagCategories}
      onToggleFilter={(name) => toggleTagFilter(name)}
      onCreateTag={async (name, categoryId) => {
        const tag = await createTag(name)
        await assignTagsCategory([tag.id], categoryId)
        await loadTags()
        return tag
      }}
      onCreateCategory={async (name) => {
        const category = await createTagCategory(name)
        await loadTagCategories()
        return category
      }}
      onReorderCategories={async (categoryIds) => {
        await reorderTagCategories(categoryIds)
        await loadTagCategories()
      }}
      onRenameCategory={async (id, name) => {
        await renameTagCategory(id, name)
        await Promise.all([loadTags(), loadTagCategories()])
      }}
      onDeleteCategory={async (id) => {
        await deleteTagCategory(id)
        await Promise.all([loadTags(), loadTagCategories()])
      }}
      onAssignCategory={async (tagIds, categoryId) => {
        await assignTagsCategory(tagIds, categoryId)
        await Promise.all([loadTags(), loadTagCategories()])
      }}
      onRenameTag={async (id, name) => {
        await renameTag(id, name)
        await loadTags()
      }}
      onDeleteTag={async (tag) => {
        const id = typeof tag === 'object' ? tag?.id : tag
        if (!id) return
        await deleteTag(id)
        await loadTags()
      }}
      onApplyTagFilter={(names) => {
        if (tagModalApplyMode === 'append') {
          setVideoTagIds([...videoTagIds, ...names])
          return
        }
        useStore.getState().updateQuery({
          searchTerm: '',
          videoTagIds: names,
          videoTempSort: '',
          randomMode: false,
          page: 1,
        })
      }}
    />
  )
}
