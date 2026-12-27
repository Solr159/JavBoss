import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  changePlayerWindow,
  defaultPlayerWindow,
  fitPlayerWindow,
  isWindowGeometry,
  windowLimits,
} from '@/features/playback/windowGeometry'

const STORAGE_KEY = 'javboss.player.window'
const getViewport = () => ({ width: window.innerWidth, height: window.innerHeight })

function readGeometry() {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY))
    if (isWindowGeometry(saved?.video)) return saved
    if (isWindowGeometry(saved)) return { outer: saved }
  } catch {
    // Storage may be unavailable or contain an older, invalid value.
  }
  return null
}

function saveGeometry(video) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ video }))
  } catch {
    // Keep the in-memory position when the browser disables storage.
  }
}

export default function usePlayerWindow(open, left, right, pendingShots) {
  const saved = useMemo(() => (open ? readGeometry() : null), [open])
  const [preferredRect, setPreferredRect] = useState(null)
  const [currentViewport, setViewport] = useState(null)
  const viewport = currentViewport ?? getViewport()
  const interactionRef = useRef(null)
  const latestRectRef = useRef(preferredRect)
  const initial = useMemo(() => {
    if (saved?.video) return saved.video
    const outer = saved?.outer ?? defaultPlayerWindow(viewport)
    // Legacy windows included the playlist. Keep the default video size on wide screens.
    const reserve = !saved && outer.x + outer.width + right > viewport.width ? right : 0
    const width = Math.max(windowLimits(viewport).minWidth, outer.width - left - reserve)
    // Allow panels to overflow once the video reaches its minimum width.
    const offset = saved ? left : Math.min(left, outer.width - width)
    return fitPlayerWindow({ ...outer, x: outer.x + offset, width }, viewport)
  }, [saved, viewport, left, right])
  const rect = fitPlayerWindow(preferredRect ?? initial, viewport)
  useLayoutEffect(() => {
    if (!open) {
      setPreferredRect(null)
      setViewport(null)
    } else if (!preferredRect) {
      saveGeometry(initial)
      // Screenshots can arrive after the first paint. Keep fitting until then.
      if (saved || !pendingShots) setPreferredRect(initial)
    }
  }, [open, preferredRect, saved, pendingShots, initial])

  function resizePanel(side, delta, finished) {
    const next = changePlayerWindow(rect, side === 'left' ? 'w' : 'e', delta, 0, viewport)
    if (finished) saveGeometry(next)
    else setPreferredRect(next)
  }

  const finishInteraction = useCallback(() => {
    const interaction = interactionRef.current
    if (!interaction) return
    interactionRef.current = null
    if (interaction.element.hasPointerCapture(interaction.pointerId)) {
      interaction.element.releasePointerCapture(interaction.pointerId)
    }
    saveGeometry(latestRectRef.current)
  }, [])

  useLayoutEffect(() => {
    if (!open) return
    const updateViewport = () => {
      finishInteraction()
      setViewport(getViewport())
    }
    updateViewport()
    window.addEventListener('resize', updateViewport)
    window.addEventListener('blur', finishInteraction)
    return () => {
      finishInteraction()
      window.removeEventListener('resize', updateViewport)
      window.removeEventListener('blur', finishInteraction)
    }
  }, [open, finishInteraction])

  const startInteraction = (event, direction) => {
    if (event.button !== 0 || !event.isPrimary || interactionRef.current) return
    if (direction === 'move' && event.target.closest('button, a, input, select, textarea')) return
    event.preventDefault()
    if (!preferredRect) setPreferredRect(rect)
    latestRectRef.current = rect
    interactionRef.current = {
      direction,
      rect,
      x: event.clientX,
      y: event.clientY,
      pointerId: event.pointerId,
      element: event.currentTarget,
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  const move = useCallback((event) => {
    const interaction = interactionRef.current
    if (!interaction || event.pointerId !== interaction.pointerId) return
    const next = changePlayerWindow(
      interaction.rect,
      interaction.direction,
      event.clientX - interaction.x,
      event.clientY - interaction.y,
      getViewport()
    )
    latestRectRef.current = next
    setPreferredRect(next)
  }, [])

  const finish = useCallback(
    (event) => {
      if (event.pointerId === interactionRef.current?.pointerId) finishInteraction()
    },
    [finishInteraction]
  )

  useLayoutEffect(() => {
    if (!open) return
    // Track the whole viewport so releasing outside the dialog always ends the gesture.
    window.addEventListener('pointermove', move, true)
    window.addEventListener('pointerup', finish, true)
    window.addEventListener('pointercancel', finish, true)
    return () => {
      window.removeEventListener('pointermove', move, true)
      window.removeEventListener('pointerup', finish, true)
      window.removeEventListener('pointercancel', finish, true)
    }
  }, [open, move, finish])

  return {
    viewport,
    // Keep the close button reachable when the screenshot panel extends past the viewport.
    headerInset: Math.min(right, Math.max(0, rect.x + rect.width + right - viewport.width)),
    keepRect: () => setPreferredRect(preferredRect ?? initial),
    resizePanel,
    style: {
      position: 'absolute',
      left: rect.x - left,
      top: rect.y,
      width: rect.width + left + right,
      height: rect.height,
    },
    onMoveStart: (event) => startInteraction(event, 'move'),
    onResizeStart: startInteraction,
    pointerProps: { onLostPointerCapture: finish },
  }
}
