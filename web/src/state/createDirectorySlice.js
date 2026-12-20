import { directoryScopeKey } from '@/query/listQueries'
import {
  fetchDirectories,
  createDirectory,
  updateDirectory,
  deleteDirectory as deleteDirectoryApi,
} from '@/features/directories/api'
import { zh } from '@/utils/i18n'
import { directoryScopeResetState } from '@/state/model'
import { directoryLibraryChanged, invalidateLibrary } from '@/query/libraryInvalidation'

export function createDirectorySlice({ set, get, lists }) {
  let directoryRequest = 0
  function publishDirectories(directories, { resetQuery = false } = {}) {
    const state = get()
    const patch = { directories }
    const scopeChanged = directoryScopeKey(state) !== directoryScopeKey(patch)
    if (scopeChanged) {
      state.details.invalidate()
      for (const list of Object.values(lists)) Object.assign(patch, list.resetScope())
    }
    if (resetQuery) {
      state.invalidateTagRequests()
      state.invalidateFavoriteRequests()
      Object.assign(patch, directoryScopeResetState())
    }
    set(patch)
    return scopeChanged
  }

  return {
    directories: [],
    loadDirectories: async () => {
      const request = ++directoryRequest
      try {
        const directories = await fetchDirectories()
        if (request !== directoryRequest) return
        const active = directories.filter((d) => !d.is_delete)
        const previous = get()
        const changed = directoryLibraryChanged(previous.directories, active)
        const scopeChanged = publishDirectories(active)
        if (changed) {
          invalidateLibrary()
          if (previous.navigationReady && !scopeChanged) void get().reconcileMedia('library')
        }
      } catch (e) {
        console.error(zh('加载目录失败', 'Failed to load directories'), e)
      }
    },
    createDirectory: async (payload) => {
      const dir = await createDirectory(payload)
      const next = dir && !dir.is_delete ? [...get().directories, dir] : get().directories
      publishDirectories(next, { resetQuery: true })
      return dir
    },
    updateDirectory: async (id, payload) => {
      const dir = await updateDirectory(id, payload)
      const state = get()
      const next = state.directories
        .map((d) =>
          d.id === id
            ? {
                ...d,
                ...dir,
                scanned_video_count: d.scanned_video_count,
                scraped_video_count: d.scraped_video_count,
                is_scanning: d.is_scanning,
                work_status: d.work_status,
              }
            : d
        )
        .filter((d) => d && !d.is_delete)
      const resetQuery =
        Object.prototype.hasOwnProperty.call(payload || {}, 'enabled') || Boolean(dir?.is_delete)
      publishDirectories(next, { resetQuery })
      return dir
    },
    deleteDirectory: async (id) => {
      const dir = await deleteDirectoryApi(id)
      const state = get()
      const next = state.directories
        .map((d) => (d.id === id ? dir : d))
        .filter((d) => d && !d.is_delete)
      publishDirectories(next, { resetQuery: true })
      return dir
    },
  }
}
