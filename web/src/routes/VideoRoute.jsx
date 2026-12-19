import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useCallback } from 'react'
import VideoView from '@/features/video/components/VideoView'

export default function VideoRoute({
  list,
  buildVideoUrl,
  handlePlayVideoPage,
  handlePlayAllVideos,
  videoBulkActionBusy,
  selectionPlaying,
  bulkPlaybackEnabled,
  handleOpenPlayer,
  containerMode,
  alternatePlayer,
  handleOpenAlternatePlayer,
  desktopIntegrationEnabled,
  handleRevealVideoFile,
  alternatePlayerLabel,
  openTagEditor,
  openVideoScreenshots,
  handleOpenScrapeSettings,
  handleRenameVideo,
  handleDeleteVideo,
  handleVideoTagClick,
  onWaterfallModeChange,
}) {
  const { page, lastPage, setPage } = list
  const { sortOrder, videoTempSort, setVideoTempSort, selectedVideoIds, toggleSelectVideo } =
    useStore(
      useShallow((state) => ({
        sortOrder: state.sortOrder,
        videoTempSort: state.videoTempSort,
        setVideoTempSort: state.setVideoTempSort,
        selectedVideoIds: state.selectedVideoIds,
        toggleSelectVideo: state.toggleSelectVideo,
      }))
    )
  const navigateVideoPage = useCallback(
    (targetPage) => {
      if (!targetPage || targetPage === page) return
      setPage(targetPage)
    },
    [page, setPage]
  )
  return (
    <VideoView
      list={list}
      videoTempSort={videoTempSort}
      videoGlobalSort={sortOrder}
      buildVideoUrl={buildVideoUrl}
      setPage={navigateVideoPage}
      setVideoTempSort={setVideoTempSort}
      goToLastPage={() => navigateVideoPage(lastPage)}
      selectedVideoIds={selectedVideoIds}
      toggleSelectVideo={toggleSelectVideo}
      onPlayPage={handlePlayVideoPage}
      onPlayAll={handlePlayAllVideos}
      bulkActionBusy={videoBulkActionBusy || selectionPlaying}
      bulkPlaybackEnabled={bulkPlaybackEnabled}
      openPlayer={handleOpenPlayer}
      openAlternatePlayer={containerMode || alternatePlayer ? handleOpenAlternatePlayer : null}
      revealFile={containerMode || desktopIntegrationEnabled ? handleRevealVideoFile : null}
      alternatePlayerLabel={alternatePlayerLabel}
      setTagPickerFor={openTagEditor}
      onOpenScreenshots={openVideoScreenshots}
      onOpenScrapeSettings={handleOpenScrapeSettings}
      onRenameVideo={handleRenameVideo}
      onDeleteVideo={handleDeleteVideo}
      onTagClick={handleVideoTagClick}
      onWaterfallModeChange={onWaterfallModeChange}
    />
  )
}
