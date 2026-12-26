import { zh } from '@/utils/i18n'

export const PLAYER_HOTKEY_ACTIONS = {
  SEEK: 'seek',
  VOLUME: 'volume',
  SCREENSHOT: 'screenshot',
  TOGGLE_PLAYLIST: 'toggle-playlist',
  TOGGLE_SCREENSHOTS: 'toggle-screenshots',
  PREVIOUS_SCREENSHOT: 'previous-screenshot',
  NEXT_SCREENSHOT: 'next-screenshot',
}

export const PLAYER_ACTION_LABELS = {
  [PLAYER_HOTKEY_ACTIONS.SCREENSHOT]: zh('截图', 'Screenshot'),
  [PLAYER_HOTKEY_ACTIONS.TOGGLE_PLAYLIST]: zh('展开/收起播放列表', 'Toggle playlist'),
  [PLAYER_HOTKEY_ACTIONS.TOGGLE_SCREENSHOTS]: zh('展开/收起视频截图', 'Toggle screenshots'),
  [PLAYER_HOTKEY_ACTIONS.PREVIOUS_SCREENSHOT]: zh(
    '跳转到上一张截图',
    'Jump to previous screenshot'
  ),
  [PLAYER_HOTKEY_ACTIONS.NEXT_SCREENSHOT]: zh('跳转到下一张截图', 'Jump to next screenshot'),
}

const panelDefaults = [
  { key: '1', action: PLAYER_HOTKEY_ACTIONS.TOGGLE_PLAYLIST, amount: 0 },
  { key: '2', action: PLAYER_HOTKEY_ACTIONS.TOGGLE_SCREENSHOTS, amount: 0 },
  { key: '3', action: PLAYER_HOTKEY_ACTIONS.PREVIOUS_SCREENSHOT, amount: 0 },
  { key: '4', action: PLAYER_HOTKEY_ACTIONS.NEXT_SCREENSHOT, amount: 0 },
]

export function actionNeedsAmount(action) {
  return action === PLAYER_HOTKEY_ACTIONS.SEEK || action === PLAYER_HOTKEY_ACTIONS.VOLUME
}

export const DEFAULT_PLAYER_HOTKEYS = [
  { key: 'a', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: -1 },
  { key: 'z', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: 1 },
  { key: 's', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: -5 },
  { key: 'x', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: 5 },
  { key: 'd', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: -30 },
  { key: 'c', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: 30 },
  { key: 'f', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: -300 },
  { key: 'v', action: PLAYER_HOTKEY_ACTIONS.SEEK, amount: 300 },
  { key: 'q', action: PLAYER_HOTKEY_ACTIONS.VOLUME, amount: -5 },
  { key: 'w', action: PLAYER_HOTKEY_ACTIONS.VOLUME, amount: 5 },
  { key: 'e', action: PLAYER_HOTKEY_ACTIONS.SCREENSHOT, amount: 0 },
  ...panelDefaults,
]

function cloneDefaultPlayerHotkeys() {
  return DEFAULT_PLAYER_HOTKEYS.map((item) => ({ ...item }))
}

const INVALID_SINGLE_KEYS = new Set([''])
const MODIFIER_KEYS = new Set([
  'Alt',
  'AltGraph',
  'CapsLock',
  'Control',
  'Fn',
  'Meta',
  'NumLock',
  'ScrollLock',
  'Shift',
  'Symbol',
  'Tab',
])

export function normalizePlayerHotkeyKey(raw) {
  if (raw == null) return ''
  const text = String(raw)
  if (text === ' ') return ' '
  const trimmed = text.trim()
  if (!trimmed) return ''
  if (trimmed === 'Spacebar') return ' '
  if (trimmed === 'Esc') return 'Escape'
  if (trimmed.length === 1) return trimmed.toLowerCase()
  return trimmed
}

export function formatPlayerHotkeyKey(key) {
  const normalized = normalizePlayerHotkeyKey(key)
  if (!normalized) return ''
  if (normalized === ' ') return 'Space'
  return normalized.length === 1 ? normalized.toUpperCase() : normalized
}

export function isReservedPlayerHotkeyKey(key) {
  const normalized = normalizePlayerHotkeyKey(key)
  return normalized === ' ' || normalized === 'Escape'
}

export function isSupportedPlayerHotkeyKey(key) {
  const normalized = normalizePlayerHotkeyKey(key)
  if (INVALID_SINGLE_KEYS.has(normalized) || MODIFIER_KEYS.has(normalized)) {
    return false
  }
  return normalized !== 'Unidentified' && normalized !== 'Process'
}

export function normalizePlayerHotkey(entry) {
  if (!entry || typeof entry !== 'object') return null
  const key = normalizePlayerHotkeyKey(entry.key)
  const action = entry.action
  if (!Object.values(PLAYER_HOTKEY_ACTIONS).includes(action)) return null
  const amount = actionNeedsAmount(action) ? Number(entry.amount) : 0
  if (!Number.isFinite(amount) || (actionNeedsAmount(action) && amount === 0)) return null
  if (!isSupportedPlayerHotkeyKey(key) || isReservedPlayerHotkeyKey(key)) {
    return null
  }
  if (action === PLAYER_HOTKEY_ACTIONS.VOLUME && Math.abs(amount) > 100) {
    return null
  }
  return { key, action, amount }
}

export function normalizePlayerHotkeysList(entries) {
  if (!Array.isArray(entries)) return []
  if (entries.length === 0) return cloneDefaultPlayerHotkeys()
  const normalized = []
  const seen = new Set()
  for (const entry of entries) {
    const item = normalizePlayerHotkey(entry)
    if (!item || seen.has(item.key)) continue
    seen.add(item.key)
    normalized.push(item)
  }
  if (
    !normalized.some((item) => item.action === PLAYER_HOTKEY_ACTIONS.SCREENSHOT) &&
    !seen.has('e')
  ) {
    normalized.push({ key: 'e', action: PLAYER_HOTKEY_ACTIONS.SCREENSHOT, amount: 0 })
  }
  // Older configurations predate configurable panel shortcuts.
  if (!normalized.some((item) => panelDefaults.some((panel) => panel.action === item.action))) {
    for (const panel of panelDefaults) {
      if (!seen.has(panel.key)) normalized.push({ ...panel })
    }
  }
  return normalized
}

export function parsePlayerHotkeys(rawValue) {
  if (Array.isArray(rawValue)) {
    return normalizePlayerHotkeysList(rawValue)
  }
  if (rawValue == null || String(rawValue).trim() === '') {
    return cloneDefaultPlayerHotkeys()
  }
  try {
    const parsed = JSON.parse(String(rawValue))
    if (!Array.isArray(parsed)) {
      return cloneDefaultPlayerHotkeys()
    }
    return normalizePlayerHotkeysList(parsed)
  } catch {
    return cloneDefaultPlayerHotkeys()
  }
}
