import LockOutlined from '@mui/icons-material/LockOutlined'
import PlayArrowRounded from '@mui/icons-material/PlayArrowRounded'
import CloseRounded from '@mui/icons-material/CloseRounded'
import AddRounded from '@mui/icons-material/AddRounded'
import RestartAltRounded from '@mui/icons-material/RestartAltRounded'
import DeleteOutlineRounded from '@mui/icons-material/DeleteOutlineRounded'
import ScheduleRounded from '@mui/icons-material/ScheduleRounded'
import VolumeUpOutlined from '@mui/icons-material/VolumeUpOutlined'
import PhotoCameraOutlined from '@mui/icons-material/PhotoCameraOutlined'
import PlaylistPlayRounded from '@mui/icons-material/PlaylistPlayRounded'
import CollectionsOutlined from '@mui/icons-material/CollectionsOutlined'
import SkipPreviousRounded from '@mui/icons-material/SkipPreviousRounded'
import SkipNextRounded from '@mui/icons-material/SkipNextRounded'
import ExpandMoreRounded from '@mui/icons-material/ExpandMoreRounded'
import { useEffect, useRef, useState } from 'react'

import {
  DEFAULT_PLAYER_HOTKEYS,
  PLAYER_HOTKEY_ACTIONS,
  PLAYER_ACTION_LABELS,
  actionNeedsAmount,
  formatPlayerHotkeyKey,
  isReservedPlayerHotkeyKey,
  isSupportedPlayerHotkeyKey,
  normalizePlayerHotkey,
  normalizePlayerHotkeyKey,
} from '@/utils/playerHotkeys'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

const actionIcons = {
  [PLAYER_HOTKEY_ACTIONS.SEEK]: ScheduleRounded,
  [PLAYER_HOTKEY_ACTIONS.VOLUME]: VolumeUpOutlined,
  [PLAYER_HOTKEY_ACTIONS.SCREENSHOT]: PhotoCameraOutlined,
  [PLAYER_HOTKEY_ACTIONS.TOGGLE_PLAYLIST]: PlaylistPlayRounded,
  [PLAYER_HOTKEY_ACTIONS.TOGGLE_SCREENSHOTS]: CollectionsOutlined,
  [PLAYER_HOTKEY_ACTIONS.PREVIOUS_SCREENSHOT]: SkipPreviousRounded,
  [PLAYER_HOTKEY_ACTIONS.NEXT_SCREENSHOT]: SkipNextRounded,
}

const fixedShortcuts = [
  { key: zh('空格', 'Space'), label: zh('播放/暂停', 'Play/pause'), Icon: PlayArrowRounded },
  { key: 'Esc', label: zh('退出播放器', 'Exit player'), Icon: CloseRounded },
]

const rowLayout =
  'grid grid-cols-[4rem_minmax(0,1fr)_2rem] items-center gap-x-2 gap-y-1 px-2 sm:grid-cols-[6rem_minmax(0,1fr)_6.5rem_2rem] sm:gap-x-4 sm:px-3'

const createRows = (items) =>
  items.map((item, index) => ({
    id: `${Date.now()}-${index}-${item.key}`,
    key: item.key,
    action: item.action,
    amount: String(item.amount),
  }))

