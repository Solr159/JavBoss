import { useState } from 'react'
import { Button } from '@mui/material'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

export default function SelectionScrapeModal({ items, onClose, onSave }) {
  const [mode, setMode] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const ids = Array.from(new Set(items.map((item) => item.video_id)))
  const invalid = ids.some((id) => !Number.isSafeInteger(id) || id <= 0)
  const title = zh('批量刮削设置', 'Bulk Scrape Settings')
  const choices = [
    {
      value: 'auto',
      label: zh('自动刮削：根据文件名', 'Automatic scrape: by filename'),
      detail: zh(
        '这是所有视频文件的初始默认设置',
        'This is the initial default setting for all video files.'
      ),
    },
    {
      value: 'skip',
      label: zh('不刮削', 'Do Not Scrape'),
      detail: zh(
        '立即解除已有的 JAV 关联，后续扫描将跳过这些视频。您可将更多视频设置为此项以加快单次目录扫描的速度。',
        'Remove existing JAV links immediately and skip these videos in future scans. You can apply this setting to more videos to speed up each directory scan.'
      ),
    },
  ]

  const save = async () => {
    setSaving(true)
    setError('')
    try {
      await onSave(ids, mode)
    } catch (err) {
      setError(getErrorMessage(err))
      setSaving(false)
    }
  }

  return (
    <AppModal
      ariaLabel={title}
      onClose={onClose}
      closeDisabled={saving}
      className="px-4"
      contentClassName="max-h-[90vh] w-full max-w-md overflow-y-auto rounded-xl bg-white p-5 shadow-xl dark:bg-ui-surface"
    >
      <h2 className="text-base font-semibold">{title}</h2>
      <p className="mt-1 text-xs leading-5 text-gray-500 dark:text-ui-secondary">
        {zh(
          `已选 ${items.length} 个文件。`,
          items.length === 1 ? '1 file selected.' : `${items.length} files selected.`
        )}
      </p>
      <div className="my-5 space-y-2">
        {choices.map(({ value, label, detail }) => (
          <label
            key={value}
            className={`grid cursor-pointer grid-cols-[auto_1fr] items-start gap-x-3 rounded-lg border p-3 text-sm font-medium ${mode === value ? 'border-blue-500 bg-blue-50 dark:bg-ui-blue-surface' : 'border-gray-200 hover:bg-gray-50 dark:border-ui-border dark:hover:bg-ui-hover'}`}
          >
            <input
              type="radio"
              name="bulk-scrape-mode"
              value={value}
              checked={mode === value}
              disabled={saving}
              onChange={() => setMode(value)}
              className="row-span-2 mt-1 accent-ui-primary"
            />
            {label}
            <span className="mt-1 text-xs font-normal leading-5 text-gray-500 dark:text-ui-secondary">
              {detail}
            </span>
          </label>
        ))}
      </div>
      {(invalid || error) && (
        <p role="alert" className="mb-4 text-sm text-red-500">
          {invalid
            ? zh(
                '部分文件缺少视频 ID，请重新选择。',
                'Some files lack a video ID. Select the files again.'
              )
            : error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button size="small" disabled={saving} onClick={onClose}>
          {zh('取消', 'Cancel')}
        </Button>
        <Button
          size="small"
          variant="contained"
          disabled={!mode || saving || invalid}
          onClick={save}
        >
          {saving ? zh('保存中…', 'Saving…') : zh('保存', 'Save')}
        </Button>
      </div>
    </AppModal>
  )
}
