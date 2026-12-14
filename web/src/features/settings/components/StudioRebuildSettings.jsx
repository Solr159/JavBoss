import { useState } from 'react'
import { rebuildJavStudios } from '@/features/jav/api'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'

export default function StudioRebuildSettings() {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')

  async function handleRebuild() {
    if (
      !window.confirm(
        zh(
          '确定重置全库片商数据？所有片商、别名、片商收藏以及作品和系列的片商关联都会被清空。不会自动备份，操作无法撤销。部分片商信息可能无法重新获取。',
          'Reset studio data for the entire library? All studios, aliases, studio favorites and studio links on works and series will be removed. There is no automatic backup or undo. Some studio information may not be recovered.'
        )
      )
    )
      return
    setBusy(true)
    setMessage('')
    try {
      await rebuildJavStudios()
      setMessage(
        zh(
          '已清空片商数据，后台将逐步补全。',
          'Studio data cleared. Background jobs will repopulate it over time.'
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
              'v2.2.0 及更早版本可能误合并部分片商导致数据有误，重置将清除所有片商相关数据并自动重新识别。',
              'Version 2.2.0 and earlier may have incorrectly merged some studios, resulting in inaccurate data. Resetting clears all studio-related data and automatically identifies studios again.'
            )}
          </p>
        </div>
        <button
          type="button"
          onClick={handleRebuild}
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
    </section>
  )
}
