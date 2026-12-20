import { useMemo } from 'react'
import { useStore } from '@/store'
import { resolveEntity } from '@/state/entities/library'

export function useMediaItem(type, item) {
  // Zustand selectors must return the same snapshot on repeated reads.
  const select = useMemo(() => {
    let previous, resolved
    return ({ entities }) => {
      if (previous !== entities) {
        resolved = resolveEntity(entities, type, item)
        previous = entities
      }
      return resolved
    }
  }, [type, item])
  return useStore(select)
}
