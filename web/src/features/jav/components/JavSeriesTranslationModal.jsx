import { useState } from 'react'
import AppModal from '@/shared/ui/AppModal'
import { useStore } from '@/store'
import { updateJavSeriesTranslation } from '@/features/jav/api'
import JavTranslationFields from '@/features/jav/components/JavTranslationFields'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

export default function JavSeriesTranslationModal({ item: initialItem, onClose, onSaved }) {
  const [item] = useState(initialItem)
  const [draft, setDraft] = useState({ source: item.name, translation: item.zh_name || '' })
  const [translationMode, setTranslationMode] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const patchSeries = useStore((state) => state.patchJavSeries)
  const busy = saving || Boolean(translationMode)
  const name = draft.source.trim()

  const save = async (event) => {
    event.preventDefault()
    if (busy || !name) return
    setSaving(true)
    setError('')
    try {
      const updated = await updateJavSeriesTranslation(item.id, {
        original_name: item.name,
        original_zh_name: item.zh_name ?? '',
        name,
        zh_name: draft.translation.trim(),
      })
      patchSeries(updated)
      onSaved?.(updated)
      onClose()
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <AppModal
      ariaLabel={zh('编辑系列', 'Edit series')}
      className="p-4"
      closeDisabled={busy}
      contentComponent="form"
      contentProps={{ onSubmit: save }}
      contentClassName="flex max-h-[90vh] w-full max-w-2xl flex-col rounded-lg bg-white dark:bg-ui-surface shadow-2xl"
      onClose={onClose}
      zIndex={1700}
    >
      <div className="mb-4 flex items-center gap-2 px-5 pt-5">
        <div className="text-base font-semibold text-gray-900 dark:text-ui-text">
          {zh('编辑系列', 'Edit series')}
        </div>
        <button
          type="button"
          className="ml-auto rounded px-2 py-1 text-xl leading-none text-gray-500 hover:bg-gray-100 hover:text-gray-900 dark:text-ui-faint dark:hover:bg-ui-hover dark:hover:text-ui-text"
          onClick={onClose}
          disabled={busy}
          aria-label={zh('关闭', 'Close')}
        >
          ×
        </button>
      </div>
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 pb-5">
        <JavTranslationFields
          series
          itemId={item.id}
          draft={draft}
          onChange={setDraft}
          busy={busy}
          translationMode={translationMode}
          onModeChange={setTranslationMode}
          onError={setError}
        />
        {error && (
          <div role="alert" className="text-sm text-red-600 dark:text-red-300">
            {error}
          </div>
        )}
      </div>
      <div className="flex justify-end gap-2 border-t border-gray-200 p-5 dark:border-ui-border">
        <button
          type="button"
          className="rounded-md border border-gray-300 px-4 py-2 text-sm text-gray-700 hover:bg-gray-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
          onClick={onClose}
          disabled={busy}
        >
          {zh('取消', 'Cancel')}
        </button>
        <button
          type="submit"
          className={`rounded-md px-4 py-2 text-sm font-medium text-white disabled:opacity-50 ${
            saving ? 'cursor-wait bg-blue-400' : 'bg-ui-primary hover:bg-ui-primary-hover'
          }`}
          disabled={busy || !name}
        >
          {saving ? zh('保存中...', 'Saving...') : zh('保存', 'Save')}
        </button>
      </div>
    </AppModal>
  )
}
