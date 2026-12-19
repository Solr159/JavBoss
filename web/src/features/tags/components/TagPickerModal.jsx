import { useState } from 'react'
import TagCreateForm from '@/features/tags/components/TagCreateForm'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'

export default function TagPickerModal({
  open,
  tags,
  selectedIds,
  onToggleChoice,
  onCreateTag,
  onClose,
  onSave,
  saveDisabled,
}) {
  const [creating, setCreating] = useState(false)

  if (!open) return null

  const list = Array.isArray(tags) ? tags : []
  const selected = Array.isArray(selectedIds) ? selectedIds : []

  return (
    <AppModal
      ariaLabel={zh('选择标签', 'Choose Tags')}
      className="px-4"
      closeDisabled={creating}
      contentClassName="w-full max-w-xs rounded-lg bg-white dark:bg-ui-surface p-4 shadow-xl"
      onClose={onClose}
    >
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-base font-semibold">{zh('选择标签', 'Choose Tags')}</h2>
        <button
          onClick={onClose}
          disabled={creating}
          className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 dark:text-ui-faint dark:hover:bg-ui-hover"
          aria-label={zh('关闭标签选择', 'Close Tag Picker')}
        >
          ✕
        </button>
      </div>
      <TagCreateForm
        tags={list}
        onCreateTag={onCreateTag}
        onToggleChoice={onToggleChoice}
        onCreatingChange={setCreating}
        disabled={creating}
      />
      <div className="max-h-64 space-y-1 overflow-y-auto rounded border p-2">
        {list.map((tag) => {
          const checked = selected.includes(String(tag.id))
          return (
            <label
              key={`${tag.id}-${tag.provider || 0}`}
              className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 hover:bg-gray-50 dark:hover:bg-ui-hover"
            >
              <input
                type="checkbox"
                checked={checked}
                disabled={creating}
                onChange={(e) => onToggleChoice?.(tag.id, e.target.checked)}
              />
              <span className="text-sm text-gray-800 dark:text-ui-text">{tag.name}</span>
            </label>
          )
        })}
      </div>
      <div className="mt-3 flex justify-end gap-2">
        <button
          onClick={onClose}
          disabled={creating}
          className="rounded border px-3 py-1.5 text-sm hover:bg-gray-50 disabled:opacity-50 dark:hover:bg-ui-hover"
        >
          {zh('取消', 'Cancel')}
        </button>
        <button
          onClick={onSave}
          className="rounded bg-ui-primary px-3 py-1.5 text-sm text-white hover:bg-ui-primary-hover disabled:opacity-50"
          disabled={saveDisabled || creating}
        >
          {zh('保存', 'Save')}
        </button>
      </div>
    </AppModal>
  )
}
