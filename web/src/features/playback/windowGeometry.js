const MARGIN = 8
const MIN_WIDTH = 360
const MIN_HEIGHT = 240
const clamp = (value, min, max) => Math.min(max, Math.max(min, value))

export function isWindowGeometry(value) {
  return (
    value &&
    ['x', 'y', 'width', 'height'].every((key) => Number.isFinite(value[key])) &&
    value.width > 0 &&
    value.height > 0
  )
}

// Keep part of the title above the video reachable after either panel closes.
// The right end needs extra space for the playback and close buttons.
export function windowLimits(viewport) {
  return {
    minWidth: Math.max(1, Math.min(MIN_WIDTH, viewport.width - 2 * MARGIN)),
    minHeight: Math.max(1, Math.min(MIN_HEIGHT, viewport.height - 2 * MARGIN)),
    minRight: Math.min(224, viewport.width),
    maxLeft: Math.max(0, viewport.width - 80),
    maxTop: Math.max(MARGIN, viewport.height - 40),
  }
}

export function fitPlayerWindow(rect, viewport, left = 0, right = 0) {
  const bounds = windowLimits(viewport)
  const width = Math.max(rect.width, bounds.minWidth + left + right)
  return {
    x: clamp(rect.x, bounds.minRight + right - width, bounds.maxLeft - left),
    y: clamp(rect.y, MARGIN, bounds.maxTop),
    width,
    height: Math.max(rect.height, bounds.minHeight),
  }
}

export function defaultPlayerWindow(viewport) {
  const bounds = windowLimits(viewport)
  const width = Math.max(bounds.minWidth, Math.min(1152, viewport.width - 32))
  const height = clamp(viewport.height * 0.75 + 46, bounds.minHeight, viewport.height - 2 * MARGIN)
  return { x: (viewport.width - width) / 2, y: (viewport.height - height) / 2, width, height }
}

export function changePlayerWindow(rect, direction, dx, dy, viewport, left = 0, right = 0) {
  if (direction === 'move')
    return fitPlayerWindow({ ...rect, x: rect.x + dx, y: rect.y + dy }, viewport, left, right)
  const bounds = windowLimits(viewport)
  const minWidth = bounds.minWidth + left + right
  const next = { ...rect }
  if (direction.includes('w')) {
    next.x = Math.min(rect.x + dx, rect.x + rect.width - minWidth, bounds.maxLeft - left)
    next.width += rect.x - next.x
  }
  if (direction.includes('e'))
    next.width = Math.max(minWidth, rect.width + dx, bounds.minRight + right - rect.x)
  if (direction.includes('n')) {
    next.y = clamp(
      rect.y + dy,
      MARGIN,
      Math.min(rect.y + rect.height - bounds.minHeight, bounds.maxTop)
    )
    next.height += rect.y - next.y
  }
  if (direction.includes('s')) next.height = Math.max(bounds.minHeight, rect.height + dy)
  return next
}
