import { createRoot } from 'react-dom/client'
import DirectoryManager from '@/features/directories/components/DirectoryManager'
import { useStore } from '@/store'
import '@/index.css'

window.confirmDelete = false
window.confirm = (message) => {
  window.confirmMessage = message
  return window.confirmDelete
}
window.deletedLocations = []
window.deleteRequests = []
window.reconciledLocations = []
useStore.setState({
  removeVideoLocations: async (keys) => window.reconciledLocations.push(...keys),
})
window.fetch = async (input, init = {}) => {
  const url = new URL(input, location.origin)
  const path = url.pathname
  if (path.endsWith('/duplicates')) {
    if (window.failLookup) return Response.json({ error_en: 'Lookup failed' }, { status: 500 })
    return Response.json({
      groups: [
        {
          video_id: 1,
          size: 1024,
          duration_sec: 60,
          locations: [
            { id: 11, directory_id: 1, path: '/videos/original.mp4', enabled: true },
            { id: 12, directory_id: 2, path: '/backup/copy.mp4', enabled: true },
            { id: 13, directory_id: 2, path: '/backup/locked.mp4', enabled: true },
          ],
        },
        {
          video_id: 2,
          size: 2048,
          duration_sec: 120,
          locations: [
            { id: 21, directory_id: 1, path: '/videos/other.mp4', enabled: true },
            { id: 22, directory_id: 3, path: '/offline/other.mp4', enabled: true, missing: true },
            { id: 23, directory_id: 4, path: '/disabled/other.mp4', enabled: false },
          ],
        },
        ...(window.extraDuplicateGroups || []),
      ].map((group) => ({
        ...group,
        locations: group.locations.map((loc) => ({
          ...loc,
          filename: loc.filename ?? loc.path.split(/[\\/]/).pop(),
          directory_path: { 1: '/videos', 2: '/backup', 3: '/offline', 4: '/disabled' }[
            loc.directory_id
          ],
        })),
      })),
    })
  }
  if (init.method === 'DELETE') {
    const retainId = url.searchParams.get('retain_location_id')
    window.deleteRequests.push({ path, retainId })
    window.deletedLocations.push(path)
    if (retainId && retainId === window.failRetainedId) {
      return Response.json(
        { error_en: 'Retained video is missing; refresh the results' },
        { status: 409 }
      )
    }
    if (window.holdDelete)
      await new Promise((resolve) => {
        window.finishDelete = resolve
      })
    if (path.endsWith('/13')) return Response.json({ error_en: 'File is locked' }, { status: 500 })
    return Response.json({ status: 'ok' })
  }
  throw new Error(`Unexpected request: ${path}`)
}
createRoot(document.getElementById('root')).render(
  <DirectoryManager open directories={[{ id: 1, path: '/videos', enabled: true }]} />
)
