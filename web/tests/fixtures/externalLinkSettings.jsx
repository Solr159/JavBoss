import { createRoot } from 'react-dom/client'
import { useState } from 'react'
import { MemoryRouter } from 'react-router-dom'
import ExternalLinkSettings from '@/features/settings/components/ExternalLinkSettings'
import DisplaySettings from '@/features/settings/components/DisplaySettings'
import JavCard from '@/features/jav/components/JavCard'
import JavDetail from '@/features/jav/components/JavDetail'
import { useStore } from '@/store'
import '@/index.css'

window.testStore = useStore
window.configRequests = []
window.failSave = false
const stored = localStorage.getItem('external-link-test-config')
useStore.setState({ config: stored ? { jav_external_links: stored } : {} })
window.fetch = async (input, init = {}) => {
  const url = new URL(String(input), location.origin)
  if (url.pathname === '/config' && init.method === 'PATCH') {
    const payload = JSON.parse(init.body)
    window.configRequests.push(payload)
    if (window.failSave) return Response.json({ error_en: 'Save failed' }, { status: 500 })
    const raw = JSON.stringify(payload.jav_external_links)
    localStorage.setItem('external-link-test-config', raw)
    return Response.json({ jav_external_links: raw })
  }
  return Response.json({})
}

function SettingsFixture() {
  const [open, setOpen] = useState(true)
  if (new URLSearchParams(location.search).has('detail'))
    return (
      <JavDetail
        item={{ id: 3, code: 'ABC-123', title: 'Example' }}
        detailView={{ onClose() {} }}
      />
    )
  if (!new URLSearchParams(location.search).has('display')) return <ExternalLinkSettings />
  return open ? <DisplaySettings initialTab="jav" onClose={() => setOpen(false)} /> : null
}

createRoot(document.getElementById('root')).render(
  <MemoryRouter>
    <main className="mx-auto max-w-3xl space-y-8 p-5">
      <SettingsFixture />
      <div className="grid grid-cols-2 gap-4">
        {[false, true].map((uncensored) => (
          <div key={String(uncensored)} data-category={uncensored ? 'uncensored' : 'censored'}>
            <JavCard
              item={{
                id: uncensored ? 2 : 1,
                code: 'ABC-123',
                title: 'Example',
                is_uncensored: uncensored,
              }}
            />
          </div>
        ))}
      </div>
    </main>
  </MemoryRouter>
)
