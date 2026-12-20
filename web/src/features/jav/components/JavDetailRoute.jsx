import { preferChineseTitle } from '@/features/jav/titleTranslation'
import useJavFavoriteCount from '@/features/favorites/hooks/useJavFavoriteCount'
import { useEffect, useMemo } from 'react'
import { useMediaDetail } from '@/query/useMediaDetail'
import AppModal from '@/shared/ui/AppModal'
import JavDetail from '@/features/jav/components/JavDetail'
import useJavPreviews from '@/features/jav/hooks/useJavPreviews'
import useJavPresentation from '@/features/jav/hooks/useJavPresentation'
import { useStore } from '@/store'
import { zh } from '@/utils/i18n'
import useDocumentTitle from '@/shared/hooks/useDocumentTitle'
import { buildJavDetailPageTitle } from '@/navigation/pageTitle'

// Reuse the card's actions and editors while mounting details independently of the list.
export default function JavDetailRoute({
  itemId,
  initialItem,
  onLoaded,
  initialState,
  onStateChange,
  onClose,
  ...actions
}) {
  const { item, loading, error } = useMediaDetail('jav', itemId, initialItem)
  const deletedVideoIds = useStore((state) => state.javVideoDeletions[itemId])
  const favoriteCount = useJavFavoriteCount('jav', item)
  const detailItem = useMemo(
    () =>
      item
        ? {
            ...item,
            favorite_count: favoriteCount,
            videos: (item.videos || []).filter(
              (video) => !deletedVideoIds?.includes(Number(video.id))
            ),
          }
        : null,
    [item, favoriteCount, deletedVideoIds]
  )
  const presentation = useJavPresentation()
  const translateTitle = useStore((state) => preferChineseTitle(state.config))
  useDocumentTitle(buildJavDetailPageTitle(detailItem, translateTitle), { priority: 10 })
  const previews = useJavPreviews()
  useEffect(() => {
    if (detailItem && !loading) onLoaded(detailItem)
  }, [detailItem, loading, onLoaded])

  if (!item)
    return (
      <AppModal
        ariaLabel={zh('JAV 详情', 'JAV details')}
        onClose={onClose}
        zIndex={1300}
        contentClassName="w-full max-w-xl rounded-lg bg-white dark:bg-ui-surface p-6 shadow-xl"
      >
        <p role={error ? 'alert' : 'status'}>{error || zh('加载中…', 'Loading…')}</p>
        <button type="button" onClick={onClose} className="mt-4 rounded border px-3 py-1">
          {zh('关闭', 'Close')}
        </button>
      </AppModal>
    )
  return (
    <JavDetail
      {...actions}
      item={detailItem}
      {...presentation}
      {...previews}
      detailView={{
        onClose,
        scrollTop: initialState.scrollTop,
        onScrollChange: (scrollTop) => onStateChange({ scrollTop }),
      }}
    />
  )
}
