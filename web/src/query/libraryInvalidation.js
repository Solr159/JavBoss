import { create } from 'zustand'
import { apiFetch } from '@/api/client'
import { directoryScopeKey } from '@/query/listQueries'

// Independent of the application store so API helpers can publish changes without cycles.
export const useLibraryRevision = create(() => ({ revision: 0 }))
let batchDepth = 0
let batchChanged = false

export function invalidateLibrary() {
  if (batchDepth) {
    batchChanged = true
    return
  }
  useLibraryRevision.setState((state) => ({ revision: state.revision + 1 }))
}

export async function batchLibraryMutations(mutate) {
  batchDepth += 1
  try {
    return await mutate()
  } finally {
    batchDepth -= 1
    if (!batchDepth && batchChanged) {
      batchChanged = false
      invalidateLibrary()
    }
  }
}

// Opt in at the domain API boundary, not at individual modal/save callbacks.
export async function fetchLibraryMutation(input, init, affectsSidebar = true) {
  const response = await apiFetch(input, init)
  if (response.ok && affectsSidebar) invalidateLibrary()
  return response
}

export function directoryLibraryChanged(previous, next) {
  if (directoryScopeKey({ directories: previous }) !== directoryScopeKey({ directories: next }))
    return true
  const previousById = new Map(previous.map((directory) => [directory.id, directory]))
  return next.some((directory) => {
    const before = previousById.get(directory.id)
    const busy = (value) =>
      Boolean(value?.is_scanning || (value?.work_status && value.work_status !== 'idle'))
    // Progress counters describe the current scan, not stable library totals.
    if (!before || busy(directory)) return false
    return (
      busy(before) ||
      directory.last_scan_summary?.finished_at_unix_ms !==
        before.last_scan_summary?.finished_at_unix_ms ||
      directory.scanned_video_count !== before.scanned_video_count ||
      directory.scraped_video_count !== before.scraped_video_count
    )
  })
}
