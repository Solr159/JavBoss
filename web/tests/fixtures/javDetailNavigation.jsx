import { StrictMode, useCallback, useEffect } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import useNavigationHistory from '@/navigation/useNavigationHistory'
import { JavDetailNavigationContext } from '@/navigation/javDetailNavigation'
import { StudioDetailNavigationContext } from '@/navigation/studioDetailNavigation'
import { SeriesCard } from '@/features/jav/components/JavSeriesView'
import JavGrid from '@/features/jav/components/JavGrid'
import JavDetailRoute from '@/features/jav/components/JavDetailRoute'
import JavStudioDetailModal from '@/features/jav/components/JavStudioDetailModal'
import { useStore } from '@/store'
import useLibraryLinks from '@/navigation/useLibraryLinks'
import { navigationRoute } from '@/navigation/queryState'
import '@/index.css'

const studio = {
  id: 2,
  name: 'Test studio',
  code_prefixes: [{ prefix: 'ABC', work_count: 3 }],
  series: [],
}
const item = {
  id: 1,
  code: 'ABC-001',
  title: 'Test JAV',
  studio,
  series: { id: 3, name: 'Test series' },
  idols: [{ id: 4, name: 'Test actress' }],
  tags: Array.from({ length: 80 }, (_, i) => ({ id: i + 1, name: `Tag ${i + 1}` })),
  videos: [],
  sample_images: ['not_found'],
}
window.testStore = useStore
window.favoriteSelections = { jav: [], series: [] }
window.holdSampleImages = true
window.releaseSampleImages = null
const sampleImages = Array.from({ length: 60 }, (_, i) => ({
  thumbnail_url: `image-${i}`,
  detail_url: `image-${i}`,
}))
window.javDetailRequests = 0
window.fixtureLoadId = Math.random()
window.fetch = async (url) => {
  if (new URL(url, location.origin).pathname === '/jav')
    return Response.json({ items: [item], total: 1 })
  if (String(url).endsWith('/favorite-groups')) {
    const type = String(url).includes('/series/') ? 'series' : 'jav'
    return Response.json({ selected_group_ids: window.favoriteSelections[type] })
  }
  if (String(url) === '/jav/items/1') {
    window.javDetailRequests++
    return Response.json(item)
  }
  if (String(url) === '/jav/studios/2') return Response.json(studio)
  if (String(url).endsWith('/sample-images')) {
    if (window.holdSampleImages)
      return new Promise((resolve) => {
        window.releaseSampleImages = () => {
          window.holdSampleImages = false
          resolve(Response.json({ sample_images: sampleImages }))
        }
      })
    return Response.json({ sample_images: sampleImages })
  }
  return new Response('Not found', { status: 404 })
}
if (!location.search.includes('jav_detail=')) await useStore.getState().loadJavs()

function Fixture() {
  const snapshot = useStore((state) => state.navigation)
  const state = navigationRoute(snapshot)
  const route = useNavigationHistory({ configLoaded: true, initialViewMode: 'jav' })
  useEffect(() => route.schedulePendingScrollRestore(), [route])
  const select = (filters) =>
    route.navigateFromJavDetail(() =>
      useStore.getState().navigateToRoute({ ...state, jav: { ...state.jav, ...filters } })
    )
  const { buildRelatedJavUrl } = useLibraryLinks(route.pathname)
  const actions = {
    buildJavUrl: buildRelatedJavUrl,
    onStudioClick: (value) => select({ studioId: value.id }),
    onSeriesClick: (value) => select({ seriesId: value.id }),
    onIdolClick: (value) =>
      route.navigateFromJavDetail(() => useStore.getState().selectJavIdol(value.id)),
    onTagClick: (value) => select({ tagIds: [value.id] }),
  }
  const { cacheJavDetail } = route
  const cacheDetail = useCallback(
    (loaded) => {
      cacheJavDetail(loaded)
      window.cachedDetail = loaded
    },
    [cacheJavDetail]
  )
  return (
    <StudioDetailNavigationContext.Provider value={route.openStudioDetail}>
      <JavDetailNavigationContext.Provider value={route.openJavDetail}>
        <div style={{ minHeight: 2600 }}>
          <div style={{ width: 400, marginTop: 500 }}>
            {!route.javDetailId && !state.jav.studioId && !state.jav.seriesId ? (
              <JavGrid items={[item]} {...actions} />
            ) : null}
          </div>
          {route.javDetailId ? (
            <JavDetailRoute
              key={route.javDetailId}
              {...actions}
              itemId={route.javDetailId}
              initialItem={route.javDetailItem}
              initialState={route.javDetailState}
              onLoaded={cacheDetail}
              onStateChange={route.saveJavDetailState}
              onClose={route.closeJavDetail}
            />
          ) : null}
          {route.studioDetailId ? (
            <JavStudioDetailModal
              key={route.studioDetailKey}
              studioId={route.studioDetailId}
              initialItem={route.studioDetailItem}
              initialState={route.studioDetailState}
              onLoaded={route.cacheStudioDetail}
              onStateChange={route.saveStudioDetailState}
              onClose={route.closeStudioDetail}
              onSelectStudio={actions.onStudioClick}
              buildJavUrl={actions.buildJavUrl}
            />
          ) : null}
          <div id="favorite-series">
            <SeriesCard item={{ id: 3, name: 'Favorite test series', favorite_count: 0 }} />
          </div>
          <button id="nested-studio" onClick={() => route.openStudioDetail(studio)}>
            Open studio
          </button>
        </div>
      </JavDetailNavigationContext.Provider>
    </StudioDetailNavigationContext.Provider>
  )
}
createRoot(document.getElementById('root')).render(
  <StrictMode>
    <BrowserRouter>
      <Fixture />
    </BrowserRouter>
  </StrictMode>
)
