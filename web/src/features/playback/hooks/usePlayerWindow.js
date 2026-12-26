import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import {
  changePlayerWindow,
  defaultPlayerWindow,
  fitPlayerWindow,
  isWindowGeometry,
} from '@/features/playback/windowGeometry'

const STORAGE_KEY = 'javboss.player.window'
const getViewport = () => ({ width: window.innerWidth, height: window.innerHeight })

function readGeometry(left) {
  const viewport = getViewport()
  let outer = defaultPlayerWindow(viewport)
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY))
    if (isWindowGeometry(saved?.video)) return saved.video
    if (isWindowGeometry(saved)) outer = saved
  } catch {
    // Storage may be unavailable or contain an older, invalid value.
  }
  // Legacy windows assumed the initial playlist was included in their width.
  return fitPlayerWindow({ ...outer, x: outer.x + left, width: outer.width - left }, viewport)
}

function saveGeometry(video) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ video }))
  } catch {
    // Keep the in-memory position when the browser disables storage.
  }
}

export default function usePlayerWindow(open, left, right) {
  const [preferredRect, setPreferredRect] = useState(null)
  const [viewport, setViewport] = useState(getViewport)
  const interactionRef = useRef(null)
  const latestRectRef = useRef(preferredRect)
  // Store the window with both panels collapsed. Only its outer edges depend on visibility.
  const rect = fitPlayerWindow(preferredRect ?? defaultPlayerWindow(viewport), viewport)
  useLayoutEffect(() => {
    if (!open) {
      setPreferredRect(null)
    } else if (!preferredRect) {
      const initial = readGeometry(left)
      setPreferredRect(initial)
      saveGeometry(initial)
    }
  }, [open, left, preferredRect])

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
