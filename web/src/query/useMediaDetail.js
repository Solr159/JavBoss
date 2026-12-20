import { useEffect, useState } from 'react'
import { useStore } from '@/store'
import { useMediaItem } from '@/state/entities/useMediaItem'
import { directoryScopeKey, javQueryKey } from '@/query/listQueries'
import { getErrorMessage } from '@/utils/errors'

// A directory change retires both the pending request and its displayed seed.
// Re-read even when the URL and the currently selected entity have not changed.
export function useMediaDetail(type, id, initialItem) {
  const details = useStore((state) => state.details)
  const scope = useStore(directoryScopeKey)
  const revision = useStore((state) => state.detailRevisions[type])
  const listed = useStore((state) => {
    if (type !== 'jav' || (state.javItemsKey && state.javItemsKey !== javQueryKey(state))) return
    return state.javItems.find((row) => Number(row.id) === id)
  })
  // The navigation cache is updated by this dialog. Only use it as an opening seed.
  const [result, setResult] = useState(() => {
    const item = Number(initialItem?.id) === id ? initialItem : null
    // Work cards contain full details. Studio cards only contain a summary.
    return { id, scope, revision, item, complete: type === 'jav' && Boolean(item) }
  })
  const current = result.id === id && result.scope === scope ? result : null
  const ready = current?.complete && current.revision === revision
  const item = useMediaItem(type, listed || current?.item)

  useEffect(() => (item ? details.retain(type, item) : undefined), [type, item, details])

  useEffect(() => {
    const key = { id, scope, revision, complete: true }
    if (listed) {
      setResult({ ...key, item: listed })
      return
    }
    if (ready) return
    let cancelled = false
    details
      .load(type, { id }, { force: type === 'studio' })
      .then((loaded) => {
        if (!cancelled && loaded) setResult({ ...key, item: loaded })
      })
      .catch((err) => {
        if (!cancelled)
          setResult((previous) => ({
            ...key,
            item: previous.scope === scope && previous.id === id ? previous.item : null,
            error: getErrorMessage(err),
          }))
      })
    return () => {
      cancelled = true
    }
  }, [type, id, scope, revision, details, listed, ready])

  return { item, loading: !ready && !listed, error: ready ? current.error : '' }
}
