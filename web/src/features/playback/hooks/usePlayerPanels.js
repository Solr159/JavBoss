import { useState, useEffect, useMemo } from 'react'
import usePanelResize from '@/features/playback/hooks/usePanelResize'
import { windowLimits } from '@/features/playback/windowGeometry'
import usePlayerWindow from '@/features/playback/hooks/usePlayerWindow'

const SHOTS_VISIBLE_KEY = 'javboss.player.screenshotsVisible'

function readShotsVisible() {
  try {
    const saved = JSON.parse(localStorage.getItem(SHOTS_VISIBLE_KEY))
    return typeof saved === 'boolean' ? saved : null
  } catch {
    return null
  }
}

export default function usePlayerPanels(open, multipleVideos, hasShots) {
  const [listVisible, setListVisible] = useState(null)
  const [shotsVisible, setShotsVisible] = useState(null)
  const [fullscreen, setFullscreen] = useState(null)
  const list = usePanelResize('left', 240)
  const shots = usePanelResize('right', 248)
  const savedShotsVisible = useMemo(() => (open ? readShotsVisible() : null), [open])
  const normalShots = shotsVisible ?? savedShotsVisible ?? hasShots
  const normalList = listVisible ?? multipleVideos
  const showList = fullscreen?.list ?? normalList
  const showShots = fullscreen?.shots ?? normalShots
  const playerWindow = usePlayerWindow(
    open,
    normalList ? list.desired + 8 : 0,
    normalShots ? shots.desired + 8 : 0,
    normalShots == null
  )
  useEffect(() => {
    if (!open) {
      setListVisible(null)
      setShotsVisible(null)
      setFullscreen(null)
    }
  }, [open])
  useEffect(() => {
    if (!open || normalShots == null) return
    try {
      localStorage.setItem(SHOTS_VISIBLE_KEY, JSON.stringify(normalShots))
    } catch {
      // The panel remains usable when storage is blocked.
    }
  }, [open, normalShots])
  const { viewport, style } = playerWindow
  const bounds = windowLimits(viewport)
  const dividers = (showList ? 8 : 0) + (showShots ? 8 : 0)
  const limit = fullscreen
    ? Math.floor((viewport.width - dividers) * 0.58)
    : Math.max(0, style.width - bounds.minWidth - dividers)
  const left = showList ? list.desired : 0
  const right = showShots ? shots.desired : 0
  const scale = Math.min(1, limit / (left + right || 1))
  const listWidth = Math.round(left * scale)
  const shotWidth = scale < 1 ? limit - listWidth : right
  // Stop the divider before it would push the draggable title off screen.
  const listMax = fullscreen
    ? limit - shotWidth
    : Math.min(limit - shotWidth, bounds.maxLeft - style.left - 8)
  const shotMax = fullscreen
    ? limit - listWidth
    : Math.min(limit - listWidth, style.left + style.width - bounds.minRight - 8)
  // When both widths were scaled down, pin them to their actual sizes before dragging.
  function startResize() {
    if (!fullscreen) return playerWindow.resizePanel
    if (scale === 1) return
    if (showList) list.fixWidth(listWidth)
    if (showShots) shots.fixWidth(shotWidth)
  }
  function toggle(panel, setVisible, visible) {
    if (fullscreen) return setFullscreen({ ...fullscreen, [panel]: !visible })
    playerWindow.keepRect()
    setVisible(!visible)
  }
  return {
    playerWindow,
    fullscreen,
    changeFullscreen: (enabled) => setFullscreen(enabled ? { list: false, shots: false } : null),
    toggleList: () => toggle('list', setListVisible, showList),
    toggleShots: () => toggle('shots', setShotsVisible, showShots),
    list: showList && list.bind(listWidth, Math.min(128, listMax), listMax, startResize),
    shots: showShots && shots.bind(shotWidth, Math.min(180, shotMax), shotMax, startResize),
  }
}
