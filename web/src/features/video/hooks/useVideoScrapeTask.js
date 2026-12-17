import { useEffect, useState } from 'react'
import { scrapeRequest } from '@/features/jav/api'
import { invalidateLibrary } from '@/query/libraryInvalidation'
import { useStore } from '@/store'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

const active = (task) => ['running', 'pending_scrape', 'pending_enrichment'].includes(task?.status)

// The modal stays mounted after close. Keep watching submitted tasks until the
// corresponding cards can be refreshed, even if the user opens a different video.
export default function useVideoScrapeTask(videoId, locationId) {
  const [snapshot, setSnapshot] = useState({})
  const [pending, setPending] = useState([])
  const [error, setError] = useState('')
  const [offline, setOffline] = useState(false)
  const selected = snapshot.videoId === videoId && snapshot.locationId === locationId
  const task = selected ? snapshot.task : null

  useEffect(() => {
    if (!videoId) {
      setSnapshot({})
      setError('')
      setOffline(false)
      if (!pending.length) return
    }
    const controller = new AbortController()
    const { signal } = controller
    const get = (path) => scrapeRequest(path, { signal })
    let loading = false
    let again = false
    async function load() {
      if (loading) {
        again = true
        return
      }
      loading = true
      try {
        const files = videoId ? await get('videos/' + videoId + '/tasks') : []
        if (signal.aborted) return
        const file = locationId ? files.find((row) => row.location_id === locationId) : files[0]
        const detail = file ? await get('tasks/' + file.id) : null
        if (signal.aborted) return
        if (videoId) setSnapshot({ videoId, locationId, files, task: detail })
        setError('')
        const finished = []
        for (const job of pending) {
          const rows =
            job.videoId === videoId ? files : await get('videos/' + job.videoId + '/tasks')
          const row = rows.find((item) => item.id === job.id)
          if (!active(row)) finished.push(job)
        }
        if (!signal.aborted && finished.length) {
          setPending((jobs) => jobs.filter((job) => !finished.includes(job)))
          invalidateLibrary()
          useStore.getState().loadVideos({ force: true })
        }
      } catch (err) {
        if (!signal.aborted) setError(getErrorMessage(err))
      } finally {
        loading = false
        if (again && !signal.aborted) {
          again = false
          load()
        }
      }
    }
    load()
    const events = new EventSource('/jav/scrape/events')
    events.onmessage = () => {
      setOffline(false)
      load()
    }
    events.onerror = () => {
      setOffline(true)
      load()
    }
    return () => {
      controller.abort()
      events.close()
    }
  }, [videoId, locationId, pending])

  return {
    files: snapshot.videoId === videoId ? snapshot.files || [] : [],
    task,
    running: active(task) || pending.some((job) => job.videoId === videoId),
    loading: !selected && !error,
    error: error || (offline ? zh('正在重新连接实时进度…', 'Reconnecting to live progress…') : ''),
    track(id) {
      setPending((jobs) => [...jobs, { videoId, id }])
      setSnapshot({
        videoId,
        locationId,
        files: snapshot.files,
        task: { id, status: 'pending_scrape' },
      })
    },
  }
}
