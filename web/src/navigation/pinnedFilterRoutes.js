import { mergePinnedFilterValues } from '@/state/pinnedFilters'
import { reconcileTagFilterRoute } from '@/features/tags/tagFilterMutations'

export const RESET_JAV_FILTERS_PARAM = 'reset_filters'

const javFields = {
  javSearchTerm: 'search',
  javIdolIds: 'idolIds',
  javTags: 'tagIds',
  javStudioId: 'studioId',
  javStudioName: 'studioName',
  javSeriesId: 'seriesId',
  javSeriesName: 'seriesName',
  javPrefix: 'prefix',
  javSoloOnly: 'soloOnly',
  javActorCounts: 'actorCounts',
  javMovieType: 'movieType',
  javFavoriteRatingEnabled: 'favoriteRatingEnabled',
  javFavoriteRatingMin: 'favoriteRatingMin',
  javFavoriteRatingMax: 'favoriteRatingMax',
  javRandomMode: 'random',
  javRandomSeed: 'seed',
}

export function applyPinnedFilterRoute(route, state) {
  route = reconcileTagFilterRoute(route, state.tagFilterMutations || [])
  const scope = route.view === 'jav' ? `jav-${route.jav.tab}` : 'video'
  const pins = state.pinnedFilters?.[scope]
  if (!pins || !Object.keys(pins).length) return route
  const key = route.view === 'jav' ? 'jav' : 'video'
  let query = mergePinnedFilterValues(
    route[key],
    pins,
    key === 'jav' ? javFields : { searchTerm: 'search', randomMode: 'random', randomSeed: 'seed' }
  )
  if (key === 'video') {
    const tagsByName = new Map((state.tags || []).map((tag) => [tag.name, tag.id]))
    const tagIds = Object.values(pins).flatMap((pin) =>
      (pin.selectedTags || []).map((name) => tagsByName.get(name)).filter(Boolean)
    )
    query.tagIds = [...new Set([...query.tagIds, ...tagIds])]
  }
  if (JSON.stringify(query) === JSON.stringify(route[key])) return route
  // A restored page number belongs to the old query, not the pinned intersection.
  query = { ...query, page: 1 }
  return { ...route, [key]: query }
}
