import { useCallback, useLayoutEffect, useRef, useState } from 'react'

function readWidth(storageKey) {
  try {
    const value = Number(localStorage.getItem(storageKey))
    if (Number.isFinite(value) && value > 0) return value
  } catch {
    // Resizing still works when browser storage is unavailable.
  }
  return null
}

export default function usePanelResize(side, defaultWidth) {
  const storageKey =
    side === 'left' ? 'javboss.player.playlistWidth' : 'javboss.player.screenshotWidth'
  const dragRef = useRef(null)
  const [preferredWidth, setPreferredWidth] = useState(() => readWidth(storageKey))
  const latestWidthRef = useRef(preferredWidth)
  const [dragging, setDragging] = useState(false)
  const desired = preferredWidth ?? defaultWidth
  const persist = useCallback(() => {
    if (!(latestWidthRef.current > 0)) return
    try {
      localStorage.setItem(storageKey, String(latestWidthRef.current))
    } catch {
      // Keep the chosen width for this session if storage is blocked.
    }
  }, [storageKey])

  const finish = useCallback(() => {
    const drag = dragRef.current
    if (!drag) return
    dragRef.current = null
    setDragging(false)
    if (drag.element.hasPointerCapture(drag.pointerId)) {
      drag.element.releasePointerCapture(drag.pointerId)
    }
    if (drag.delta != null) drag.resizePanel?.(side, drag.delta, true)
    persist()
  }, [persist, side])

  useLayoutEffect(() => {
    window.addEventListener('blur', finish)
    return () => {
      finish()
      window.removeEventListener('blur', finish)
    }
  }, [finish])

  const move = useCallback(
    (event) => {
      const drag = dragRef.current
      if (!drag || event.pointerId !== drag.pointerId) return
      const next = Math.min(
        drag.max,
        Math.max(drag.min, drag.width + (side === 'left' ? 1 : -1) * (event.clientX - drag.x))
      )
      drag.delta = (side === 'left' ? 1 : -1) * (next - drag.width)
      drag.resizePanel?.(side, drag.delta, false)
      latestWidthRef.current = next
      setPreferredWidth(next)
    },
    [side]
  )

  const finishPointer = useCallback(
    (event) => {
      if (event.pointerId === dragRef.current?.pointerId) finish()
    },
    [finish]
  )

  useLayoutEffect(() => {
    // Keep tracking when the pointer crosses the native video element or leaves the panel.
    window.addEventListener('pointermove', move, true)
    window.addEventListener('pointerup', finishPointer, true)
    window.addEventListener('pointercancel', finishPointer, true)
    return () => {
      window.removeEventListener('pointermove', move, true)
      window.removeEventListener('pointerup', finishPointer, true)
      window.removeEventListener('pointercancel', finishPointer, true)
    }
  }, [move, finishPointer])

  function fixWidth(width) {
    latestWidthRef.current = width
    setPreferredWidth(width)
    persist()
  }

  function bind(width, min, max, onStart) {
    return {
      width,
      dragging,
      separatorProps: {
        'aria-valuemin': min,
        'aria-valuemax': max,
        'aria-valuenow': Math.round(width),
        onPointerDown: (event) => {
          if (event.button !== 0 || !event.isPrimary || dragRef.current) return
          event.preventDefault()
          event.stopPropagation()
          dragRef.current = {
            resizePanel: onStart(),
            x: event.clientX,
            width,
            min,
            max,
            pointerId: event.pointerId,
            element: event.currentTarget,
          }
          event.currentTarget.setPointerCapture(event.pointerId)
          setDragging(true)
        },
        onLostPointerCapture: finishPointer,
      },
    }
  }
  return { desired, bind, fixWidth }
}
