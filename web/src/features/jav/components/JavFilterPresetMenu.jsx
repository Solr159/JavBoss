import { useEffect, useId, useState } from 'react'
import { Button, IconButton, Menu, MenuItem, Popover } from '@mui/material'
import AddRoundedIcon from '@mui/icons-material/AddRounded'
import BookmarkBorderRoundedIcon from '@mui/icons-material/BookmarkBorderRounded'
import CheckRoundedIcon from '@mui/icons-material/CheckRounded'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import MoreHorizRoundedIcon from '@mui/icons-material/MoreHorizRounded'
import { fetchJavFilterPresets } from '@/features/jav/api'
import { resolveJavPresets, snapshotJavFilters } from '@/features/jav/filterPresets'
import JavFilterPresetChips from '@/features/jav/components/JavFilterPresetChips'
import JavFilterPresetDialog from '@/features/jav/components/JavFilterPresetDialog'
import { useStore } from '@/store'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

const title = zh('常用筛选', 'Quick filters')

function PresetPanel({ filterItems, buildUrl, onApply }) {
  const config = useStore((state) => state.config)
  const query = useStore((state) => state.navigation.pages['jav-list'])
  const [list, setList] = useState(null)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  const [menu, setMenu] = useState(null)
  const [dialog, setDialog] = useState(null)
  const current = snapshotJavFilters(query)
  const currentLabels = filterItems
    .filter((item) => item.key !== 'jav-random')
    .map((item) => item.label)
  const presets = list ? resolveJavPresets(list, config, current) : []

  useEffect(() => {
    const controller = new AbortController()
    fetchJavFilterPresets(controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) setList(data)
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(getErrorMessage(err))
      })
    return () => controller.abort()
  }, [reload])

  const refresh = () => {
    setDialog(null)
    setList(null)
    setError('')
    setReload((value) => value + 1)
  }
  const openDialog = (action, preset) => {
    setMenu(null)
    setDialog({ action, preset })
  }

  return (
    <div className="flex max-h-[75dvh] flex-col text-sm">
      <div className="flex items-center justify-between border-b border-slate-200 px-4 py-2 dark:border-ui-border">
        <h2 className="font-semibold">{title}</h2>
        <Button
          size="small"
          startIcon={<AddRoundedIcon />}
          disabled={!currentLabels.length}
          onClick={() => openDialog('create')}
        >
          {zh('保存当前', 'Save current')}
        </Button>
      </div>
      {error ? (
        <div role="alert" className="px-4 py-3">
          {error} <Button onClick={refresh}>{zh('重试', 'Retry')}</Button>
        </div>
      ) : !presets.length ? (
        <p className="p-5 text-center text-xs text-slate-500 dark:text-ui-secondary">
          {list
            ? zh(
                '点击 保存当前 将当前筛选条件保存为常用筛选。',
                'Click “Save current” to save the current filters as a quick filter.'
              )
            : zh('加载中…', 'Loading…')}
        </p>
      ) : (
        <ul className="min-h-0 overflow-y-auto p-1.5">
          {presets.map((preset) => {
            const { id, name, displayName, query, active, labels, summary, missing, supported } =
              preset
            const warning = !supported
              ? zh('当前版本不支持此喜爱度组合', 'Unsupported rating set')
              : missing.length
                ? zh(`已失效: ${missing.join('、')}`, `Unavailable: ${missing.join(', ')}`)
                : ''
            const content = (
              <>
                <span className="min-w-0 flex-1 space-y-1.5">
                  {(name || !query) && (
                    <span className="block truncate font-semibold">{displayName}</span>
                  )}
                  {supported && <JavFilterPresetChips labels={labels} active={active} />}
                  {warning && (
                    <span className="block truncate text-[11px] text-amber-700 dark:text-amber-300">
                      {warning}
                    </span>
                  )}
                </span>
                {active && <CheckRoundedIcon sx={{ fontSize: 16 }} color="primary" />}
              </>
            )
            const rowProps = {
              className:
                'flex min-w-0 flex-1 items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs',
              title: [displayName, summary, warning].filter(Boolean).join('\n'),
            }
            return (
              <li
                key={id}
                className={`flex items-center rounded-lg pr-1 hover:bg-slate-100 dark:hover:bg-ui-hover ${active ? 'bg-blue-50 dark:bg-ui-blue-surface' : ''}`}
              >
                {query && !warning ? (
                  <a
                    {...rowProps}
                    href={buildUrl(query)}
                    aria-current={active ? 'true' : undefined}
                    onClick={(event) => {
                      if (
                        event.ctrlKey ||
                        event.metaKey ||
                        event.shiftKey ||
                        event.altKey ||
                        event.button !== 0
                      )
                        return
                      event.preventDefault()
                      onApply(query)
                    }}
                  >
                    {content}
                  </a>
                ) : (
                  <button
                    type="button"
                    {...rowProps}
                    disabled={!query}
                    onClick={() => openDialog('apply', preset)}
                  >
                    {content}
                  </button>
                )}
                <IconButton
                  size="small"
                  aria-label={zh(`管理筛选 ${displayName}`, `Manage filter ${displayName}`)}
                  aria-haspopup="menu"
                  onClick={(event) => setMenu({ anchor: event.currentTarget, preset })}
                >
                  <MoreHorizRoundedIcon fontSize="small" />
                </IconButton>
              </li>
            )
          })}
        </ul>
      )}
      {filterItems.some((item) => item.pinned) && (
        <p className="border-t border-slate-200 px-4 py-2.5 text-xs text-slate-500 dark:border-ui-border dark:text-ui-secondary">
          {zh(
            '切换会替换当前条件并取消固定。',
            'Switching replaces the current filters and clears their pins.'
          )}
        </p>
      )}
      <Menu
        slotProps={{ list: { dense: true, sx: { '& .MuiMenuItem-root': { fontSize: 12 } } } }}
        open={Boolean(menu)}
        anchorEl={menu?.anchor}
        onClose={() => setMenu(null)}
        disableScrollLock
      >
        <MenuItem onClick={() => openDialog('rename', menu.preset)}>
          {zh('重命名', 'Rename')}
        </MenuItem>
        <MenuItem
          disabled={!currentLabels.length}
          onClick={() => openDialog('overwrite', menu.preset)}
        >
          {zh('用当前筛选覆盖', 'Replace with current filters')}
        </MenuItem>
        <MenuItem sx={{ color: 'error.main' }} onClick={() => openDialog('delete', menu.preset)}>
          {zh('删除', 'Delete')}
        </MenuItem>
      </Menu>
      {dialog && (
        <JavFilterPresetDialog
          {...dialog}
          current={current}
          currentLabels={currentLabels}
          onClose={() => setDialog(null)}
          onSaved={refresh}
          onApply={onApply}
        />
      )}
    </div>
  )
}

