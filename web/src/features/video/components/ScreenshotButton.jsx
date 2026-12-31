import { useEffect, useRef } from 'react'
import { zh } from '@/utils/i18n'

export default function ScreenshotButton({ onOpen, disabled, className, children }) {
  const timer = useRef()
  const cancel = () => window.clearTimeout(timer.current)
  useEffect(() => cancel, [])

  return (
    <button
      type="button"
      aria-label={zh('查看截图', 'View screenshots')}
      aria-haspopup="dialog"
      className={className}
      disabled={disabled}
      onPointerEnter={(event) => {
        if (disabled || event.pointerType !== 'mouse') return
        const button = event.currentTarget
        // Avoid loading screenshots when the pointer only crosses a card.
        timer.current = window.setTimeout(() => onOpen(button), 150)
      }}
      onPointerLeave={cancel}
      onPointerCancel={cancel}
      onClick={(event) => {
        event.stopPropagation()
        cancel()
        onOpen(null)
      }}
    >
      {children}
    </button>
  )
}
