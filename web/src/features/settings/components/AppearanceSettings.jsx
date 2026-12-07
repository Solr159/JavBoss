import { useState } from 'react'
import { useAppTheme } from '@/app/theme/AppThemeProvider'
import SegmentedControl from '@/shared/ui/SegmentedControl'
import { zh } from '@/utils/i18n'

export default function AppearanceSettings() {
  const { preference, setPreference } = useAppTheme()
  const [storageError, setStorageError] = useState(false)

  return (
    <section className="rounded-2xl border border-zinc-200 bg-white p-5 shadow-sm dark:border-ui-border dark:bg-ui-surface">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h4 className="text-sm font-semibold text-zinc-800 dark:text-ui-text">
            {zh('外观主题', 'Appearance theme')}
          </h4>
        </div>
        <SegmentedControl
          id="appearance-theme"
          label={zh('外观主题', 'Appearance theme')}
          value={preference}
          disabled={!setPreference}
          onChange={(value) => setStorageError(!setPreference(value))}
          options={[
            { value: 'light', label: zh('浅色', 'Light') },
            { value: 'dark', label: zh('深色', 'Dark') },
            { value: 'system', label: zh('跟随系统', 'System') },
          ]}
        />
      </div>
      {storageError && (
        <p role="alert" className="mt-3 text-xs text-amber-700 dark:text-amber-300">
          {zh(
            '浏览器无法保存主题，本次选择仅在当前页面生效。',
            'The browser could not save your theme. This choice only applies to the current page.'
          )}
        </p>
      )}
    </section>
  )
}
