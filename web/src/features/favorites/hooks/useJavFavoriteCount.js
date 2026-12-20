import { useEffect } from 'react'
import { useStore } from '@/store'

// Invalidations also reach mounted previews and details outside the active list.
export default function useJavFavoriteCount(type, item) {
  const id = Number(item?.id)
  const saved = useStore((state) => state.favoriteCountsByType[type]?.[id])
  const revision = useStore((state) => state.favoriteCountsRevision[type] || 0)
  useEffect(() => {
    if (!id || !revision || saved !== undefined) return undefined
    const state = useStore.getState()
    // The list resource already refreshes all visible rows in one request.
    if (!state[type + 'Items'].includes(item)) {
      void state.loadFavoriteCount(type, id)
    }
  }, [id, item, revision, saved, type])
  return saved ?? (Number(item?.favorite_count) || 0)
}
