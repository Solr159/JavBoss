import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import JavSeriesView from '@/features/jav/components/JavSeriesView'
import JavGrid from '@/features/jav/components/JavGrid'
import JavDetailRoute from '@/features/jav/components/JavDetailRoute'
import { StudioCard } from '@/features/jav/components/JavStudioView'
import { useStore } from '@/store'
import '@/index.css'

window.testStore = useStore
window.translationRequests = []
window.savedTranslations = []
const params = new URLSearchParams(location.search)
const automatic = params.has('automatic')
const preview = params.get('preview')
window.seriesNavigations = 0
window.previewRequests = 0
let savedSeries = { id: 1, name: '雨の日', zh_name: preview ? '旧译名' : '', work_count: 2 }
const jav = { id: 1, code: 'TEST-001', title: 'Preview test', series: savedSeries, videos: [] }
const studio = { id: 7, name: 'Preview studio', series: [savedSeries] }
const selectSeries = () => window.seriesNavigations++
const noop = () => {}
useStore.setState({
  config: {
    jav_title_translation_enabled: 'false',
    jav_series_translation_enabled: 'true',
    jav_series_translation_auto_enabled: String(automatic),
    jav_title_translation_provider: 'custom',
    jav_title_translation_profiles: JSON.stringify({ custom: { model: 'local' } }),
  },
  javItems: preview === 'detail' ? [] : [jav],
  studioItems: [studio],
  seriesItems: [savedSeries, { id: 2, name: 'Original two', zh_name: '人工译名', work_count: 1 }],
})
window.fetch = async (input, init) => {
  const path = new URL(input, location.origin).pathname
  if (path === '/jav/series-translation/items') {
    const { ids } = JSON.parse(init.body)
    window.translationRequests.push(ids)
    return new Response(
      ids
        .map((id) => JSON.stringify({ item: { id, name: '雨の日', zh_name: '自动系列译名' } }))
        .join('\n') + '\n{"done":true}\n',
      { headers: { 'Content-Type': 'application/x-ndjson' } }
    )
  }
  if (path === '/jav/series/1/name-translation') {
    window.previewPayload = JSON.parse(init.body)
    if (window.translationFailure)
      return Response.json({ error_en: 'Translation failed' }, { status: 502 })
    return Response.json({ id: 1, name: window.previewPayload.name, zh_name: 'AI 系列译名' })
  }
  if (path === '/jav/series/1' && init?.method !== 'PATCH') {
    window.previewRequests++
    const snapshot = { ...savedSeries }
    if (window.holdPreview)
      return new Promise((resolve) => {
        window.releasePreview = () => resolve(Response.json(snapshot))
      })
    return Response.json(snapshot)
  }
  if (path === '/jav/series/1' && init?.method === 'PATCH') {
    const payload = JSON.parse(init.body)
    window.savedTranslations.push(payload)
    if (window.seriesConflict)
      return Response.json({ error_en: 'The series changed. Reopen the editor.' }, { status: 409 })
    const { name, zh_name } = payload
    savedSeries = { ...savedSeries, name, zh_name }
    return Response.json({ id: 1, name, zh_name })
  }
  throw new Error(`Unexpected request: ${path}`)
}

function Fixture() {
  const items = useStore((state) => state.seriesItems)
  const javItems = useStore((state) => state.javItems)
  const studioItems = useStore((state) => state.studioItems)
  if (preview === 'jav') return <JavGrid items={javItems} onSeriesClick={selectSeries} />
  if (preview === 'studio')
    return <StudioCard item={studioItems[0]} onSelectSeries={selectSeries} />
  if (preview === 'detail')
    return (
      <JavDetailRoute
        itemId={1}
        initialItem={jav}
        onLoaded={noop}
        initialState={{ scrollTop: 0 }}
        onStateChange={noop}
        onClose={noop}
        onSeriesClick={selectSeries}
      />
    )
  return (
    <JavSeriesView
      items={items}
      page={1}
      lastPage={1}
      totalItems={2}
      onSelectSeries={selectSeries}
    />
  )
}
createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Fixture />
  </StrictMode>
)
