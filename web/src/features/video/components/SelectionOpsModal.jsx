import Tooltip from '@/shared/ui/Tooltip'
import { Button, IconButton } from '@mui/material'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline'
import PlaylistPlayRoundedIcon from '@mui/icons-material/PlaylistPlayRounded'
import RemoveCircleOutlineRoundedIcon from '@mui/icons-material/RemoveCircleOutlineRounded'
import AppModal from '@/shared/ui/AppModal'
import { zh } from '@/utils/i18n'

export default function SelectionOpsModal({
  open,
  onClose,
  selectedList,
  selectedCount,
  selectedJavCount = 0,
  onOpenScrape,
  onOpenTags,
  onOpenJavTags,
  onOpenRemoveTags,
  onRemoveSelected,
  onPlaySelected,
  onDeleteSelected,
  bulkPlaybackEnabled = true,
  playing = false,
  deleting = false,
}) {
  if (!open) return null

  const list = Array.isArray(selectedList) ? selectedList : []
  const count = Number.isFinite(selectedCount) ? selectedCount : 0
  const busy = playing || deleting

  return (
    <AppModal
      ariaLabel={zh('已选择文件', 'Selected Files')}
      className="px-4"
      closeDisabled={busy}
      contentClassName="w-full max-w-lg rounded-lg bg-white dark:bg-ui-surface p-4 shadow-xl"
      onClose={onClose}
    >
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-base font-semibold">{zh('已选择文件', 'Selected Files')}</h2>
        <button
          onClick={onClose}
          disabled={busy}
          className="rounded px-2 py-1 text-gray-500 hover:bg-gray-100 dark:text-ui-faint dark:hover:bg-ui-hover"
          aria-label={zh('关闭', 'Close')}
        >
          ✕
        </button>
      </div>
      <div className="max-h-[60vh] overflow-y-auto rounded border bg-gray-50 p-2 text-sm dark:bg-ui-canvas">
        {list.length === 0 ? (
          <div className="text-gray-500 dark:text-ui-faint">
            {zh('暂无选择', 'No files selected')}
          </div>
        ) : (
          <ul className="space-y-0.5">
            {list.map((item) => (
              <li
                key={item.id}
                className="flex min-w-0 items-center gap-2 rounded px-2 py-0.5 text-gray-800 dark:text-ui-text"
              >
                <span className="min-w-0 flex-1 truncate">{item.label}</span>
                <Tooltip title={zh('移除所选', 'Remove from selection')} arrow>
                  <span>
                    <IconButton
                      size="small"
                      color="error"
                      onClick={() => onRemoveSelected?.(item.id)}
                      disabled={busy}
                      aria-label={zh('移除所选', 'Remove from selection')}
                      className="!h-6 !w-6 !p-0"
                    >
                      <RemoveCircleOutlineRoundedIcon fontSize="inherit" />
                    </IconButton>
                  </span>
                </Tooltip>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="mt-4 flex flex-col gap-2">
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="outlined"
            size="small"
            onClick={onOpenTags}
            disabled={count === 0 || busy}
          >
            {zh('添加标签', 'Add Tags')}
          </Button>
          <Button
            variant="outlined"
            size="small"
            onClick={onOpenJavTags}
            disabled={selectedJavCount === 0 || busy}
          >
            {zh('添加 JAV 标签', 'Add JAV Tags')}
          </Button>
          <Button
            variant="outlined"
            color="error"
            size="small"
            onClick={onOpenRemoveTags}
            disabled={count === 0 || busy}
          >
            {zh('移除标签', 'Remove Tags')}
          </Button>
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="outlined"
            size="small"
            onClick={onOpenScrape}
            disabled={count === 0 || busy}
          >
            {zh('刮削设置', 'Scrape Settings')}
          </Button>
          <Button
            variant="contained"
            size="small"
            onClick={onPlaySelected}
            disabled={count === 0 || !bulkPlaybackEnabled || busy}
            startIcon={<PlaylistPlayRoundedIcon fontSize="inherit" />}
          >
            {playing ? zh('正在播放…', 'Playing...') : zh('播放全部', 'Play all')}
          </Button>
          <Button
            variant="contained"
            color="error"
            size="small"
            onClick={onDeleteSelected}
            disabled={count === 0 || busy}
            startIcon={<DeleteOutlineIcon fontSize="inherit" />}
          >
            {deleting ? zh('删除中…', 'Deleting...') : zh('删除所选视频', 'Delete Selected Videos')}
          </Button>
        </div>
      </div>
    </AppModal>
  )
}
