import useJavPresentation from '@/features/jav/hooks/useJavPresentation'
import useJavPreviews from '@/features/jav/hooks/useJavPreviews'
import useJavTitleTranslation, {
  useJavSeriesTranslation,
} from '@/features/jav/hooks/useJavTitleTranslation'
import { useState, useMemo } from 'react'
import { useEventCallback } from '@mui/material/utils'
import { zh } from '@/utils/i18n'
import JavCard from '@/features/jav/components/JavCard'
import { CoverPreviewModal } from '@/features/jav/components/CoverPreviewModal'
import { JavVideoManagerModal } from '@/features/jav/components/JavVideoManagerModal'

// Grid events need the latest route and selection without invalidating unchanged cards.
// An absent action also controls whether its button is shown.
function useCardAction(handler) {
  const callback = useEventCallback(handler)
  return handler && callback
}

export default function JavGrid({
  items,
  selectedIds,
  onToggleSelect,
  selectionDisabled = false,
  columns = 0,
  titleMaxRows = 2,
  idolTagMaxRows = 2,
  tagMaxRows = 2,
  buildJavUrl,
  onPlay,
  onIdolClick,
  onOpenFavorites,
  onOpenJavFavorites,
  onOpenStudioFavorites,
  onOpenSeriesFavorites,
  onPrefixClick,
  onStudioClick,
  onSeriesClick,
  onTagClick,
  onOpenFile,
  openFileLabel,
  onOpenScreenshots,
  onManageVideoPlay,
  onManageVideoOpenFile,
  onManageVideoRevealFile,
  onManageVideoOpenTagPicker,
  onManageVideoOpenScreenshots,
  onManageVideoOpenScrapeSettings,
  onManageVideoRename,
  onManageVideoDelete,
  onManageVideoTagClick,
}) {
  const translation = useJavTitleTranslation(items)
  const seriesItems = useMemo(
    () => (items || []).flatMap((item) => (item.series ? [item.series] : [])),
    [items]
  )
  const seriesTranslation = useJavSeriesTranslation(seriesItems)
  const {
    portrait,
    highSaturationTags,
    preferChineseName,
    hideStudio,
    hideSeries,
    hideIdols,
    hideTags,
    showFullFavoriteRating,
    displayItems,
  } = useJavPresentation(items)
  const {
    loadIdolPreview,
    loadStudioPreview,
    loadSeriesPreview,
    handleIdolPreviewUpdated,
    handleSeriesPreviewUpdated,
  } = useJavPreviews()
  const cardActions = {
    onToggleSelect: useCardAction(onToggleSelect),
    onPlay: useCardAction(onPlay),
    onIdolClick: useCardAction(onIdolClick),
    onOpenFavorites: useCardAction(onOpenFavorites),
    onOpenJavFavorites: useCardAction(onOpenJavFavorites),
    onOpenStudioFavorites: useCardAction(onOpenStudioFavorites),
    onOpenSeriesFavorites: useCardAction(onOpenSeriesFavorites),
    onPrefixClick: useCardAction(onPrefixClick),
    onStudioClick: useCardAction(onStudioClick),
    onSeriesClick: useCardAction(onSeriesClick),
    onTagClick: useCardAction(onTagClick),
    onOpenFile: useCardAction(onOpenFile),
    onOpenScreenshots: useCardAction(onOpenScreenshots),
    loadIdolPreview: useCardAction(loadIdolPreview),
    loadStudioPreview: useCardAction(loadStudioPreview),
    loadSeriesPreview: useCardAction(loadSeriesPreview),
    onIdolPreviewUpdated: useCardAction(handleIdolPreviewUpdated),
    onSeriesPreviewUpdated: useCardAction(handleSeriesPreviewUpdated),
  }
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
  const hasItems = Array.isArray(displayItems) && displayItems.length > 0
  const columnCount = Number.isFinite(Number(columns)) ? Math.floor(Number(columns)) : 0
  const fixedColumnCount = columnCount > 0 ? Math.min(columnCount, 12) : 0
  const gridClassName = 'grid gap-4'
  const gridStyle = fixedColumnCount
    ? { gridTemplateColumns: `repeat(${fixedColumnCount}, minmax(0, 1fr))` }
    : {
        gridTemplateColumns: `repeat(auto-fill, minmax(min(100%, ${portrait ? '11rem' : '19rem'}), 1fr))`,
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
        {displayItems.map((item) => (
          <JavCard
            key={item.id || item.code}
            {...cardActions}
            portrait={portrait}
            highSaturationTags={highSaturationTags}
            item={item}
            checked={selectedIds?.has(Number(item.id)) || false}
            selectionDisabled={selectionDisabled}
            buildJavUrl={buildJavUrl}
            openFileLabel={openFileLabel}
            onOpenVideoManager={setVideoManagerItem}
            onOpenCoverPreview={setCoverPreview}
            preferChineseName={preferChineseName}
            titleMaxRows={titleMaxRows}
            idolTagMaxRows={idolTagMaxRows}
            tagMaxRows={tagMaxRows}
            hideStudio={hideStudio}
            hideSeries={hideSeries}
            hideIdols={hideIdols}
            hideTags={hideTags}
            showFullFavoriteRating={showFullFavoriteRating}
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
