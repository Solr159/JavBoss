import { useState } from 'react'
import { Button, TextField } from '@mui/material'
import { deleteJavFilterPreset, saveJavFilterPreset } from '@/features/jav/api'
import JavFilterPresetChips from '@/features/jav/components/JavFilterPresetChips'
import AppModal from '@/shared/ui/AppModal'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

const titles = {
  create: zh('保存筛选条件', 'Save filters'),
  rename: zh('重命名筛选', 'Rename quick filter'),
  overwrite: zh('用当前筛选覆盖', 'Replace with current filters'),
  delete: zh('删除常用筛选', 'Delete quick filter'),
  apply: zh('部分筛选条件已失效', 'Some filters are unavailable'),
}

const actions = {
  create: zh('保存', 'Save'),
  rename: zh('保存', 'Save'),
  overwrite: zh('覆盖', 'Replace'),
  delete: zh('删除', 'Delete'),
  apply: zh('应用剩余条件', 'Apply remaining filters'),
}

export default function JavFilterPresetDialog({
  action,
  preset,
  current,
  currentLabels,
  onClose,
  onSaved,
  onApply,
}) {
  const [name, setName] = useState(preset?.name || '')
  const displayName = preset?.displayName
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const editingName = action === 'create' || action === 'rename'
  const labels = action === 'create' || action === 'overwrite' ? currentLabels : preset.labels
  const submit = async (event) => {
    event.preventDefault()
    if (busy) return
    if (action === 'apply') {
      onApply(preset.query)
      return
    }
    setBusy(true)
    setError('')
    try {
      if (action === 'delete') await deleteJavFilterPreset(preset.id)
      else
        await saveJavFilterPreset(preset?.id, {
          ...(editingName ? { name: name.trim() } : {}),
          ...(action !== 'rename' ? { filters: current } : {}),
        })
      onSaved()
    } catch (err) {
      setError(getErrorMessage(err))
      setBusy(false)
    }
  }
  return (
    <AppModal
      contentComponent="form"
      contentProps={{ onSubmit: submit }}
      ariaLabel={titles[action]}
      closeDisabled={busy}
      onClose={onClose}
      contentClassName="flex max-h-[85dvh] w-[26rem] max-w-[calc(100vw-2rem)] flex-col gap-4 overflow-auto rounded-2xl bg-white p-5 text-sm text-slate-800 shadow-xl dark:bg-ui-surface dark:text-ui-primary"
    >
      <h2 className="text-base font-semibold">{titles[action]}</h2>
      {editingName ? (
        <TextField
          size="small"
          label={zh('名称（选填）', 'Name (optional)')}
          helperText={zh('留空时只显示筛选条件。', 'Leave blank to show only the filters.')}
          value={name}
          disabled={busy}
          onChange={(event) => setName(event.target.value)}
        />
      ) : (
        <p className="break-words">
          {action === 'delete'
            ? zh(
                `确定删除「${displayName}」？当前筛选不会改变。`,
                `Delete “${displayName}”? Your current filters will stay in place.`
              )
            : action === 'overwrite'
              ? zh(
                  `确定将「${displayName}」替换为以下条件？`,
                  `Replace “${displayName}” with these filters?`
                )
              : zh(
                  `「${displayName}」中的以下条件已失效。本次将忽略这些条件，常用筛选保持不变。`,
                  `The following filters in “${displayName}” will be skipped this time. The quick filter will stay unchanged.`
                )}
        </p>
      )}
      {action === 'apply' && (
        <p className="text-amber-700 dark:text-amber-300">{preset.missing.join(' · ')}</p>
      )}
      {action !== 'delete' && action !== 'rename' && <JavFilterPresetChips labels={labels} />}
      {error && (
        <p role="alert" className="text-red-600 dark:text-red-400">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button color="inherit" disabled={busy} onClick={onClose}>
          {zh('取消', 'Cancel')}
        </Button>
        <Button
          variant="contained"
          disableElevation
          type="submit"
          color={action === 'delete' ? 'error' : 'primary'}
          disabled={busy}
        >
          {actions[action]}
        </Button>
      </div>
    </AppModal>
  )
}
