import TagManagementModal from '@/features/tags/components/TagManagementModal'

export default function VideoTagModal({ onToggleFilter, onApplyTagFilter, ...props }) {
  return (
    <TagManagementModal
      {...props}
      tagClassName={() => 'skeuo-tag--video'}
      onApplyTagFilter={
        onApplyTagFilter ||
        ((ids) => {
          if (ids.length === 1) onToggleFilter?.(ids[0])
        })
      }
    />
  )
}
