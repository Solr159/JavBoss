import assert from 'node:assert/strict'
import test from 'node:test'
import { createStore } from 'zustand/vanilla'
import { loadModules } from '../helpers/modules.js'

test('library mutations invalidate sidebar data at the API boundary, regardless of caller', async (t) => {
  const [jav, video, directories, { useLibraryRevision }] = await loadModules(t, [
    'features/jav/api.js',
    'features/video/api.js',
    'features/directories/api.js',
    'query/libraryInvalidation.js',
  ])
  t.mock.method(globalThis, 'fetch', async () => Response.json({}))
  const revision = () => useLibraryRevision.getState().revision
  const mutations = [
    () => jav.createJavIdol('New idol'),
    () => jav.updateJavIdol(1, { name: 'Renamed', aliases: ['Alias'] }),
    () => jav.mergeJavIdols({ canonicalId: 1, mergeIds: [2] }),
    () => jav.updateJavItem(1, { idol_ids: [2] }),
    () => jav.updateJavItem(1, { idol_ids: [] }),
    () => jav.deleteJavVideos(1),
    () => video.deleteVideoLocation(1, 2),
    () => jav.updateVideoJavScrapeSettings(1, { mode: 'skip' }),
    () => jav.manualVideoJavScrape(1, 2, { code: 'ABC-123' }),
    () => jav.linkVideoToExistingJav(1, 2, 'ABC-123'),
    () => directories.createDirectory({ path: '/library' }),
    () => directories.updateDirectory(1, { enabled: false }),
    () => directories.updateDirectory(1, { path: '/renamed' }),
    () => directories.deleteDirectory(1),
  ]
  for (const mutation of mutations) {
    const before = revision()
    await mutation()
    assert.equal(revision(), before + 1)
  }
  // A committed write still invalidates even if its response body cannot be decoded.
  t.mock.method(globalThis, 'fetch', async () => new Response('invalid json', { status: 200 }))
  const before = revision()
  await assert.rejects(jav.createJavIdol('Created on server'))
  assert.equal(revision(), before + 1)
})

test('failed requests, reads, task starts and unrelated edits do not reload the sidebar', async (t) => {
  const [jav, video, directories, { useLibraryRevision }] = await loadModules(t, [
    'features/jav/api.js',
    'features/video/api.js',
    'features/directories/api.js',
    'query/libraryInvalidation.js',
  ])
  t.mock.method(globalThis, 'fetch', async () => Response.json({}))
  const before = useLibraryRevision.getState().revision
  await jav.fetchJavIdolSidebar()
  await jav.fetchJavs()
  await jav.fetchJavIdolPreview(1)
  for (const payload of [{ favorite_rating: 5 }, { tag_ids: [3] }, { title: 'New title' }]) {
    await jav.updateJavItem(1, payload)
  }
  await jav.updateJavIdolCover(1, { javId: 2 })
  await video.incrementVideoPlayCount(1)
  await directories.updateDirectory(1, { auto_scan_enabled: false })
  await directories.scanDirectory(1)
  await directories.processDirectory(1, 'organize')
  await directories.stopDirectoryScan(1)
  await directories.cleanDirectoryFiles(1, '/library', [])
  await video.renameVideoLocation(1, 2, 'renamed.mp4')
  t.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error_en: 'Failed' }, { status: 500 })
  )
  await assert.rejects(jav.updateJavItem(1, { idol_ids: [2] }))
  await assert.rejects(jav.createJavIdol('Failed idol'))
  await assert.rejects(video.deleteVideoLocation(1, 2))
  t.mock.method(globalThis, 'fetch', async () => {
    throw new Error('offline')
  })
  await assert.rejects(directories.deleteDirectory(1))
  assert.equal(useLibraryRevision.getState().revision, before)
})

test('bulk mutations publish once, including partial failures, and never publish all-failed batches', async (t) => {
  const [{ deleteVideoLocation }, { batchLibraryMutations, useLibraryRevision }] =
    await loadModules(t, ['features/video/api.js', 'query/libraryInvalidation.js'])
  t.mock.method(globalThis, 'fetch', async (url) =>
    Response.json({}, { status: url.endsWith('/3') ? 500 : 200 })
  )
  const revision = () => useLibraryRevision.getState().revision
  const before = revision()
  await assert.rejects(
    batchLibraryMutations(async () => {
      await deleteVideoLocation(1, 1)
      assert.equal(revision(), before)
      await batchLibraryMutations(() => deleteVideoLocation(1, 2))
      assert.equal(revision(), before)
      await deleteVideoLocation(1, 3)
    })
  )
  assert.equal(revision(), before + 1)
  await assert.rejects(batchLibraryMutations(() => deleteVideoLocation(1, 3)))
  assert.equal(revision(), before + 1)
  await deleteVideoLocation(1, 4)
  assert.equal(revision(), before + 2, 'a failed batch must not suppress later notifications')
})

test('directory refresh detects finished work and scope changes without invalidating on progress polls', async (t) => {
  const [{ createAppState }, { useLibraryRevision }] = await loadModules(t, [
    'store.js',
    'query/libraryInvalidation.js',
  ])
  const store = createStore(createAppState)
  let directory = {
    id: 1,
    enabled: true,
    is_delete: false,
    work_status: 'idle',
    scanned_video_count: 10,
    scraped_video_count: 8,
    last_scan_summary: { finished_at_unix_ms: 100 },
  }
  store.setState({ directories: [directory] })
  t.mock.method(globalThis, 'fetch', async () => Response.json([directory]))
  const revision = () => useLibraryRevision.getState().revision
  const refresh = async (patch, expectedChanges) => {
    const before = revision()
    directory = { ...directory, ...patch }
    await store.getState().loadDirectories()
    assert.equal(revision(), before + expectedChanges)
  }
  await refresh({}, 0)
  await refresh({ work_status: 'scanning', is_scanning: true, scraped_video_count: 0 }, 0)
  await refresh({ scanned_video_count: 20, scraped_video_count: 12 }, 0)
  await refresh({ work_status: 'stopping' }, 0)
  await refresh({ work_status: 'idle', is_scanning: false }, 1)
  await refresh({}, 0)
  // A scan can start and finish between polls without changing its final counts.
  await refresh({ last_scan_summary: { finished_at_unix_ms: 200 } }, 1)
  await refresh({ work_status: 'organizing' }, 0)
  await refresh({ work_status: 'idle' }, 1)
  await refresh({ scraped_video_count: 13 }, 1)
  await refresh({ enabled: false }, 1)
  await refresh({}, 0)
  await refresh({ is_delete: true }, 1)
})
