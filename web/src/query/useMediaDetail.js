import { useEffect, useState } from 'react'
import { useStore } from '@/store'
import { useMediaItem } from '@/state/entities/useMediaItem'
import { directoryScopeKey } from '@/query/listQueries'
import { getErrorMessage } from '@/utils/errors'

export function useMediaDetail(type, id, initialItem) {
  const details = useStore((state) => state.details)
  const scope = useStore(directoryScopeKey)
  const revision = useStore((state) => state.detailRevisions[type])
  // Routes are keyed by ID. Only the opening work card can satisfy the first
  // load. After invalidation the detail endpoint owns the visible file list.
  const [result, setResult] = useState(() => {
    const state = useStore.getState()
    const list = type === 'jav' ? state.listViews.jav(state) : null
    const card = list?.fresh && list.items.find((row) => Number(row.id) === id)
    const seed = card || (Number(initialItem?.id) === id ? initialItem : null)
    return { scope, item: seed, revision: type === 'jav' && seed ? revision : null }
  })
  const current = result.scope === scope ? result : null
  const loading = current?.revision !== revision
  const item = useMediaItem(type, current?.item)
  // Studio summaries remain usable offline. An invalidated work may list deleted files.
  const fallback = type === 'studio' ? current?.item : null

  useEffect(() => (item ? details.retain(type, item) : undefined), [type, item, details])

  useEffect(() => {
    if (!loading) return
    let cancelled = false
    details
      .load(type, { id }, { force: true })
      .then((item) => {
        if (!cancelled && item) setResult({ scope, revision, item })
      })
      .catch((err) => {
        if (!cancelled) setResult({ scope, revision, item: fallback, error: getErrorMessage(err) })
      })
    return () => {
      cancelled = true
    }
  }, [type, id, scope, revision, details, loading, fallback])

  return { item, loading, error: current?.error }
}
