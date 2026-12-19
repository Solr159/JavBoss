import { useCallback } from 'react'
import { useEventCallback } from '@mui/material/utils'
import { useShallow } from 'zustand/react/shallow'
import { useStore } from '@/store'
import { configFlag } from '@/utils/config'
import { resolveJavSort, IDOL_FAVORITE_ORDER_SORT } from '@/constants/jav'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import JavIdolView from '@/features/jav/components/JavIdolView'
import JavSeriesView from '@/features/jav/components/JavSeriesView'
import JavStudioView from '@/features/jav/components/JavStudioView'
import JavView from '@/features/jav/components/JavView'

function JavCatalog({
  tab,
  list,
  buildJavUrl,
  handleSelectIdol,
  javCardActions,
  onWaterfallModeChange,
}) {
  const { page, lastPage, hasPrev, hasNext, setPage, load } = list
  const {
    onStudioClick,
    onSeriesClick,
    onPrefixClick,
    onOpenFavorites,
    onOpenSeriesFavorites,
    onOpenStudioFavorites,
  } = javCardActions
  const onSelectIdol = useEventCallback((item) => handleSelectIdol(item, { reset: true }))
  const onSelectStudio = useEventCallback((item) => onStudioClick(item, { reset: true }))
  const onSelectSeries = useEventCallback((item) => onSeriesClick(item, { reset: true }))
  const onSelectPrefix = useEventCallback((item) => onPrefixClick(item, { reset: true }))
  const translateSeries = useStore((state) => preferChineseSeries(state.config))
  const buildWorkUrl = useCallback(
    (filters) =>
      buildJavUrl({
        page: 1,
        search: '',
        tab: 'list',
        reset: true,
        idolIds: [],
        tagIds: [],
        prefix: '',
        favoriteRatingEnabled: false,
        tempSort: '',
        ...filters,
      }),
    [buildJavUrl]
  )
  const buildSeriesUrl = useCallback(
    (series) =>
      buildWorkUrl({
        studioId: null,
        seriesId: series.id,
        seriesName: getSeriesDisplayName(series, translateSeries),
      }),
    [buildWorkUrl, translateSeries]
  )
  const shared = {
    ...list,
    buildPageUrl: ({ page }) => buildJavUrl({ page, tab }),
    onFirst: () => setPage(1),
    onPrev: () => hasPrev && setPage(page - 1),
    onGoToPage: setPage,
    onNext: () => hasNext && setPage(page + 1),
    onLast: () => setPage(lastPage),
    onWaterfallModeChange,
  }
  const onMerged = () => {
    load({ force: true })
    const state = useStore.getState()
    if (tab === 'studio') state.loadJavSeries({ force: true })
    state.loadJavFavoriteGroups(tab, { force: true })
  }
  if (tab === 'idol') {
    return (
      <IdolList
        {...shared}
        onSelectIdol={onSelectIdol}
        onOpenFavorites={onOpenFavorites}
        buildIdolUrl={(idol) => buildWorkUrl({ idolIds: [idol.id] })}
        onMerged={onMerged}
      />
    )
  }
  if (tab === 'studio') {
    return (
      <JavStudioView
        {...shared}
        onSelectStudio={onSelectStudio}
        onSelectSeries={onSelectSeries}
        onSelectPrefix={onSelectPrefix}
        onOpenFavorites={onOpenStudioFavorites}
        onOpenSeriesFavorites={onOpenSeriesFavorites}
        onMerged={onMerged}
        buildStudioUrl={(studio) => buildWorkUrl({ studioId: studio.id, studioName: studio.name })}
        buildSeriesUrl={buildSeriesUrl}
      />
    )
  }
  return (
    <JavSeriesView
      {...shared}
      onSelectSeries={onSelectSeries}
      onSelectStudio={onSelectStudio}
      onOpenFavorites={onOpenSeriesFavorites}
      buildSeriesUrl={buildSeriesUrl}
    />
  )
}

function IdolList(props) {
  const options = useStore(
    useShallow((state) => ({
      idolTempSort: state.idolTempSort,
      idolGlobalSort: state.idolFavoriteGroupId ? IDOL_FAVORITE_ORDER_SORT : state.idolSort,
      setIdolTempSort: state.setIdolTempSort,
      preferChineseName: configFlag(state.config?.jav_idol_prefer_chinese_name),
    }))
  )
  return <JavIdolView {...props} {...options} />
}

function JavWorks({
  list,
  buildJavUrl,
  javSelection,
  bulkPlaybackEnabled,
  javCardActions,
  onWaterfallModeChange,
}) {
  const options = useStore(
    useShallow((state) => {
      const { sort, source } = resolveJavSort(state)
      return {
        javResolvedSort: sort,
        javSortSource: source,
        setJavTempSort: state.setJavTempSort,
        javGridColumns: state.javGridColumns,
        javTitleMaxRows: state.javTitleMaxRows,
        javIdolTagMaxRows: state.javIdolTagMaxRows,
        javTagMaxRows: state.javTagMaxRows,
      }
    })
  )
  return (
    <JavView
      {...options}
      list={list}
      buildJavUrl={buildJavUrl}
      selection={javSelection}
      bulkPlaybackEnabled={bulkPlaybackEnabled}
      cardActions={javCardActions}
      onWaterfallModeChange={onWaterfallModeChange}
    />
  )
}

export default function JavRoute(props) {
  const tab = useStore((state) => state.javTab)
  if (tab === 'download') return null
  return tab === 'list' ? <JavWorks {...props} /> : <JavCatalog tab={tab} {...props} />
}
