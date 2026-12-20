import { useStore } from '@/store'
import { useEffect } from 'react'
import JavTagModal from '@/features/tags/components/JavTagModal'

export default function JavTagManager({ open, onClose, displayJavTagOptions, applyJavTagFilter }) {
  const { load, ...actions } = useStore((state) => state.javTagManager)
  const categories = useStore((state) => state.javTagCategories)
  useEffect(() => {
    if (open) load().catch(() => {})
  }, [open, load])
  return (
    <JavTagModal
      open={open}
      onClose={onClose}
      tags={displayJavTagOptions}
      categories={categories}
      {...actions}
      onApplyTagFilter={applyJavTagFilter}
    />
  )
}
