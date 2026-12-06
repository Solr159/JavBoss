import { zh } from '@/utils/i18n'

export default function TagBar({
  tags,
  onToggle,
  multiSelect,
  selectedIds,
  onSelect,
  variant = 'default',
  tagClassName,
  isTagDisabled,
}) {
  const neumorphic = variant === 'neumorphic'
  return (
    <div className={`flex flex-wrap gap-2 ${neumorphic ? 'tag-bar-neumorphic' : ''}`}>
      {tags.map((t) => {
        const checked = selectedIds?.includes(t.id)
        const count = Number.isFinite(t.count) ? t.count : null
        const extraClassName = tagClassName?.(t) || ''
        const disabled = Boolean(isTagDisabled?.(t))
        if (multiSelect) {
          return (
            <label
              key={`${t.id}-${t.provider || 0}`}
              className={`${
                neumorphic
                  ? `skeuo-tag skeuo-tag--toggle ${extraClassName} ${checked ? 'skeuo-tag--selected' : ''}`
                  : 'inline-flex items-center gap-2 rounded px-2 py-1 text-sm text-slate-700 transition hover:bg-slate-100 dark:text-ui-secondary dark:hover:bg-ui-hover'
              } ${disabled ? 'cursor-not-allowed opacity-50' : ''}`}
            >
              <input
                type="checkbox"
                checked={!!checked}
                disabled={disabled}
                onChange={() => onSelect?.(t.id)}
                className={
                  neumorphic
                    ? 'skeuo-tag-check h-3.5 w-3.5 rounded border-slate-300 text-slate-900 focus:ring-slate-400 dark:border-ui-border dark:text-ui-text dark:focus:ring-ui-border'
                    : 'h-3.5 w-3.5 rounded border-slate-300 text-slate-900 focus:ring-slate-400 dark:border-ui-border dark:text-ui-text dark:focus:ring-ui-border'
                }
              />
              <span className={`select-none ${neumorphic ? 'skeuo-tag-label' : ''}`}>{t.name}</span>
              {count !== null && (
                <span
                  className={
                    neumorphic
                      ? 'skeuo-tag-count'
                      : 'rounded-full bg-slate-100 px-1.5 text-[10px] text-slate-500 dark:bg-ui-muted dark:text-ui-faint'
                  }
                >
                  {count}
                </span>
              )}
            </label>
          )
        }
        return (
          <button
            key={`${t.id}-${t.provider || 0}`}
            type="button"
            disabled={disabled}
            className={
              neumorphic
                ? `skeuo-tag skeuo-tag--button ${extraClassName}`
                : 'rounded px-2 py-1 text-sm text-slate-700 transition hover:bg-slate-100 dark:text-ui-secondary dark:hover:bg-ui-hover'
            }
            onClick={() => onToggle(t.name)}
            title={t.name}
            aria-label={zh(`筛选标签 ${t.name}`, `Filter tag ${t.name}`)}
          >
            <span
              className={`inline-flex items-center gap-1 ${neumorphic ? 'skeuo-tag-label' : ''}`}
            >
              {t.name}
              {count !== null && (
                <span
                  className={
                    neumorphic
                      ? 'skeuo-tag-count'
                      : 'rounded-full bg-slate-100 px-1.5 text-[10px] text-slate-500 dark:bg-ui-muted dark:text-ui-faint'
                  }
                >
                  {count}
                </span>
              )}
            </span>
          </button>
        )
      })}
    </div>
  )
}
