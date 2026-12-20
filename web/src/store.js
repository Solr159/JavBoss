import { withLibraryEntities } from '@/state/entities/library'
import { createLibraryActions } from '@/state/actions/catalog'
import { normalizePinnedFilters } from '@/state/pinnedFilters'
import { createListResources } from '@/query/createListResources'
import { createVideoSlice } from '@/state/createVideoSlice'
import { createJavSlice } from '@/state/createJavSlice'
import { createNavigationSlice } from '@/state/createNavigationSlice'
import { createFavoriteSlice } from '@/state/createFavoriteSlice'
import { createCatalogSlice } from '@/state/createCatalogSlice'
import { createConfigSlice } from '@/state/createConfigSlice'
import { createTagSlice } from '@/state/createTagSlice'
import { createDirectorySlice } from '@/state/createDirectorySlice'
import { create } from 'zustand'
import { persist, createJSONStorage } from 'zustand/middleware'
import { withNavigation } from '@/navigation/createNavigationState'
import { createWatchedTimeSlice } from '@/state/createWatchedTimeSlice'

export { videoSelectionKey } from '@/state/model'

function createBaseAppState(set, get) {
  const lists = createListResources({ set, get })
  const invalidateDirectoryScopedRequests = () => {
    Object.values(lists).forEach((list) => list.invalidate())
    get().details.invalidate()
    get().invalidateTagRequests()
    get().invalidateFavoriteRequests()
  }
  return {
    listViews: Object.fromEntries(Object.entries(lists).map(([name, list]) => [name, list.select])),
    ...createLibraryActions({ set, get, lists }),
    ...createWatchedTimeSlice({ set }),
    ...createVideoSlice({ set, get, lists }),
    ...createJavSlice({ set, get, lists }),
    ...createNavigationSlice({ set }),
    ...createFavoriteSlice({ set, get }),
    ...createCatalogSlice({ set, lists }),
    ...createConfigSlice({ get, set }),
    ...createTagSlice({ get, set }),
    ...createDirectorySlice({ set, get, invalidateDirectoryScopedRequests }),
  }
}
export const createAppState = withLibraryEntities(withNavigation(createBaseAppState))
export const useStore = create(
  typeof window === 'undefined'
    ? createAppState
    : persist(createAppState, {
        name: 'javboss-filter-pins',
        storage: createJSONStorage(() => sessionStorage),
        merge: (saved, current) => ({
          ...current,
          navigation: { ...current.navigation, pins: normalizePinnedFilters(saved?.pinnedFilters) },
          tagFilterMutations: saved?.tagFilterMutations || [],
          deletedFavoriteGroups: saved?.deletedFavoriteGroups || {},
        }),
        partialize: (state) => ({
          pinnedFilters: state.navigation.pins,
          tagFilterMutations: state.tagFilterMutations,
          deletedFavoriteGroups: state.deletedFavoriteGroups,
        }),
      })
)
