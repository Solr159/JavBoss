import RefreshOutlinedIcon from '@mui/icons-material/RefreshOutlined'
import { useStore } from '@/store'
import { translateJavSeriesName, translateJavTitle } from '@/features/jav/api'
import {
  parseTranslationConfig,
  preferChineseSeries,
  preferChineseTitle,
} from '@/features/jav/titleTranslation'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

export default function JavTranslationFields({
  itemId,
  series = false,
  draft,
  onChange,
  busy,
  translationMode,
  onModeChange,
  onError,
}) {
  const field = series ? 'series-name' : 'title'
  const { source, translation, refreshedSource } = draft
  const translationCaps = useStore((state) => state.config?.jav_title_translation_capabilities)
  const reasoning = parseTranslationConfig(translationCaps).reasoning
  const translationEnabled = useStore((state) =>
    series ? preferChineseSeries(state.config) : preferChineseTitle(state.config)
  )
  const translationActions = !translationEnabled
    ? []
    : [
        { mode: 'default', label: zh('快速重新翻译', 'Quick retranslation'), thinking: false },
        {
          mode: 'thinking',
          label: zh('重新推理翻译', 'Retranslate with reasoning'),
          thinking: true,
        },
      ]

  const translate = async (thinking) => {
    const original = source.trim()
    if (!itemId || !original || busy) return
    onModeChange(thinking ? 'thinking' : 'default')
    onError('')
    try {
      const result = series
        ? await translateJavSeriesName(itemId, { name: original, thinking })
        : await translateJavTitle(itemId, { title: original, thinking })
      onChange({
        source,
        translation: series ? result.zh_name : result.zh_title,
        refreshedSource: original,
      })
    } catch (err) {
      onError(getErrorMessage(err))
    } finally {
      onModeChange('')
    }
  }

  return (
    <>
      <div>
        <label
          className="block text-[13px] font-semibold text-black dark:text-ui-text"
          htmlFor={`jav-${field}-${itemId || 'new'}`}
        >
          {series ? zh('原名', 'Original name') : zh('标题', 'Title')}
        </label>
        <textarea
          id={`jav-${field}-${itemId || 'new'}`}
          rows={2}
          maxLength={series ? 8192 : undefined}
          value={source}
          required={series}
          onChange={(event) => {
            const nextSource = event.target.value
            if (refreshedSource != null && nextSource.trim() !== refreshedSource) {
              onChange({ source: nextSource, translation: '' })
            } else {
              onChange({ ...draft, source: nextSource })
            }
            onError('')
          }}
          className="form-field mt-2 w-full resize-y rounded-lg border border-ui-border/80 bg-ui-canvas px-3 py-2 text-sm leading-relaxed text-ui-text outline-none hover:border-ui-faint/50 focus:border-blue-400 focus:bg-ui-surface focus:ring-2 focus:ring-blue-500/10"
          disabled={busy}
        />
      </div>
      <div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <label
            className="block text-[13px] font-semibold text-black dark:text-ui-text"
            htmlFor={`jav-zh-${field}-${itemId || 'new'}`}
          >
            {series ? zh('译名', 'Chinese name') : zh('中文标题', 'Chinese title')}
          </label>
          <div className="flex flex-wrap items-center gap-2">
            {translationActions.map(({ mode, label, thinking }) => {
              const active = translationMode === mode
              return (
                <button
                  key={mode}
                  type="button"
                  onClick={() => void translate(thinking)}
                  disabled={
                    !itemId ||
                    !source.trim() ||
                    busy ||
                    reasoning === 'unknown' ||
                    (!thinking && reasoning === 'always')
                  }
                  title={
                    !thinking && reasoning === 'always'
                      ? zh('此模型无法关闭推理', 'This model cannot disable reasoning')
                      : thinking && reasoning === 'none'
                        ? zh(
                            '此模型不支持推理，将使用快速翻译',
                            'This model does not reason; using quick translation'
                          )
                        : undefined
                  }
                  className="inline-flex items-center gap-1 rounded-md border border-gray-300 px-2 py-1 text-xs text-gray-700 hover:bg-gray-50 disabled:opacity-50 dark:border-ui-border dark:text-ui-secondary dark:hover:bg-ui-hover"
                >
                  <RefreshOutlinedIcon
                    className={active ? 'animate-spin' : ''}
                    sx={{ fontSize: 15 }}
                  />
                  {active ? zh('翻译中…', 'Translating…') : label}
                </button>
              )
            })}
          </div>
        </div>
        <textarea
          id={`jav-zh-${field}-${itemId || 'new'}`}
          rows={2}
          maxLength={series ? 8192 : undefined}
          value={translation}
          onChange={(event) => {
            onChange({ source, translation: event.target.value })
            onError('')
          }}
          className="form-field mt-2 w-full resize-y rounded-lg border border-ui-border/80 bg-ui-canvas px-3 py-2 text-sm leading-relaxed text-ui-text outline-none hover:border-ui-faint/50 focus:border-blue-400 focus:bg-ui-surface focus:ring-2 focus:ring-blue-500/10"
          disabled={busy}
        />
        {translationEnabled && (
          <p className="mt-1 text-xs text-gray-500 dark:text-ui-faint">
            {series
              ? zh(
                  '使用当前原名重新翻译，保存后生效。',
                  'Translate the current original name again. Save to apply.'
                )
              : zh(
                  '使用当前原标题重新翻译，保存后生效。',
                  'Translate the current original title again; save to apply.'
                )}
          </p>
        )}
      </div>
    </>
  )
}
