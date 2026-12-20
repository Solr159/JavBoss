import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useEffect } from 'react'
import VideoTagModal from '@/features/tags/components/VideoTagModal'

export default function VideoTagManager({ open, onClose, tagModalApplyMode }) {
  const { load, ...actions } = useStore((state) => state.videoTagManager)
  const categories = useStore((state) => state.tagCategories)
  useEffect(() => {
    if (open) load().catch(() => {})
  }, [open, load])
  const { tags, toggleTagFilter, setVideoTagIds, videoTagIds } = useStore(
    useShallow((s) => ({
      tags: s.tags,
      toggleTagFilter: s.toggleTagFilter,
      setVideoTagIds: s.setVideoTagIds,
      videoTagIds: s.videoTagIds,
    }))
  )
  return (
    <VideoTagModal
      open={open}
      onClose={onClose}
      tags={tags}
      categories={categories}
      {...actions}
      onToggleFilter={(name) => toggleTagFilter(name)}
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
