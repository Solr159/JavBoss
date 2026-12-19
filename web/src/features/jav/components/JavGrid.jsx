import useJavPresentation from '@/features/jav/hooks/useJavPresentation'
import useJavPreviews from '@/features/jav/hooks/useJavPreviews'
import useJavTitleTranslation, {
  useJavSeriesTranslation,
} from '@/features/jav/hooks/useJavTitleTranslation'
import { useState, useMemo } from 'react'
import { zh } from '@/utils/i18n'
import JavCard from '@/features/jav/components/JavCard'
import { CoverPreviewModal } from '@/features/jav/components/CoverPreviewModal'
import { JavVideoManagerModal } from '@/features/jav/components/JavVideoManagerModal'

export default function JavGrid({
  items,
  selectedIds,
  selectionDisabled = false,
  columns = 0,
  openFileLabel,
  onManageVideoPlay,
  onManageVideoOpenFile,
  onManageVideoRevealFile,
  onManageVideoOpenTagPicker,
  onManageVideoOpenScreenshots,
  onManageVideoOpenScrapeSettings,
  onManageVideoRename,
  onManageVideoDelete,
  onManageVideoTagClick,
  ...cardActions
}) {
  const translation = useJavTitleTranslation(items)
  const seriesItems = useMemo(
    () => (items || []).flatMap((item) => (item.series ? [item.series] : [])),
    [items]
  )
  const seriesTranslation = useJavSeriesTranslation(seriesItems)
  const presentation = useJavPresentation()
  const previews = useJavPreviews()
  const [coverPreview, setCoverPreview] = useState(null)
  const [videoManagerItem, setVideoManagerItem] = useState(null)
  const activeVideoManagerItem = useMemo(() => {
    if (!videoManagerItem) return null
    const managerID = Number(videoManagerItem?.id)
    const managerCode = String(videoManagerItem?.code || '').trim()
    return (
      (items || []).find((item) => {
        if (Number.isFinite(managerID) && managerID > 0 && Number(item?.id) === managerID) {
          return true
        }
        return managerCode && String(item?.code || '').trim() === managerCode
      }) || videoManagerItem
    )
  }, [items, videoManagerItem])
  const hasItems = Array.isArray(items) && items.length > 0
  const columnCount = Number.isFinite(Number(columns)) ? Math.floor(Number(columns)) : 0
  const fixedColumnCount = columnCount > 0 ? Math.min(columnCount, 12) : 0
  const gridClassName = 'grid gap-4'
  const gridStyle = fixedColumnCount
    ? { gridTemplateColumns: `repeat(${fixedColumnCount}, minmax(0, 1fr))` }
    : {
        gridTemplateColumns: `repeat(auto-fill, minmax(min(100%, ${presentation.portrait ? '11rem' : '19rem'}), 1fr))`,
      }

  if (!hasItems) {
    return (
      <div className="mt-4 flex min-h-[200px] items-center justify-center rounded border border-dashed border-gray-200 text-gray-500 dark:border-ui-border dark:text-ui-faint">
        {zh('暂无 JAV 数据', 'No JAV data')}
      </div>
    )
  }

  return (
    <>
      {[translation, seriesTranslation].map(
        (status, index) =>
          status.error && (
            <div
              key={index}
              role="alert"
              className="mb-3 flex items-center gap-3 text-sm text-red-600 dark:text-red-300"
            >
              <span>{status.error}</span>
              <button type="button" className="shrink-0 underline" onClick={status.retry}>
                {zh('重试翻译', 'Retry translation')}
              </button>
            </div>
          )
      )}
      <div className={gridClassName} style={gridStyle}>
        {items.map((item) => (
          <JavCard
            key={item.id || item.code}
            {...cardActions}
            {...presentation}
            {...previews}
            item={item}
            checked={selectedIds?.has(Number(item.id)) || false}
            selectionDisabled={selectionDisabled}
            openFileLabel={openFileLabel}
            onOpenVideoManager={setVideoManagerItem}
            onOpenCoverPreview={setCoverPreview}
          />
        ))}
      </div>
      {coverPreview ? (
        <CoverPreviewModal preview={coverPreview} onClose={() => setCoverPreview(null)} />
      ) : null}
      <JavVideoManagerModal
        open={Boolean(videoManagerItem)}
        item={activeVideoManagerItem}
        openFileLabel={openFileLabel}
        onClose={() => setVideoManagerItem(null)}
        onPlay={onManageVideoPlay}
        onOpenFile={onManageVideoOpenFile}
        onRevealFile={onManageVideoRevealFile}
        onOpenTagPicker={onManageVideoOpenTagPicker}
        onOpenScreenshots={onManageVideoOpenScreenshots}
        onOpenScrapeSettings={onManageVideoOpenScrapeSettings}
        onRenameVideo={onManageVideoRename}
        onDeleteVideo={onManageVideoDelete}
        onTagClick={onManageVideoTagClick}
      />
    </>
  )
}
