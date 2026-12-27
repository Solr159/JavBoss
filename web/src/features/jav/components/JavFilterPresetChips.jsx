export default function JavFilterPresetChips({ labels, active = false }) {
  if (!labels.length) return null
  const colors = active
    ? 'border-blue-200 bg-white text-blue-800 dark:border-ui-blue-border dark:bg-ui-surface dark:text-blue-200'
    : 'border-slate-200 bg-slate-50 text-slate-700 dark:border-ui-border dark:bg-ui-muted dark:text-slate-200'
  return (
    <span className="flex flex-wrap gap-1">
      {labels.map((label, index) => (
        <span
          key={index}
          title={label}
          className={`max-w-full truncate rounded-full border px-2 py-0.5 text-[11px] font-medium leading-4 ${colors}`}
        >
          {label}
        </span>
      ))}
    </span>
  )
}
