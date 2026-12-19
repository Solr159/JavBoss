import { useRef } from 'react'
import Popper from '@mui/material/Popper'
import AddIcon from '@mui/icons-material/Add'
import SearchIcon from '@mui/icons-material/Search'
import { useCloseOnOutsidePointer } from '@/shared/hooks/useCloseOnOutsidePointer'
import { zh } from '@/utils/i18n'

export default function JavAddPicker({
  label,
  placeholder,
  open,
  onOpenChange,
  search,
  onSearchChange,
  onSubmit,
  disabled,
  loading,
  children,
}) {
  const rootRef = useRef(null)
  useCloseOnOutsidePointer(open, rootRef, onOpenChange)

  return (
    <div ref={rootRef} className="inline-flex shrink-0">
      <button
        type="button"
        className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-ui-border text-ui-secondary hover:bg-ui-muted disabled:opacity-60 aria-expanded:border-blue-400 aria-expanded:text-ui-primary"
        onClick={() => onOpenChange(!open)}
        disabled={disabled}
        title={label}
        aria-label={label}
        aria-expanded={open}
      >
        <AddIcon sx={{ fontSize: 13 }} />
      </button>
      <Popper
        open={open}
        anchorEl={() => rootRef.current}
        disablePortal
        placement="bottom-start"
        popperOptions={{ strategy: 'fixed' }}
        modifiers={[
          { name: 'offset', options: { offset: [0, 6] } },
          { name: 'preventOverflow', options: { padding: 12 } },
        ]}
        className="z-30 w-[22rem] max-w-[calc(100vw-5rem)]"
      >
        <div className="jav-picker-panel p-1.5">
          <div className="form-field-group mb-1.5 flex items-center gap-2 rounded-lg border border-ui-border/70 bg-ui-canvas py-1 pl-2 pr-1 text-ui-faint focus-within:border-blue-400 focus-within:bg-ui-surface focus-within:text-ui-primary focus-within:ring-2 focus-within:ring-blue-500/10">
            <SearchIcon sx={{ fontSize: 17 }} />
            <input
              type="search"
              value={search}
              onChange={(event) => onSearchChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
                event.preventDefault()
                onSubmit()
              }}
              placeholder={placeholder}
              aria-label={placeholder}
              className="form-field-input min-w-0 flex-1 bg-transparent text-[13px] text-ui-text outline-none placeholder:text-ui-faint"
              disabled={disabled || loading}
            />
            <button
              type="button"
              className="shrink-0 rounded-md bg-blue-50 px-2 py-1 text-xs font-medium text-blue-700 hover:bg-blue-100 dark:bg-ui-blue-surface dark:text-blue-200 dark:hover:bg-ui-blue-hover"
              onClick={() => onOpenChange(false)}
            >
              {zh('关闭', 'Close')}
            </button>
          </div>
          <div className="jav-picker-list max-h-[min(182px,35vh)]">{open && children()}</div>
        </div>
      </Popper>
    </div>
  )
}
