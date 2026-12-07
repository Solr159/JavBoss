import { useId } from 'react'

export default function SegmentedControl({
  id,
  label,
  options,
  value,
  onChange,
  disabled = false,
}) {
  const name = useId()

  return (
    <div
      id={id}
      role="radiogroup"
      aria-label={label}
      className="inline-flex shrink-0 divide-x divide-slate-200 overflow-hidden rounded-lg border border-slate-200 dark:divide-ui-border dark:border-ui-border"
    >
      {options.map((option) => (
        <label key={option.value} className="relative cursor-pointer">
          <input
            type="radio"
            name={name}
            value={option.value}
            checked={value === option.value}
            disabled={disabled}
            onChange={() => onChange?.(option.value)}
            className="peer sr-only"
          />
          <span className="block min-w-14 bg-white px-3 py-1.5 text-center text-sm text-slate-600 hover:bg-slate-50 peer-checked:bg-blue-100 peer-checked:text-blue-700 peer-focus-visible:ring-2 peer-focus-visible:ring-inset peer-focus-visible:ring-blue-400 peer-disabled:cursor-default peer-disabled:opacity-50 dark:bg-ui-surface dark:text-ui-secondary dark:hover:bg-ui-hover dark:peer-checked:bg-ui-blue-surface dark:peer-checked:text-blue-300">
            {option.label}
          </span>
        </label>
      ))}
    </div>
  )
}
