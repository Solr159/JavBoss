import useLibraryLinks from '@/navigation/useLibraryLinks'
import { useStore } from '@/store'
import { normalizeInitialViewMode } from '@/utils/config'
import useNavigationHistory from '@/navigation/useNavigationHistory'

export default function useLibraryRoute({ configLoaded }) {
  const initialViewMode = useStore((state) =>
    normalizeInitialViewMode(state.config?.initial_view_mode)
  )
  const hydrated = useStore((state) => state.navigationReady)
  const navigation = useNavigationHistory({ configLoaded, initialViewMode })
  const links = useLibraryLinks(navigation.pathname)
  return { ...navigation, hydrated, ...links }
}
