import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useState, useMemo, useEffect } from 'react'
import useWatchedTimeSync from '@/query/useWatchedTimeSync'
import { isDirectoryScanning } from '@/features/directories/scanStatus'

export default function useApplicationData(settingsOpen) {
  useWatchedTimeSync()
  const { directories, loadConfig, loadDirectories, loadTags, loadJavTags, videoHideJav } =
    useStore(
      useShallow((state) => ({
        directories: state.directories,
        loadConfig: state.loadConfig,
        loadDirectories: state.loadDirectories,
        loadTags: state.loadTags,
        loadJavTags: state.loadJavTags,
        videoHideJav: state.videoHideJav,
      }))
    )
  const [configLoaded, setConfigLoaded] = useState(false)

  const directoryStateKey = useMemo(
    () =>
      directories
        .filter((directory) => !directory?.is_delete)
        .map((directory) => `${directory.id}:${directory.enabled !== false ? '1' : '0'}`)
        .join(','),
    [directories]
  )

  useEffect(() => {
    let mounted = true
    loadConfig().finally(() => {
      if (mounted) setConfigLoaded(true)
    })
    return () => {
      mounted = false
    }
  }, [loadConfig])

  useEffect(() => {
    if (!settingsOpen) loadDirectories()
  }, [loadDirectories, settingsOpen])

  const refreshInterval = directories.some(isDirectoryScanning) ? 1000 : 15000
  useEffect(() => {
    // DirectoryManager handles refreshes while settings are open and pauses
    // them during scrape details. Poll slowly when idle to discover scheduled scans.
    if (settingsOpen) return undefined
    let cancelled = false
    const refresh = async () => {
      await loadDirectories()
      if (!cancelled) timer = window.setTimeout(refresh, refreshInterval)
    }
    let timer = window.setTimeout(refresh, refreshInterval)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [loadDirectories, refreshInterval, settingsOpen])

  useEffect(() => {
    loadTags({ skipUnchanged: true })
    loadJavTags({ skipUnchanged: true })
  }, [loadTags, loadJavTags, directoryStateKey, videoHideJav])
  return { configLoaded, directoryStateKey }
}
