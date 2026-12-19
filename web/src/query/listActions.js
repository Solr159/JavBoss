export function activeListName({ viewMode, javTab }) {
  if (viewMode !== 'jav') return 'video'
  return javTab === 'list' || javTab === 'download' ? 'jav' : javTab
}

export const listActions = {
  video: (state) => ({
    load: state.loadVideos,
    onLoadMore: state.loadMoreVideos,
    setPage: state.setPage,
  }),
  jav: (state) => ({
    load: state.loadJavs,
    onLoadMore: state.loadMoreJavs,
    setPage: state.setJavPage,
  }),
  idol: (state) => ({
    load: state.loadJavIdols,
    onLoadMore: state.loadMoreJavIdols,
    setPage: state.setIdolPage,
  }),
  studio: (state) => ({
    load: state.loadJavStudios,
    onLoadMore: state.loadMoreJavStudios,
    setPage: state.setStudioPage,
  }),
  series: (state) => ({
    load: state.loadJavSeries,
    onLoadMore: state.loadMoreJavSeries,
    setPage: state.setSeriesPage,
  }),
}
