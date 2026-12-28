import { useCallback, useEffect, useState } from 'react'
import { fetchVideoScreenshots } from '@/features/video/api'
import { screenshotTime } from '@/features/video/screenshotTime'

const empty = []

export function currentScreenshot(items, second) {
  const millis = Math.round(second * 1000)
  return items.findLastIndex((item) => Math.round(item.second * 1000) <= millis)
}

export function previousScreenshot(items, second) {
  const current = currentScreenshot(items, second)
  if (current < 0) return -1
  const millis = Math.round(items[current].second * 1000)
  return items.findLastIndex((item) => Math.round(item.second * 1000) < millis)
}

export default function usePlaybackScreenshots(videoId, player) {
  const [result, setResult] = useState(null)
  const [revision, setRevision] = useState(0)
  const refresh = useCallback(() => setRevision((value) => value + 1), [])
  const [active, setActive] = useState(-1)
  const [hoveredName, setHoveredName] = useState(null)
  const current = result?.videoId === videoId ? result : null
  const items = current?.items ?? empty

  useEffect(() => {
    if (!videoId) {
      setResult(null)
      setHoveredName(null)
      return
    }
    let cancelled = false
    let timer
    async function load() {
      try {
        const files = await fetchVideoScreenshots(videoId)
        if (cancelled) return
        const items = files
          .map((file) => ({ ...file, ...screenshotTime(file.name) }))
          .filter((item) => item.second !== null)
          .sort((a, b) => a.second - b.second)
        setResult((previous) => {
          if (
            previous?.videoId === videoId &&
            previous.items?.length === items.length &&
            items.every(
              (item, index) =>
                item.url === previous.items[index].url &&
                item.name === previous.items[index].name &&
                item.is_cover === previous.items[index].is_cover
            )
          )
            return previous
          return { videoId, items }
        })
        setHoveredName((name) => (name && items.some((item) => item.name === name) ? name : null))
      } catch {
        if (!cancelled)
          setResult((previous) =>
            previous?.videoId === videoId && previous.items?.length
              ? previous
              : { videoId, error: true }
          )
      } finally {
        // Files created outside this player have no browser event.
        if (!cancelled && !document.hidden) timer = window.setTimeout(load, 5000)
      }
    }
    if (!document.hidden) load()
    document.addEventListener('visibilitychange', refresh)
    window.addEventListener('focus', refresh)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', refresh)
      window.removeEventListener('focus', refresh)
      cancelled = true
    }
  }, [videoId, revision, refresh])

  useEffect(() => {
    if (!player || player.isDisposed()) return
    const update = () => setActive(currentScreenshot(items, player.currentTime()))
    update()
    player.on(['timeupdate', 'seeking'], update)
    return () => {
      if (!player.isDisposed()) player.off(['timeupdate', 'seeking'], update)
    }
  }, [items, player])

  return {
    player,
    items,
    active,
    hoveredSecond: hoveredName ? items.find((item) => item.name === hoveredName)?.second : null,
    setHoveredName,
    loading: !current,
    error: current?.error,
    refresh,
  }
}
