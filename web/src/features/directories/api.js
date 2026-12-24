import { fetchLibraryMutation } from '@/query/libraryInvalidation'
import { apiFetch, apiError, jsonHeaders } from '@/api/client'
import { zh } from '@/utils/i18n'

export async function fetchDirectories() {
  const res = await apiFetch('/directories', { cache: 'no-store' })
  if (!res.ok) throw await apiError(res)
  const ct = res.headers.get('content-type') || ''
  if (!ct.includes('application/json')) {
    console.warn(
      zh('目录接口返回非 JSON，响应类型:', 'Directory API returned non-JSON content type:'),
      ct
    )
    return []
  }
  return res.json()
}

export async function createDirectory({ path, cloud_scan_mode = false }) {
  const res = await fetchLibraryMutation('/directories', {
    method: 'POST',
    headers: jsonHeaders,
    body: JSON.stringify({ path, cloud_scan_mode }),
  })
  if (!res.ok) {
    throw await apiError(res)
  }
  return res.json()
}

export async function browseDirectories(path = '', { showHidden = false, signal } = {}) {
  const params = new URLSearchParams({ path, show_hidden: String(showHidden) })
  const res = await apiFetch(`/directories/browse?${params}`, {
    cache: 'no-store',
    signal,
  })
  if (!res.ok) {
    throw await apiError(res)
  }
  return res.json()
}

export async function updateDirectory(id, payload) {
  const res = await fetchLibraryMutation(
    `/directories/${id}`,
    {
      method: 'PATCH',
      headers: jsonHeaders,
      body: JSON.stringify(payload),
    },
    ['enabled', 'is_delete', 'path'].some((key) =>
      Object.prototype.hasOwnProperty.call(payload || {}, key)
    )
  )
  if (!res.ok) {
    throw await apiError(res)
  }
  return res.json()
}

export async function deleteDirectory(id) {
  return updateDirectory(id, { is_delete: true })
}

export async function processDirectory(
  id,
  mode,
  layout = 'prefix',
  overwriteNFO = false,
  targetFolder = 'JAV',
  exportFanart = false,
  moveAttachments = true
) {
  const res = await apiFetch(`/directories/${id}/process`, {
    method: 'POST',
    headers: jsonHeaders,
    body: JSON.stringify({
      mode,
      layout,
      overwrite_nfo: overwriteNFO,
      target_folder: targetFolder,
      export_fanart: exportFanart,
      move_attachments: mode === 'sidecar' ? undefined : moveAttachments,
    }),
  })
  if (!res.ok) {
    throw await apiError(res)
  }
  return res.json()
}

export async function scanDirectory(id, skipExistingEnrichment = false) {
  const res = await apiFetch(`/directories/${id}/scan`, {
    method: 'POST',
    headers: jsonHeaders,
    body: JSON.stringify({ skip_existing_enrichment: skipExistingEnrichment }),
  })
  if (!res.ok) {
    throw await apiError(res)
  }
  return res.json()
}

export async function stopDirectoryScan(id) {
  const res = await apiFetch(`/directories/${id}/scan/stop`, { method: 'POST' })
  if (!res.ok) throw await apiError(res)
  return res.json()
}

export async function previewDirectoryCleanup(id, options) {
  const res = await apiFetch(`/directories/${id}/cleanup/preview`, {
    method: 'POST',
    headers: jsonHeaders,
    body: JSON.stringify(options),
  })
  if (!res.ok) throw await apiError(res)
  return res.json()
}

export async function cleanDirectoryFiles(id, rootPath, files) {
  const res = await apiFetch(`/directories/${id}/cleanup`, {
    method: 'POST',
    headers: jsonHeaders,
    body: JSON.stringify({ root_path: rootPath, files }),
  })
  if (!res.ok) throw await apiError(res)
  return res.json()
}

export async function fetchDirectoryDuplicates(id, { signal } = {}) {
  const res = await apiFetch(`/directories/${id}/duplicates`, { cache: 'no-store', signal })
  if (!res.ok) throw await apiError(res)
  return res.json()
}
