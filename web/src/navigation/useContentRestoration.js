import { useStore } from '@/store'
import { useEffect } from 'react'

export default function useContentRestoration({
  list,
  hydrated,
  configLoaded,
  pendingScrollRestoreRef,
  schedulePendingScrollRestore,
}) {
  const { loading, loadingMore, error, items, hasMore, onLoadMore, waterfallMode } = list
  const emptyLibrary = useStore(
    (state) => !state.loading && state.directories?.length === 0 && state.videos?.length === 0
  )

  useEffect(() => {
    const pending = pendingScrollRestoreRef.current
    if (!hydrated || !configLoaded || !pending || loading || loadingMore) return
    const maxY = Math.max(
      0,
      Math.max(document.documentElement.scrollHeight, document.body.scrollHeight) -
        window.innerHeight
    )
    if (waterfallMode && hasMore && !error && (pending.y || 0) > maxY + 24) {
      onLoadMore()
      return
    }
    schedulePendingScrollRestore()
  }, [
    configLoaded,
    hydrated,
    items.length,
    loading,
    loadingMore,
    error,
    waterfallMode,
    hasMore,
    onLoadMore,
    pendingScrollRestoreRef,
    schedulePendingScrollRestore,
  ])
  return {
    activeError: error,
    showDirectorySetupHint: hydrated && configLoaded && !loading && !error && emptyLibrary,
  }
}
