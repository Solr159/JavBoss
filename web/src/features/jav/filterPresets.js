import { javFilterItems } from '@/features/jav/filterItems'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import { defaultJavListQuery } from '@/navigation/queryState'
import { configFlag } from '@/utils/config'
import { zh } from '@/utils/i18n'
import { getJavTagDisplayName } from '@/utils/javTag'

const sortedSet = (values) => [...new Set(values)].sort((left, right) => left - right)

export function snapshotJavFilters(query) {
  const ratings = []
  if (query.favoriteRatingEnabled) {
    for (let rating = query.favoriteRatingMin; rating <= query.favoriteRatingMax; rating += 0.5) {
      ratings.push(rating)
    }
  }
  return {
    search: query.search,
    idol_ids: sortedSet(query.idolIds),
    tag_ids: sortedSet(query.tagIds),
    studio_id: query.studioId,
    series_id: query.seriesId,
    prefix: query.prefix,
    actor_counts: sortedSet(
      query.actorCounts.length ? query.actorCounts : query.soloOnly ? [1] : []
    ),
    movie_type: query.movieType,
    favorite_group_id: query.favoriteGroupId,
    favorite_ratings: ratings,
  }
}

// Never turn a future disjoint set into a broader range on an older client.
function supportsRatings(ratings) {
  return ratings.every(
    (rating, index) =>
      Number.isInteger(rating * 2) &&
      rating >= 0.5 &&
      rating <= 5 &&
      (index === 0 || rating === ratings[index - 1] + 0.5)
  )
}

export function resolveJavPresets(list, config, current) {
  const tagNames = new Map(
    Object.values(list.tags).map((tag) => [
      tag.id,
      getJavTagDisplayName(tag, configFlag(config?.jav_tag_show_simplified)),
    ])
  )
  const currentKey = JSON.stringify(current)
  return list.items.map(({ id, name, filters }) => {
    const missing = []
    function available(records, value, label) {
      if (value == null || value <= 0 || records[value]) return value
      missing.push(`${label} #${value}`)
      return null
    }
    const studioId = available(list.studios, filters.studio_id, zh('片商', 'Studio'))
    const seriesId = available(list.series, filters.series_id, zh('系列', 'Series'))
    const favoriteGroupId = available(
      list.groups,
      filters.favorite_group_id,
      zh('收藏夹', 'Favorite group')
    )
    const ratings = filters.favorite_ratings
    const query = {
      ...defaultJavListQuery,
      search: filters.search,
      idolIds: filters.idol_ids.filter((value) => available(list.idols, value, zh('女优', 'Idol'))),
      tagIds: filters.tag_ids.filter((value) => available(list.tags, value, zh('标签', 'Tag'))),
      studioId,
      studioName: list.studios[studioId]?.name || '',
      seriesId,
      seriesName: getSeriesDisplayName(list.series[seriesId], preferChineseSeries(config)),
      prefix: filters.prefix,
      movieType: filters.movie_type,
      actorCounts: filters.actor_counts,
      favoriteGroupId,
      favoriteRatingEnabled: ratings.length > 0,
      favoriteRatingMin: ratings[0] ?? 0.5,
      favoriteRatingMax: ratings.at(-1) ?? 5,
    }
    const labels = javFilterItems(query, {
      config,
      tagNames,
      idols: list.idols,
      favoriteGroupName: list.groups[favoriteGroupId]?.name,
    }).map((item) => item.label)
    const supported = supportsRatings(ratings)
    const summary = supported ? labels.join(' · ') : ''
    const active =
      supported && !missing.length && JSON.stringify(snapshotJavFilters(query)) === currentKey
    return {
      id,
      name,
      displayName: name || summary || zh(`未命名筛选 #${id}`, `Unnamed filter #${id}`),
      summary: name ? summary : '',
      missing,
      active,
      labels,
      query: supported && labels.length ? query : null,
      supported,
    }
  })
}
