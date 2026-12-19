import VideoCard from '@/features/video/components/VideoCard'
import { videoSelectionKey } from '@/store'

export default function VideoGrid({ videos, selectedIds, onToggleSelect, ...actions }) {
  return (
    <div
      className="grid gap-4"
      style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(15rem, 1fr))' }}
    >
      {videos.map((v) => (
        <VideoCard
          key={videoSelectionKey(v)}
          video={v}
          checked={selectedIds.has(videoSelectionKey(v))}
          onToggle={onToggleSelect}
          {...actions}
        />
      ))}
    </div>
  )
}
