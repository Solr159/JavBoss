import { useState } from 'react'
import AppModal from '@/shared/ui/AppModal'
import { rebuildJavStudios } from '@/features/jav/api'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

export default function StudioRebuildSettings() {
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')

  async function handleRebuild() {
    setConfirming(false)
    setBusy(true)
    setMessage('')
    try {
      await rebuildJavStudios()
      setMessage(
        zh(
          '已清空片商数据，后台将逐步补全，请耐心等待。',
          'Studio data cleared. Please wait while background jobs restore studio information.'
        )
      )
    } catch (error) {
      setMessage(getErrorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="rounded-2xl border border-zinc-200 bg-white p-5 shadow-sm dark:border-ui-border dark:bg-ui-surface">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="max-w-2xl flex-1 basis-64">
          <h4 className="text-sm font-semibold text-zinc-900 dark:text-ui-text">
            {zh('重置片商数据', 'Reset studio data')}
          </h4>
          <p className="mt-2 text-sm text-zinc-500 dark:text-ui-faint">
            {zh(
              'v2.2.0 及更早版本可能误合并片商。如果你发现库中存在片商 B 被误列为片商 A 的别名的情况，建议重置。重置会清除所有片商相关数据并自动重新识别片商。',
              'Version 2.2.0 and earlier may have merged unrelated studios. If you find studio B incorrectly listed as an alias of studio A in your library, we recommend a reset. This clears all studio-related data and automatically identifies studios again.'
            )}
          </p>
        </div>
        <button
          type="button"
          onClick={() => setConfirming(true)}
          disabled={busy}
          className="rounded-xl border border-red-300 px-4 py-2 text-sm font-medium text-red-600 hover:bg-red-50 disabled:opacity-60 dark:border-red-900 dark:text-red-300 dark:hover:bg-red-950"
        >
          {busy ? zh('正在清空…', 'Clearing…') : zh('重置片商数据', 'Reset studio data')}
        </button>
      </div>
      {message && (
        <p role="status" className="mt-3 text-sm text-zinc-700 dark:text-ui-text">
          {message}
        </p>
      )}
      <AppModal
        open={confirming}
        onClose={() => setConfirming(false)}
        ariaLabelledby="studio-reset-title"
        contentProps={{ 'aria-describedby': 'studio-reset-description' }}
        zIndex={1400}
        className="p-4"
        contentClassName="max-h-full w-full max-w-md overflow-y-auto rounded-2xl border border-zinc-200 bg-white p-6 shadow-2xl dark:border-ui-border dark:bg-ui-surface"
      >
        <h3
          id="studio-reset-title"
          className="text-lg font-semibold text-zinc-900 dark:text-ui-text"
        >
          {zh('确定重置全库片商数据？', 'Reset studio data for the entire library?')}
        </h3>
        <div
          id="studio-reset-description"
          className="mt-3 space-y-2 text-sm leading-relaxed text-zinc-600 dark:text-ui-secondary"
        >
          <p>
            {zh(
              '将清空所有片商、别名和片商收藏，并解除作品和系列与片商的关联。后台会重新识别片商，部分信息可能无法恢复。',
              'All studios, aliases, studio favorites and studio links on works and series will be cleared. Background jobs will identify studios again, but some information may not be recovered.'
            )}
          </p>
        </div>
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            onClick={() => setConfirming(false)}
            className="rounded-xl border border-zinc-200 px-4 py-2 text-sm font-medium text-zinc-700 hover:bg-zinc-50 dark:border-ui-border dark:text-ui-text dark:hover:bg-ui-hover"
          >
            {zh('取消', 'Cancel')}
          </button>
          <button
            type="button"
            onClick={handleRebuild}
            disabled={busy}
            className="rounded-xl bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-60"
          >
            {zh('确认重置', 'Confirm reset')}
          </button>
        </div>
      </AppModal>
    </section>
  )
}
