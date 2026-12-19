import { useCallback, useMemo } from 'react'
import { useShallow } from 'zustand/react/shallow'
import { useStore } from '@/store'
import { buildVideoQueryLink, buildJavQueryLink, buildJavListLink } from '@/navigation/queryLinks'

// Rendered hrefs must change with their inputs, even behind React.memo.
export default function useLibraryLinks(pathname) {
  const current = useStore(
    useShallow(
      ({ navigation, javTab, pinnedFilters, tagFilterMutations, deletedFavoriteGroups }) => ({
        navigation,
        javTab,
        pinnedFilters,
        tagFilterMutations,
        deletedFavoriteGroups,
      })
    )
  )
  const buildVideoUrl = useCallback(
    (options) => buildVideoQueryLink(current, options, pathname),
    [current, pathname]
  )
  const buildJavUrl = useCallback(
    (options) => buildJavQueryLink(current, options, pathname),
    [current, pathname]
  )

  // A fresh works list inherits only its own pins. Card links also retain
  // the current favorite group, while the idol sidebar clears it.
  const pins = current.pinnedFilters['jav-list']
  const deleted = current.deletedFavoriteGroups.jav
  const tagFilterMutations = useStore(
    useShallow((state) => state.tagFilterMutations.filter((mutation) => mutation.kind === 'jav'))
  )
  const listContext = useMemo(
    () => ({
      pinnedFilters: { 'jav-list': pins },
      tagFilterMutations,
      deletedFavoriteGroups: { jav: deleted },
    }),
    [pins, tagFilterMutations, deleted]
  )
  const buildJavListUrl = useCallback(
    (filters) => buildJavListLink(listContext, filters, pathname),
    [listContext, pathname]
  )
  const { favoriteGroupId } = current.navigation.pages['jav-list']
  const buildRelatedJavUrl = useCallback(
    (filters) => buildJavListUrl({ favoriteGroupId, ...filters }),
    [buildJavListUrl, favoriteGroupId]
  )
  const buildResetJavUrl = useCallback(
    (filters) => buildJavListLink({}, { ...filters, reset: true }, pathname),
    [pathname]
  )
  return { buildVideoUrl, buildJavUrl, buildJavListUrl, buildRelatedJavUrl, buildResetJavUrl }
}
