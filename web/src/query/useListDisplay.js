import { useStore } from '@/store'
import { activeListName, listActions } from '@/query/listActions'
import { useEffect, useCallback } from 'react'
import { configFlag } from '@/utils/config'
import { invalidateLibrary } from '@/query/libraryInvalidation'

export default function useListDisplay({ configLoaded, hydrated }) {
  const config = useStore((state) => state.config)
  const setWaterfallModes = useStore((state) => state.setWaterfallModes)

  useEffect(() => {
    if (!configLoaded) return
    setWaterfallModes((current) => ({
      ...current,
      video: configFlag(config?.video_waterfall_default),
      jav: configFlag(config?.jav_waterfall_default),
      idol: configFlag(config?.idol_waterfall_default),
      studio: configFlag(config?.studio_waterfall_default),
      series: configFlag(config?.series_waterfall_default),
    }))
  }, [
    setWaterfallModes,
    configLoaded,
    config?.video_waterfall_default,
    config?.jav_waterfall_default,
    config?.idol_waterfall_default,
    config?.studio_waterfall_default,
    config?.series_waterfall_default,
  ])

  const forceReload = useCallback(() => {
    if (!hydrated || !configLoaded) return
    // Navigation has already committed the destination, even before React renders it.
    const state = useStore.getState()
    if (state.viewMode === 'jav' && state.javTab === 'download') return
    const name = activeListName(state)
    invalidateLibrary()
    listActions[name](state).load({ force: true })
    if (name !== 'video') state.loadJavFavoriteGroups(name, { force: true })
  }, [configLoaded, hydrated])

  const setWaterfallMode = useCallback(
    (key, enabled) => {
      setWaterfallModes((current) => ({ ...current, [key]: enabled }))
      if (enabled || !hydrated || !configLoaded) return
      listActions[key](useStore.getState()).load({ force: true })
    },
    [configLoaded, hydrated, setWaterfallModes]
  )

  return { forceReload, setWaterfallMode }
}
