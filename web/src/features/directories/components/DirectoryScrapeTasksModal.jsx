import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import { IconButton } from '@mui/material'
import ScrapeTasks from '@/features/jav/components/ScrapeTasks'
import AppModal from '@/shared/ui/AppModal'
import { useStore } from '@/store'
import { displayHostPath, hostPathsEnabled } from '@/utils/hostPath'
import { zh } from '@/utils/i18n'

export default function DirectoryScrapeTasksModal({ directory, onClose }) {
  const useHostPaths = useStore((state) => hostPathsEnabled(state.config))
  const path = displayHostPath(directory.path, useHostPaths)
  return (
    <AppModal
      ariaLabelledby="directory-scrapes-title"
      className="p-2 sm:p-5"
      contentClassName="flex h-[90dvh] max-h-[960px] w-full max-w-5xl flex-col gap-3 overflow-hidden rounded-2xl bg-white p-3 shadow-xl sm:p-5 dark:bg-ui-surface"
      onClose={onClose}
      zIndex={1400}
    >
      <header className="flex shrink-0 items-center gap-3">
        <div className="min-w-0 flex-1">
          <h3 id="directory-scrapes-title" className="font-semibold dark:text-ui-text">
            {zh('刮削任务', 'Scrape tasks')}
          </h3>
          <p className="truncate text-xs text-zinc-500 dark:text-ui-secondary" title={path}>
            {path}
          </p>
        </div>
        <IconButton aria-label={zh('关闭', 'Close')} onClick={onClose} size="small">
          <CloseRoundedIcon fontSize="small" />
        </IconButton>
      </header>
      <ScrapeTasks directoryId={directory.id} directoryMissing={directory.missing} />
    </AppModal>
  )
}
