import { useCallback } from 'react'
import { useStore } from '@/store'
import { normalizeInitialViewMode } from '@/utils/config'
import useNavigationHistory from '@/navigation/useNavigationHistory'
import { buildVideoQueryLink, buildJavQueryLink } from '@/navigation/queryLinks'

export default function useLibraryRoute({ configLoaded }) {
  const initialViewMode = useStore((state) =>
    normalizeInitialViewMode(state.config?.initial_view_mode)
  )
  const hydrated = useStore((state) => state.navigationReady)
  const navigation = useNavigationHistory({ configLoaded, initialViewMode })
  const { pathname } = navigation
  const buildVideoUrl = useCallback(
    (options) => buildVideoQueryLink(useStore.getState(), options, pathname),
    [pathname]
  )
  const buildJavUrl = useCallback(
    (options) => buildJavQueryLink(useStore.getState(), options, pathname),
    [pathname]
  )
  return { ...navigation, hydrated, buildVideoUrl, buildJavUrl }
}
