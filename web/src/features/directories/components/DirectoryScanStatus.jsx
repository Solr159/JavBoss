import { useState } from 'react'
import FolderOutlined from '@mui/icons-material/FolderOutlined'
import ExpandMoreRounded from '@mui/icons-material/ExpandMoreRounded'
import DirectoryScrapeTasksModal from '@/features/directories/components/DirectoryScrapeTasksModal'
import scanSpinner from '@/features/directories/components/scanSpinner.svg'
import { useStore } from '@/store'
import { displayHostPath, hostPathsEnabled } from '@/utils/hostPath'
import { zh } from '@/utils/i18n'
import {
  directoryWorkStatus,
  formatScanElapsedTime,
  isDirectoryScanning,
} from '@/features/directories/scanStatus'

export default function DirectoryScanStatus({ onManage }) {
  const [scrapeDirectory, setScrapeDirectory] = useState(null)
  const directories = useStore((state) => state.directories)
  const active = directories.filter(isDirectoryScanning)
  return (
    <>
      {active.length > 0 && (
        <ScanPanel directories={active} onManage={onManage} onTasks={setScrapeDirectory} />
      )}
      {scrapeDirectory && (
        <DirectoryScrapeTasksModal
          directory={scrapeDirectory}
          onClose={() => setScrapeDirectory(null)}
        />
      )}
    </>
  )
}

function ScanPanel({ directories, onManage, onTasks }) {
  const [expanded, setExpanded] = useState(true)
  const useHostPaths = useStore((state) => hostPathsEnabled(state.config))
  const stopping = directories.every((dir) => directoryWorkStatus(dir) === 'stopping')
  const title = stopping ? zh('正在停止扫描', 'Stopping scan') : zh('目录扫描及刮削中', 'Scanning')
  return (
    <section
      aria-label={zh('目录扫描进度', 'Directory scan progress')}
      className={`fixed bottom-[calc(2rem+2px+env(safe-area-inset-bottom))] right-4 z-50 max-w-[calc(100vw-2rem)] overflow-hidden border border-slate-200/90 bg-white text-slate-800 shadow-[0_6px_24px_-6px_rgba(15,23,42,0.2),0_2px_6px_rgba(15,23,42,0.05)] dark:border-ui-border dark:bg-ui-surface dark:text-ui-text dark:shadow-black/40 ${expanded ? 'w-[264px] rounded-[10px]' : 'rounded-full'}`}
    >
      <div className="flex items-center bg-gradient-to-r from-blue-50 to-white dark:from-ui-blue-surface dark:to-ui-surface">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className="flex flex-1 items-center gap-1.5 px-3 py-2 text-[11px] font-medium leading-4 transition-colors hover:text-ui-primary-hover focus-visible:outline-offset-[-3px] dark:hover:text-blue-300"
        >
          {/* Keep the rotation inside the SVG image so it doesn't animate the page's styles. */}
          <span
            aria-hidden
            className={`h-3 w-3 shrink-0 rounded-full [contain:paint] motion-safe:transform-gpu motion-safe:[mask-image:var(--scan-spinner)] motion-reduce:scale-75 ${stopping ? 'bg-amber-500' : 'bg-ui-primary'}`}
            style={{ '--scan-spinner': `url("${scanSpinner}")` }}
          />
          {title}
          {directories.length > 1 && (
            <span className="rounded-full bg-blue-100/80 px-1.5 text-[10px] leading-4 text-ui-primary-hover dark:bg-ui-blue-surface dark:text-blue-300">
              {directories.length}
            </span>
          )}
          <ExpandMoreRounded
            sx={{ fontSize: 16 }}
            className={`text-slate-500 dark:text-ui-secondary ${expanded ? '' : 'rotate-180'}`}
          />
        </button>
        {expanded && (
          <button
            type="button"
            onClick={onManage}
            className="mr-1.5 shrink-0 rounded-md px-1.5 py-1 text-[11px] font-medium text-ui-primary-hover transition-colors hover:bg-blue-100/60 dark:text-blue-300 dark:hover:bg-ui-blue-hover"
          >
            {zh('目录管理', 'Manage folders')}
          </button>
        )}
      </div>
      {expanded && (
        <ul className="max-h-[40vh] overflow-y-auto overscroll-contain text-[11px] leading-4">
          {directories.map((dir) => {
            const path = displayHostPath(dir.path, useHostPaths)
            return (
              <li
                key={dir.id}
                className="space-y-2 border-t border-slate-100 px-3 py-2.5 dark:border-ui-border"
              >
                <div className="flex items-center gap-1.5">
                  <FolderOutlined
                    sx={{ fontSize: 14 }}
                    className="shrink-0 text-slate-400 dark:text-ui-secondary"
                  />
                  <span className="truncate font-medium" title={path}>
                    {path}
                  </span>
                  {!stopping && directoryWorkStatus(dir) === 'stopping' && (
                    <span className="shrink-0 text-amber-600">{zh('停止中', 'Stopping')}</span>
                  )}
                  <span className="ml-auto shrink-0 text-[11px] tabular-nums text-slate-500 dark:text-ui-secondary">
                    {formatScanElapsedTime(dir.scan_elapsed_ms)}
                  </span>
                </div>
                <div className="flex items-center gap-2">
                  <dl className="grid flex-1 grid-cols-[auto_auto_auto] justify-between gap-1 text-[10px] leading-[14px]">
                    {[
                      [zh('已扫描文件', 'Scanned'), dir.scanned_file_count],
                      [zh('已入库视频', 'In library'), dir.scanned_video_count],
                      [zh('已刮削视频', 'Scraped'), dir.scraped_video_count],
                    ].map(([label, count]) => (
                      <div key={label}>
                        <dt className="text-slate-500 dark:text-ui-secondary">{label}</dt>
                        <dd className="mt-1 text-[11px] font-medium tabular-nums">
                          {Number(count) || 0}
                        </dd>
                      </div>
                    ))}
                  </dl>
                  <button
                    type="button"
                    onClick={() => onTasks(dir)}
                    className="shrink-0 rounded bg-blue-50 px-1 py-0.5 text-[10px] font-normal text-ui-primary-hover transition-colors hover:bg-blue-100 dark:bg-ui-blue-surface dark:text-blue-300 dark:hover:bg-ui-blue-hover"
                  >
                    {zh('刮削任务', 'Scrape tasks')}
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
