import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import JavIdolSidebar from '@/features/jav/components/JavIdolSidebar'
import { buildJavQueryLink } from '@/navigation/queryLinks'
import { useStore } from '@/store'
import { deleteJavVideos, updateJavIdol } from '@/features/jav/api'
import { deleteVideoLocation } from '@/features/video/api'
import useListDisplay from '@/query/useListDisplay'
import '@/index.css'

window.testStore = useStore
window.libraryApi = { deleteJavVideos, deleteVideoLocation, updateJavIdol }
window.sidebarLinkBuilds = []
window.sidebarRequests = []
const count = Number(new URLSearchParams(location.search).get('count')) || 120
const items = Array.from({ length: count }, (_, index) => ({
  id: index + 1,
  name: `Idol ${index + 1}`,
  chinese_name: `Chinese ${index + 1}`,
  work_count: count - index,
}))
window.sidebarItems = items
window.pendingSidebarRequests = []
window.fetch = async (input, init) => {
  const url = new URL(input, location.origin)
  if (url.pathname !== '/jav/idols/sidebar') return Response.json({})
  window.sidebarRequests.push(url.search)
  const search = url.searchParams.get('search')
  const response = Response.json({
    items: search
      ? window.sidebarItems.filter((item) => item.name === search)
      : window.sidebarItems,
  })
  if (window.deferSidebarRequests) {
    // Deliberately allow aborted responses to finish to test stale-response rejection.
    await new Promise((resolve) =>
      window.pendingSidebarRequests.push({ resolve, signal: init.signal })
    )
  }
  return response
}
useStore.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javIdolIds: [1] })

const buildJavUrl = (options) => {
  window.sidebarLinkBuilds.push(options.idolIds[0])
  return buildJavQueryLink(useStore.getState(), options, location.pathname)
}

function Parent() {
  const loading = useStore((state) => state.javLoading)
  const { forceReloadJavByTab } = useListDisplay({ configLoaded: true, hydrated: true })
  return (
    <section aria-busy={loading} style={{ width: 160 }}>
      <button
        className="absolute right-0 top-0"
        onClick={() => forceReloadJavByTab('list')}
        aria-label="Refresh library"
      >
        Refresh
      </button>
      <JavIdolSidebar buildJavUrl={buildJavUrl} />
    </section>
  )
}

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Parent />
  </StrictMode>
)
