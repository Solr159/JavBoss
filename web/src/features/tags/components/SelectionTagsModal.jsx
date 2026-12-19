import { useState } from 'react'
import TagCreateForm from '@/features/tags/components/TagCreateForm'
import { Button } from '@mui/material'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'

export default function SelectionTagsModal({
  open,
  onClose,
  tags,
  action = 'add',
  selectedChoices,
  onToggleChoice,
  onCreateTag,
  onConfirm,
  confirmDisabled,
  saving = false,
}) {
  const [creating, setCreating] = useState(false)
  const busy = saving || creating
  if (!open) return null

  const list = Array.isArray(tags) ? tags : []
  const selected = Array.isArray(selectedChoices) ? selectedChoices : []
  const isRemove = action === 'remove'
  const title = isRemove ? zh('移除标签', 'Remove Tags') : zh('添加标签', 'Add Tags')
  const confirmLabel = isRemove ? zh('移除', 'Remove') : zh('添加', 'Add')

  return (
    <AppModal
      ariaLabel={title}
      className="px-4"
      closeDisabled={busy}
      contentClassName="flex max-h-[85vh] flex-col w-full max-w-xs rounded-lg bg-white dark:bg-ui-surface p-4 shadow-xl"
      onClose={onClose}
      zIndex={1600}
    >
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-base font-semibold">{title}</h2>
        <button
          onClick={onClose}
          disabled={busy}
          className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 dark:text-ui-faint dark:hover:bg-ui-hover"
          aria-label={zh('关闭标签选择', 'Close Tag Picker')}
        >
          ✕
        </button>
      </div>
      {!isRemove && (
        <TagCreateForm
          tags={list}
          onCreateTag={onCreateTag}
          onToggleChoice={onToggleChoice}
          onCreatingChange={setCreating}
          disabled={busy}
        />
      )}
      <div className="max-h-64 min-h-0 space-y-1 overflow-y-auto rounded border p-2">
        {list.length === 0 ? (
          <div className="px-2 py-1 text-sm text-gray-500 dark:text-ui-faint">
            {zh('暂无标签', 'No tags')}
          </div>
        ) : (
          list.map((tag) => {
            const checked = selected.includes(String(tag.id))
            return (
              <label
                key={tag.id}
                className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 hover:bg-gray-50 dark:hover:bg-ui-hover"
              >
                <input
                  type="checkbox"
                  checked={checked}
                  disabled={busy}
                  onChange={(e) => onToggleChoice?.(tag.id, e.target.checked)}
                />
                <span className="text-sm text-gray-800 dark:text-ui-text">{tag.name}</span>
              </label>
            )
          })
        )}
      </div>
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="outlined" size="small" disabled={busy} onClick={onClose}>
          {zh('取消', 'Cancel')}
        </Button>
        <Button
          variant="contained"
          size="small"
          onClick={onConfirm}
          disabled={confirmDisabled || busy}
        >
          {confirmLabel}
        </Button>
      </div>
    </AppModal>
  )
}
