import { useEffect } from 'react'
import { useShallow } from 'zustand/react/shallow'
import { useStore } from '@/store'
import { listActions } from '@/query/listActions'

export default function useActiveList(name, enabled) {
  const list = useStore(
    useShallow((state) => ({
      ...state.listViews[name](state),
      ...listActions[name](state),
      waterfallMode: state.waterfallModes[name],
    }))
  )
  const { requestKey, load } = list
  const loadFavorites = useStore((state) => state.loadJavFavoriteGroups)
  useEffect(() => {
    if (!enabled) return
    load()
    if (name !== 'video') loadFavorites(name)
  }, [enabled, name, requestKey, load, loadFavorites])
  return list
}
