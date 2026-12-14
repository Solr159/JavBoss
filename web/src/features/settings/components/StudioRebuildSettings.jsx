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
          '确定重建全库片商数据？所有片商、别名、片商收藏以及作品和系列的片商关联都会被清空。不会自动备份，操作无法撤销。部分片商信息可能无法重新获取。',
          'Rebuild studios for the entire library? All studios, aliases, studio favorites and studio links on works and series will be removed. There is no automatic backup or undo. Some studio information may not be recovered.'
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
            {zh('片商数据维护', 'Studio maintenance')}
          </h4>
          <p className="mt-2 text-sm text-zinc-500 dark:text-ui-faint">
            {zh(
              '清空全库片商数据后，后台会重新识别作品和系列的片商。手动修改、别名和片商收藏会丢失，不会自动备份。',
              'Clear all studio data and let background jobs identify studios for works and series again. Manual edits, aliases and studio favorites will be lost. No automatic backup is made.'
            )}
          </p>
        </div>
        <button
          type="button"
          onClick={handleRebuild}
          disabled={busy}
          className="rounded-xl border border-red-300 px-4 py-2 text-sm font-medium text-red-600 hover:bg-red-50 disabled:opacity-60 dark:border-red-900 dark:text-red-300 dark:hover:bg-red-950"
        >
          {busy ? zh('正在清空…', 'Clearing…') : zh('重建片商数据', 'Rebuild studios')}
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