export default function PlayerSettingsModal({ hotkeys, onSave }) {
  const seedRef = useRef(0)
  const newKeyRef = useRef(null)
  const savedHotkeys = Array.isArray(hotkeys) && hotkeys.length ? hotkeys : DEFAULT_PLAYER_HOTKEYS
  const [rows, setRows] = useState(() => createRows(savedHotkeys))
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    seedRef.current += 1
    setRows(createRows(savedHotkeys))
    setError('')
    setSuccess('')
    setSaving(false)
  }, [savedHotkeys])

  const hasChanges =
    rows.length !== savedHotkeys.length ||
    rows.some((row, index) => {
      const saved = savedHotkeys[index]
      return (
        row.key !== saved.key || row.action !== saved.action || row.amount !== String(saved.amount)
      )
    })

  const setRowValue = (id, patch) => {
    setRows((current) => current.map((row) => (row.id === id ? { ...row, ...patch } : row)))
  }

  const handleAdd = () => {
    seedRef.current += 1
    const id = `${seedRef.current}-new`
    newKeyRef.current = id
    setRows((current) => [
      ...current,
      {
        id,
        key: '',
        action: PLAYER_HOTKEY_ACTIONS.SEEK,
        amount: '5',
      },
    ])
    setError('')
    setSuccess('')
  }

  const replaceRows = (items) => {
    setRows(createRows(items))
    setError('')
    setSuccess('')
  }

  const handleSave = async () => {
    setError('')
    setSuccess('')
    const seen = new Set()
    const normalized = []
    for (const row of rows) {
      const key = normalizePlayerHotkeyKey(row.key)
      if (!key) {
        setError(zh('请为每个快捷键设置按键', 'Set a key for every shortcut'))
        return
      }
      if (!isSupportedPlayerHotkeyKey(key)) {
        setError(
          zh(
            `按键 ${formatPlayerHotkeyKey(key)} 不支持`,
            `Key ${formatPlayerHotkeyKey(key)} is not supported`
          )
        )
        return
      }
      if (isReservedPlayerHotkeyKey(key)) {
        setError(
          zh(
            `按键 ${formatPlayerHotkeyKey(key)} 已保留给播放/关闭`,
            `Key ${formatPlayerHotkeyKey(key)} is reserved for play/close`
          )
        )
        return
      }
      if (seen.has(key)) {
        setError(
          zh(
            `按键 ${formatPlayerHotkeyKey(key)} 重复了`,
            `Key ${formatPlayerHotkeyKey(key)} is duplicated`
          )
        )
        return
      }
      seen.add(key)
      const item = normalizePlayerHotkey({
        key,
        action: row.action,
        amount: actionNeedsAmount(row.action) ? row.amount : 0,
      })
      if (!item) {
        setError(
          zh(
            `请检查按键 ${formatPlayerHotkeyKey(key)} 的动作和数值`,
            `Check the action and value for key ${formatPlayerHotkeyKey(key)}`
          )
        )
        return
      }
      normalized.push(item)
    }

    setSaving(true)
    try {
      await onSave?.(normalized)
      setSuccess(zh('快捷键保存成功', 'Shortcut settings saved'))
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="text-sm text-zinc-800 dark:text-ui-text">
      <div className="mb-4">
        <h4 className="font-semibold">{zh('播放器快捷键', 'Player shortcuts')}</h4>
        <p className="mt-0.5 text-xs leading-5 text-zinc-500 dark:text-ui-faint">
          {zh(
            '点击键帽后按下新按键，mpv 和网页播放器共用此配置。',
            'Click a key and press its replacement. These shortcuts apply to mpv and the web player.'
          )}
        </p>
      </div>
      <div className="rounded-xl border border-zinc-200 dark:border-ui-border">
        <div
          className={`${rowLayout} rounded-t-xl bg-zinc-50 py-2 text-xs font-medium text-zinc-500 dark:bg-ui-muted dark:text-ui-faint`}
        >
          <div className="text-center">{zh('按键', 'Key')}</div>
          <div className="pl-2 sm:ml-12">{zh('动作', 'Action')}</div>
          <div className="hidden text-center sm:block">{zh('变化值', 'Amount')}</div>
        </div>
        {rows.length === 0 ? (
          <div className="rounded border border-dashed px-4 py-5 text-center text-sm text-gray-500 dark:text-ui-faint">
            {zh('当前没有自定义快捷键', 'No custom shortcuts')}
          </div>
        ) : (
          rows.map((row, index) => {
            const Icon = actionIcons[row.action]
            const label = formatPlayerHotkeyKey(row.key) || String(index + 1)
            return (
              <div
                key={row.id}
                className={`${rowLayout} border-t border-zinc-100 py-1.5 transition-colors last:rounded-b-xl focus-within:bg-blue-50/50 hover:bg-zinc-50 dark:border-ui-border dark:focus-within:bg-ui-blue-surface dark:hover:bg-ui-hover`}
              >
                <input
                  ref={(input) => {
                    if (!input || newKeyRef.current !== row.id) return
                    newKeyRef.current = null
                    input.focus()
                  }}
                  aria-label={zh(`按键 ${index + 1}`, `Key ${index + 1}`)}
                  value={formatPlayerHotkeyKey(row.key)}
                  readOnly
                  onKeyDown={(event) => {
                    if (event.key === 'Tab') return
                    event.preventDefault()
                    event.stopPropagation()
                    const nextKey = normalizePlayerHotkeyKey(event.key)
                    if (!nextKey) return
                    setRowValue(row.id, { key: nextKey })
                    setError('')
                    setSuccess('')
                  }}
                  onFocus={() => setError('')}
                  placeholder={zh('按键', 'Key')}
                  className="h-7 w-auto min-w-8 max-w-full cursor-pointer justify-self-center rounded-md border border-b-2 border-zinc-300 bg-white text-center font-mono text-xs font-semibold shadow-sm outline-none transition hover:border-blue-400 focus:border-blue-500 focus:ring-2 focus:ring-blue-500/20 dark:border-zinc-600 dark:bg-ui-canvas dark:hover:border-blue-400 dark:focus:border-blue-400"
                  size={Math.max(3, label.length + 2)}
                />
                <div className="relative flex min-w-0 max-w-52 items-center sm:ml-12">
                  <Icon
                    className="pointer-events-none absolute left-2 text-zinc-500 dark:text-ui-faint"
                    sx={{ fontSize: 17 }}
                  />
                  <select
                    aria-label={zh(`${label} 的动作`, `Action for ${label}`)}
                    value={row.action}
                    onChange={(event) => {
                      const nextAction = event.target.value
                      setRowValue(row.id, {
                        action: nextAction,
                        amount: !actionNeedsAmount(nextAction)
                          ? '0'
                          : nextAction === PLAYER_HOTKEY_ACTIONS.VOLUME
                            ? '10'
                            : '5',
                      })
                      setError('')
                      setSuccess('')
                    }}
                    className="h-8 w-full cursor-pointer appearance-none truncate rounded-md border border-transparent bg-transparent pl-8 pr-6 text-[13px] outline-none hover:border-zinc-300 focus:border-blue-500 dark:hover:border-zinc-600 dark:[&>option]:bg-ui-surface"
                  >
                    <option value={PLAYER_HOTKEY_ACTIONS.SEEK}>{zh('调节进度', 'Seek')}</option>
                    <option value={PLAYER_HOTKEY_ACTIONS.VOLUME}>{zh('调节音量', 'Volume')}</option>
                    {Object.entries(PLAYER_ACTION_LABELS).map(([action, label]) => (
                      <option key={action} value={action}>
                        {label}
                      </option>
                    ))}
                  </select>
                  <ExpandMoreRounded
                    className="pointer-events-none absolute right-1 text-zinc-400"
                    sx={{ fontSize: 17 }}
                  />
                </div>
                {actionNeedsAmount(row.action) ? (
                  <div className="form-field-group col-start-2 flex h-8 items-center rounded-md border border-zinc-200 bg-white px-2 focus-within:border-blue-500 focus-within:ring-2 focus-within:ring-blue-500/15 sm:col-start-3">
                    <input
                      aria-label={zh(`${label} 的变化值`, `Amount for ${label}`)}
                      type="number"
                      step="1"
                      value={row.amount}
                      onChange={(event) => {
                        setRowValue(row.id, { amount: event.target.value })
                        setError('')
                        setSuccess('')
                      }}
                      className="form-field-input w-full min-w-0 bg-transparent text-center text-[13px] tabular-nums outline-none"
                    />
                    <span className="shrink-0 text-xs text-gray-500 dark:text-ui-faint">
                      {row.action === PLAYER_HOTKEY_ACTIONS.VOLUME ? '%' : zh('秒', 'sec')}
                    </span>
                  </div>
                ) : (
                  <span className="hidden text-center text-zinc-300 dark:text-ui-faint sm:block">
                    —
                  </span>
                )}
                <button
                  type="button"
                  aria-label={zh(`删除快捷键 ${label}`, `Delete shortcut ${label}`)}
                  title={zh('删除', 'Delete')}
                  onClick={() => {
                    setRows((current) => current.filter((item) => item.id !== row.id))
                    setError('')
                    setSuccess('')
                  }}
                  className="col-start-3 row-start-1 flex h-8 w-8 items-center justify-center rounded-lg text-zinc-400 transition-colors hover:bg-red-50 hover:text-red-600 focus-visible:text-red-600 dark:text-ui-faint dark:hover:bg-red-950 dark:hover:text-red-300 sm:col-start-4"
                >
                  <DeleteOutlineRounded sx={{ fontSize: 17 }} />
                </button>
              </div>
            )
          })
        )}
        {fixedShortcuts.map(({ key, label, Icon }) => (
          <div
            key={key}
            className={`${rowLayout} border-t border-zinc-100 py-1.5 text-zinc-500 dark:border-ui-border dark:text-ui-faint`}
          >
            <kbd className="flex h-7 items-center justify-self-center rounded-md border border-b-2 border-zinc-200 bg-zinc-50 px-2 font-mono text-xs font-semibold dark:border-zinc-600 dark:bg-ui-muted">
              {key}
            </kbd>
            <span className="flex h-8 items-center gap-2 pl-2 text-[13px] sm:ml-12">
              <Icon sx={{ fontSize: 17 }} />
              {label}
            </span>
            <span className="hidden text-center text-zinc-300 dark:text-ui-faint sm:block">—</span>
            <LockOutlined
              className="justify-self-center text-zinc-400"
              titleAccess={zh('固定快捷键', 'Fixed shortcut')}
              sx={{ fontSize: 15 }}
            />
          </div>
        ))}
      </div>
      <div className="space-y-2 py-3">
        {error && <div className="text-sm text-red-600 dark:text-red-300">{error}</div>}
        {success && <div className="text-sm text-emerald-600 dark:text-emerald-300">{success}</div>}

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={handleAdd}
              className="inline-flex items-center gap-1 rounded-lg px-2 py-2 text-xs font-medium text-zinc-600 hover:bg-zinc-100 dark:text-ui-secondary dark:hover:bg-ui-hover sm:text-sm"
            >
              <AddRounded sx={{ fontSize: 17 }} />
              {zh('新增快捷键', 'Add shortcut')}
            </button>
            <button
              type="button"
              onClick={() => replaceRows(DEFAULT_PLAYER_HOTKEYS)}
              title={zh('恢复默认', 'Restore defaults')}
              className="inline-flex items-center gap-1 rounded-lg px-2 py-2 text-xs font-medium text-zinc-600 hover:bg-zinc-100 dark:text-ui-secondary dark:hover:bg-ui-hover sm:text-sm"
            >
              <RestartAltRounded sx={{ fontSize: 17 }} />
              <span className="sr-only sm:not-sr-only">{zh('恢复默认', 'Restore defaults')}</span>
            </button>
          </div>
          <div className="ml-auto flex items-center gap-2">
            {hasChanges && (
              <button
                type="button"
                onClick={() => replaceRows(savedHotkeys)}
                disabled={saving}
                className="rounded-lg px-3 py-2 text-sm text-zinc-600 hover:bg-zinc-100 disabled:opacity-60 dark:text-ui-secondary dark:hover:bg-ui-hover"
              >
                {zh('取消修改', 'Discard changes')}
              </button>
            )}
            <button
              type="button"
              onClick={handleSave}
              disabled={saving}
              className="rounded-lg bg-ui-primary px-3 py-2 text-sm text-white hover:bg-ui-primary-hover disabled:opacity-60 sm:px-5"
            >
              {saving ? zh('保存中…', 'Saving...') : zh('保存', 'Save')}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
