import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import JavIdolSidebar from '@/features/jav/components/JavIdolSidebar'
import { buildJavQueryLink } from '@/navigation/queryLinks'
import { useStore } from '@/store'
import '@/index.css'

window.testStore = useStore
window.sidebarLinkBuilds = []
const items = Array.from({ length: 120 }, (_, index) => ({
  id: index + 1,
  name: `Idol ${index + 1}`,
  chinese_name: `Chinese ${index + 1}`,
  work_count: 120 - index,
}))
window.fetch = async (input) =>
  Response.json(new URL(input, location.origin).pathname === '/jav/idols/sidebar' ? { items } : {})
useStore.getState().updateQuery({ viewMode: 'jav', javTab: 'list', javIdolIds: [1] })

const buildJavUrl = (options) => {
  window.sidebarLinkBuilds.push(options.idolIds[0])
  return buildJavQueryLink(useStore.getState(), options, location.pathname)
}

function Parent() {
  const loading = useStore((state) => state.javLoading)
  return (
    <section aria-busy={loading} style={{ width: 160 }}>
      <JavIdolSidebar buildJavUrl={buildJavUrl} />
    </section>
  )
}

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Parent />
  </StrictMode>
)
