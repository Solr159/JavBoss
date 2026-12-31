import { useEffect, useRef } from 'react'
import { IconButton, Popper } from '@mui/material'
import { useEventCallback } from '@mui/material/utils'
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline'
import CloseIcon from '@mui/icons-material/Close'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline'
import ImageOutlinedIcon from '@mui/icons-material/ImageOutlined'
import PlayArrowIcon from '@mui/icons-material/PlayArrow'
import AppModal from '@/shared/ui/AppModal'
import Tooltip from '@/shared/ui/Tooltip'
import { screenshotTime } from '@/features/video/screenshotTime'
import { getVideoDisplayName } from '@/utils/display'
import { zh } from '@/utils/i18n'

function HoverGallery({ anchor, onClose, children }) {
  const timer = useRef()
  const close = useEventCallback(onClose)
  const keepOpen = () => {
    window.clearTimeout(timer.current)
    timer.current = null
  }
  // Allow crossing the small gap between the trigger and the portaled gallery.
  const scheduleClose = useEventCallback(() => {
    if (!timer.current) timer.current = window.setTimeout(close, 150)
  })

  useEffect(() => {
    // Capture Escape inside the host dialog before MUI closes it. The full-size
    // preview is portaled outside this dialog and handles its own Escape.
    const hostDialog = anchor.closest('[role="dialog"]')
    const onKeyDown = (event) => {
      if (event.key !== 'Escape' || event.isComposing || event.keyCode === 229) return
      if (event.currentTarget === hostDialog) event.stopPropagation()
      close()
    }
    // Removing the full-size preview under the pointer doesn't fire mouseleave.
    // The trigger and the gallery (including its portals) cancel this on mouseover.
    document.addEventListener('mouseover', scheduleClose, true)
    anchor.addEventListener('mouseover', keepOpen)
    anchor.addEventListener('mouseleave', scheduleClose)
    hostDialog?.addEventListener('keydown', onKeyDown, true)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      keepOpen()
      document.removeEventListener('mouseover', scheduleClose, true)
      anchor.removeEventListener('mouseover', keepOpen)
      anchor.removeEventListener('mouseleave', scheduleClose)
      hostDialog?.removeEventListener('keydown', onKeyDown, true)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [anchor, close, scheduleClose])

  return (
    <Popper
      open
      anchorEl={anchor}
      placement={anchor.getBoundingClientRect().top > window.innerHeight / 2 ? 'top' : 'bottom'}
      className="z-[1400]"
      modifiers={[
        { name: 'offset', options: { offset: [0, 6] } },
        { name: 'preventOverflow', options: { padding: 10 } },
      ]}
      onMouseOver={keepOpen}
      onMouseLeave={scheduleClose}
      role="dialog"
      aria-label={zh('视频截图', 'Video Screenshots')}
    >
      <div className="flex max-h-[calc(50dvh-2rem)] w-[min(60rem,calc(100vw-1.5rem))] flex-col rounded-xl bg-white shadow-2xl ring-1 ring-black/10 dark:bg-ui-surface dark:ring-ui-border">
        {children}
      </div>
    </Popper>
  )
}

export function ScreenshotDialog({ anchor, title, onClose, actions, children }) {
  const content = (
    <>
      <div className="flex shrink-0 items-center justify-between gap-3 border-b px-4 py-2.5 dark:border-ui-border">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-gray-900 dark:text-ui-text">
            {zh('视频截图', 'Video Screenshots')}
          </h2>
          <div className="truncate text-[11px] text-gray-500 dark:text-ui-faint" title={title}>
            {title}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {actions}
          <IconButton onClick={onClose} aria-label={zh('关闭截图弹窗', 'Close screenshots modal')}>
            <CloseIcon sx={{ fontSize: 16 }} />
          </IconButton>
        </div>
      </div>
      <div className="min-h-0 overflow-y-auto p-3 sm:p-4">{children}</div>
    </>
  )
  if (anchor) {
    return (
      <HoverGallery anchor={anchor} onClose={onClose}>
        {content}
      </HoverGallery>
    )
  }
  return (
    <AppModal
      ariaLabel={zh('视频截图', 'Video Screenshots')}
      className="px-3 py-5 sm:px-4"
      contentClassName="flex max-h-full w-full max-w-6xl flex-col rounded-xl bg-white shadow-xl dark:bg-ui-surface"
      onClose={onClose}
    >
      {content}
    </AppModal>
  )
}

const actionClass =
  '!h-8 !w-8 !bg-white/90 !text-gray-900 shadow-sm hover:!bg-white disabled:!opacity-50 dark:!bg-ui-surface/90 dark:!text-ui-text'

export function ScreenshotGrid({
  items,
  video,
  onPreview,
  onPlayAtTime,
  onDelete,
  deletingItem,
  onSetCover,
  settingCoverName,
}) {
  return (
    <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6">
      {items.map((item) => {
        const source = item.video || video
        const videoName = getVideoDisplayName(source)
        const { label, second } = screenshotTime(item.name)
        const coverLabel = item.is_cover
          ? zh('当前封面', 'Current cover')
          : zh('设为封面', 'Set as cover')
        return (
          <div
            key={`${source.id}:${item.name || item.url}`}
            className="group overflow-hidden rounded-md border border-gray-200 bg-white text-left dark:border-ui-border dark:bg-ui-surface"
          >
            <div className="relative aspect-video overflow-hidden bg-gray-100 dark:bg-ui-muted">
              <button
                type="button"
                className="block h-full w-full focus-visible:outline-offset-[-2px]"
                onClick={() => onPreview(item)}
                aria-label={zh(
                  `放大查看 ${videoName} 的截图`,
                  `Enlarge screenshot for ${videoName}`
                )}
              >
                <img
                  src={item.url}
                  alt={item.name}
                  className="h-full w-full object-contain"
                  loading="lazy"
                />
              </button>
              {item.is_cover && (
                <span className="pointer-events-none absolute left-1 top-1 max-w-[calc(100%-2.25rem)] truncate rounded bg-emerald-600/90 px-1.5 py-0.5 text-[10px] font-medium text-white">
                  {coverLabel}
                </span>
              )}
              <Tooltip title={zh('删除截图', 'Delete screenshot')}>
                <IconButton
                  onClick={() => onDelete(item)}
                  disabled={Boolean(deletingItem)}
                  aria-label={zh('删除截图', 'Delete screenshot')}
                  className="!absolute !right-1 !top-1 !h-6 !w-6 !bg-white/90 !text-red-600 !opacity-0 hover:!bg-white disabled:!opacity-50 group-focus-within:!opacity-100 group-hover:!opacity-100 dark:!bg-ui-surface/90 dark:!text-red-300 [@media(hover:none)]:!opacity-100"
                >
                  <DeleteOutlineIcon sx={{ fontSize: 16 }} />
                </IconButton>
              </Tooltip>
              <div className="absolute left-1/2 top-1/2 flex -translate-x-1/2 -translate-y-1/2 items-center gap-2 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 [@media(hover:none)]:top-[62%] [@media(hover:none)]:opacity-100">
                <Tooltip title={zh('从此处播放', 'Play from here')}>
                  <span>
                    <IconButton
                      onClick={() => onPlayAtTime?.(source, second)}
                      disabled={second == null}
                      aria-label={zh('从此处播放', 'Play from here')}
                      className={actionClass}
                    >
                      <PlayArrowIcon fontSize="small" />
                    </IconButton>
                  </span>
                </Tooltip>
                {onSetCover && (
                  <Tooltip title={coverLabel}>
                    <span>
                      <IconButton
                        onClick={() => onSetCover(item)}
                        disabled={Boolean(settingCoverName) || item.is_cover}
                        aria-label={coverLabel}
                        className={actionClass}
                      >
                        {item.is_cover ? (
                          <CheckCircleOutlineIcon sx={{ fontSize: 16 }} />
                        ) : (
                          <ImageOutlinedIcon sx={{ fontSize: 16 }} />
                        )}
                      </IconButton>
                    </span>
                  </Tooltip>
                )}
              </div>
            </div>
            <div className="px-2 py-1 text-[10px] leading-4">
              {item.video && (
                <div
                  className="truncate font-medium text-gray-800 dark:text-ui-text"
                  title={videoName}
                >
                  {videoName}
                </div>
              )}
              <div className="truncate tabular-nums text-gray-500 dark:text-ui-faint">{label}</div>
            </div>
            {deletingItem === item && <div className="h-0.5 animate-pulse bg-blue-500" />}
          </div>
        )
      })}
    </div>
  )
}