export default function JavFilterPresetMenu({ onApply, ...props }) {
  const [anchor, setAnchor] = useState(null)
  const id = useId()
  return (
    <>
      <button
        type="button"
        title={title}
        aria-label={title}
        aria-haspopup="dialog"
        aria-expanded={Boolean(anchor)}
        aria-controls={anchor ? id : undefined}
        className="inline-flex h-8 shrink-0 items-center rounded-lg px-1.5 text-slate-500 hover:bg-slate-100 hover:text-blue-600 aria-expanded:text-blue-600 dark:text-ui-secondary dark:hover:bg-ui-hover dark:hover:text-blue-300"
        onClick={(event) => setAnchor(event.currentTarget)}
      >
        <BookmarkBorderRoundedIcon fontSize="small" />
        <ExpandMoreRoundedIcon sx={{ fontSize: 16 }} />
      </button>
      <Popover
        open={Boolean(anchor)}
        anchorEl={anchor}
        onClose={() => setAnchor(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
        transformOrigin={{ vertical: 'top', horizontal: 'center' }}
        slotProps={{
          paper: {
            id,
            role: 'dialog',
            'aria-label': title,
            sx: {
              width: '24rem',
              mt: 1,
              borderRadius: 3,
              border: '1px solid',
              borderColor: 'divider',
            },
          },
        }}
      >
        {anchor && (
          <PresetPanel
            {...props}
            onApply={(query) => {
              setAnchor(null)
              onApply(query)
            }}
          />
        )}
      </Popover>
    </>
  )
}
