import { useId, useState } from 'react'
import MenuRoundedIcon from '@mui/icons-material/MenuRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import { defaultSiteReferences, externalSiteDetails } from '@/features/jav/externalLinks'
import { zh } from '@/utils/i18n'

export default function ExternalLinkGroup({ group, label, sites, references, onChange }) {
  const hintID = useId()
  const [pendingSite, setPendingSite] = useState('')
  const [draggedId, setDraggedId] = useState(null)
  const [dropIndex, setDropIndex] = useState(null)
  const [message, setMessage] = useState('')
  const available = sites.filter((site) => !references.includes(site.id))
  const selected = references.map((id) => sites.find((site) => site.id === id)).filter(Boolean)
  const remaining = references.filter((id) => id !== draggedId)
  const commitOrder = (siteID, next) => {
    if (next.every((id, index) => id === references[index])) return
    onChange(next)
    const name = externalSiteDetails(sites.find((site) => site.id === siteID)).name
    setMessage(
      zh(
        `${name} 已移至第 ${next.indexOf(siteID) + 1} 位`,
        `${name} moved to position ${next.indexOf(siteID) + 1}`
      )
    )
  }
  const moveWithKeyboard = (event, siteID) => {
    if (!event.altKey || !['ArrowUp', 'ArrowDown'].includes(event.key)) return
    event.preventDefault()
    const next = [...references]
    const index = next.indexOf(siteID)
    const target = index + (event.key === 'ArrowUp' ? -1 : 1)
    if (target < 0 || target >= next.length) return
    next.splice(index, 1)
    next.splice(target, 0, siteID)
    commitOrder(siteID, next)
  }
  // Native dragging supplies mouse tracking, drag images, scrolling and Escape
  // cancellation. Only the destination and committed order need local logic.
  const destination = (event) => {
    const rows = [...event.currentTarget.querySelectorAll('[data-reference-id]')].filter(
      (row) => row.dataset.referenceId !== draggedId
    )
    const index = rows.findIndex((row) => {
      const rect = row.getBoundingClientRect()
      return event.clientY < rect.top + rect.height / 2
    })
    return index < 0 ? rows.length : index
  }
  const clearDrag = () => {
    setDraggedId(null)
    setDropIndex(null)
  }
  const acceptDrag = (event) => {
    if (!draggedId) return
    event.preventDefault()
    event.dataTransfer.dropEffect = 'move'
    setDropIndex(destination(event))
  }
  return (
    <fieldset
      data-link-group={group}
      className="min-w-0 rounded-lg bg-slate-50 p-3 dark:bg-ui-muted/50"
    >
      <legend className="sr-only">{label}</legend>
      <div className="mb-3 flex items-center justify-between gap-2">
        <span className="text-sm font-medium">{label}</span>
        <span className="text-xs tabular-nums text-slate-500 dark:text-ui-faint">
          {zh(`已添加 ${references.length} 个`, `${references.length} added`)}
        </span>
      </div>
      <ol
        className="space-y-1 py-1"
        aria-label={zh(`${label}网站顺序`, `${label} site order`)}
        onDragEnter={acceptDrag}
        onDragOver={acceptDrag}
        onDragLeave={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget)) setDropIndex(null)
        }}
        onDrop={(event) => {
          if (!draggedId) return
          event.preventDefault()
          const next = [...remaining]
          next.splice(destination(event), 0, draggedId)
          commitOrder(draggedId, next)
          clearDrag()
        }}
      >
        {selected.map((site, index) => {
          const details = externalSiteDetails(site)
          const name = details.name || zh('新站点', 'New site')
          const showDrop =
            draggedId && dropIndex !== null && dropIndex !== references.indexOf(draggedId)
          const before = showDrop && remaining[dropIndex] === site.id
          const after = showDrop && dropIndex === remaining.length && index === selected.length - 1
          return (
            <li
              key={site.id}
              data-reference-id={site.id}
              className={`relative flex min-w-0 items-center gap-2 rounded-lg border border-slate-200 bg-white py-0.5 pl-1 pr-2 text-sm dark:border-ui-border dark:bg-ui-surface ${draggedId === site.id ? 'opacity-40' : ''} ${before ? 'before:pointer-events-none before:absolute before:-top-1 before:left-0 before:right-0 before:border-t-2 before:border-blue-500' : ''} ${after ? 'after:pointer-events-none after:absolute after:-bottom-1 after:left-0 after:right-0 after:border-t-2 after:border-blue-500' : ''}`}
            >
              <button
                type="button"
                draggable
                className="flex h-7 w-7 shrink-0 cursor-grab select-none items-center justify-center rounded text-slate-400 hover:bg-slate-100 hover:text-slate-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 active:cursor-grabbing dark:hover:bg-ui-hover dark:hover:text-ui-text"
                aria-label={zh(`${label}：调整 ${name} 顺序`, `${label}: reorder ${name}`)}
                aria-describedby={hintID}
                title={zh(
                  '按住拖动；Alt + ↑ / ↓ 调整顺序',
                  'Drag to reorder; Alt + Up / Down to move'
                )}
                onKeyDown={(event) => moveWithKeyboard(event, site.id)}
                onDragStart={(event) => {
                  event.dataTransfer.effectAllowed = 'move'
                  event.dataTransfer.setData('text/plain', site.id)
                  const row = event.currentTarget.closest('li')
                  event.dataTransfer.setDragImage(row, 18, row.offsetHeight / 2)
                  setDraggedId(site.id)
                }}
                onDragEnd={clearDrag}
              >
                <MenuRoundedIcon sx={{ fontSize: 17 }} />
              </button>
              <span
                aria-hidden="true"
                className="w-4 shrink-0 text-center text-xs tabular-nums text-slate-400"
              >
                {index + 1}
              </span>
              <img
                src={details.icon}
                alt=""
                draggable={false}
                className="h-4 w-4 shrink-0 object-contain"
              />
              <span className="min-w-0 flex-1 truncate" title={name}>
                {name}
              </span>
              <button
                type="button"
                aria-label={zh(`从${label}移除 ${name}`, `Remove ${name} from ${label}`)}
                title={zh('移除', 'Remove')}
                className="flex h-7 w-7 shrink-0 items-center justify-center rounded text-slate-400 hover:bg-red-50 hover:text-red-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 dark:hover:bg-red-500/10 dark:hover:text-red-300"
                onClick={() => onChange(references.filter((id) => id !== site.id))}
              >
                <CloseRoundedIcon sx={{ fontSize: 16 }} />
              </button>
            </li>
          )
        })}
      </ol>
      {!selected.length && (
        <p className="rounded-lg border border-dashed border-slate-200 px-3 py-5 text-center text-xs text-slate-500 dark:border-ui-border dark:text-ui-faint">
          {zh('暂未添加站点，不显示外链', 'No sites added. External links are hidden.')}
        </p>
      )}
      <div className="mt-3 flex min-w-0 gap-2">
        <select
          aria-label={zh(`为${label}选择网站`, `Choose a site for ${label}`)}
          className="form-field min-w-0 flex-1 rounded-lg border border-slate-200 bg-white px-2 py-2 text-xs dark:border-ui-border dark:bg-ui-surface"
          value={available.some((site) => site.id === pendingSite) ? pendingSite : ''}
          disabled={!available.length}
          onChange={(event) => setPendingSite(event.target.value)}
        >
          <option value="">
            {available.length
              ? zh('选择网站…', 'Choose a site…')
              : zh('已添加全部网站', 'All sites added')}
          </option>
          {available.map((site) => (
            <option key={site.id} value={site.id}>
              {externalSiteDetails(site).name || zh('新站点', 'New site')}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="shrink-0 rounded-lg border border-slate-200 px-3 py-2 text-xs hover:bg-slate-100 disabled:opacity-40 dark:border-ui-border dark:hover:bg-ui-hover"
          disabled={!available.some((site) => site.id === pendingSite)}
          onClick={() => {
            onChange([...references, pendingSite])
            setPendingSite('')
          }}
        >
          {zh('添加', 'Add')}
        </button>
      </div>
      <button
        type="button"
        className="mt-3 text-xs text-slate-500 hover:text-blue-600 hover:underline dark:text-ui-faint dark:hover:text-blue-300"
        aria-label={zh(`恢复${label}默认引用`, `Restore ${label} default references`)}
        onClick={() => onChange(defaultSiteReferences(group))}
      >
        {zh('恢复默认', 'Restore defaults')}
      </button>
      <span id={hintID} className="sr-only">
        {zh(
          '按住拖动手柄上下排序，或聚焦手柄后按 Alt 加上下方向键。',
          'Drag the handle up or down, or focus it and press Alt plus the Up or Down arrow.'
        )}
      </span>
      <span role="status" className="sr-only" aria-atomic="true">
        {message}
      </span>
    </fieldset>
  )
}
