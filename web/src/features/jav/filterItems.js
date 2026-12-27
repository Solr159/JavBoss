import { UNKNOWN_SERIES_ID } from '@/constants/jav'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import { configFlag } from '@/utils/config'
import { zh } from '@/utils/i18n'
import { getIdolDisplayName } from '@/utils/javIdol'

// The active chips and saved filter previews describe the same committed query.
export function javFilterItems(
  query,
  { config, idols, tagNames, studio, series, favoriteGroupName }
) {
  const items = []
  const add = (key, label, clear) => items.push({ key, label, clear })
  if (query.favoriteGroupId) {
    const name = favoriteGroupName || `#${query.favoriteGroupId}`
    add('favorite-group', zh(`收藏夹: ${name}`, `Favorite group: ${name}`), {
      javFavoriteGroupId: null,
    })
  }
  if (query.search) {
    add('jav-search', zh(`搜索: ${query.search}`, `Search: ${query.search}`), { javSearchTerm: '' })
  }
  for (const id of query.idolIds) {
    const name = idols[id]
      ? getIdolDisplayName(idols[id], configFlag(config?.jav_idol_prefer_chinese_name))
      : `#${id}`
    add(`jav-idol-${id}`, zh(`女优: ${name}`, `Idol: ${name}`), {
      javIdolIds: query.idolIds.filter((value) => value !== id),
    })
  }
  for (const id of query.tagIds) {
    const name = tagNames.get(id) || `#${id}`
    add(`jav-tag-${id}`, zh(`标签: ${name}`, `Tag: ${name}`), {
      javTags: query.tagIds.filter((value) => value !== id),
    })
  }
  if (query.studioId != null) {
    const name =
      studio?.name ||
      query.studioName ||
      (query.studioId === 0 ? zh('未知片商', 'Unknown studio') : `#${query.studioId}`)
    add('jav-studio', zh(`片商: ${name}`, `Studio: ${name}`), {
      javStudioId: null,
      javStudioName: '',
    })
  }
  if (query.seriesId != null) {
    const name =
      query.seriesId === UNKNOWN_SERIES_ID
        ? zh('未知系列', 'Unknown series')
        : query.seriesId === 0
          ? zh('无系列', 'No series')
          : getSeriesDisplayName(series, preferChineseSeries(config)) ||
            query.seriesName ||
            `#${query.seriesId}`
    add('jav-series', zh(`系列: ${name}`, `Series: ${name}`), {
      javSeriesId: null,
      javSeriesName: '',
    })
  }
  if (query.prefix) {
    add('jav-prefix', zh(`番号: ${query.prefix}`, `Code: ${query.prefix}`), { javPrefix: '' })
  }
  if (query.movieType) {
    const labels = {
      censored: zh('有码', 'Censored'),
      uncensored: zh('无码', 'Uncensored'),
      unknown: zh('未知', 'Unknown'),
    }
    add(
      'jav-movie-type',
      zh(`影片类型: ${labels[query.movieType]}`, `Movie type: ${labels[query.movieType]}`),
      { javMovieType: '' }
    )
  }
  if (query.actorCounts.length) {
    add(
      'jav-actor-counts',
      zh(
        `女优数量: ${query.actorCounts.map((count) => (count === 0 ? '无女优' : `${count} 人`)).join('、')}`,
        `Actress count: ${query.actorCounts.map((count) => (count === 0 ? 'No actresses' : count)).join(', ')}`
      ),
      { javActorCounts: [], javSoloOnly: false }
    )
  } else if (query.soloOnly) {
    add('jav-solo', zh('单体作品', 'Solo works'), { javSoloOnly: false })
  }
  const ratings = query.favoriteRatings
  if (ratings.length) {
    const contiguous =
      ratings.length > 1 && ratings.at(-1) - ratings[0] === (ratings.length - 1) * 0.5
    const label = contiguous ? `${ratings[0]}–${ratings.at(-1)}` : ratings.join(zh('、', ', '))
    add('jav-favorite-rating', zh(`喜爱度: ${label}`, `Favorite rating: ${label}`), {
      javFavoriteRatings: [],
    })
  }
  if (query.seed != null) {
    add('jav-random', zh('随机', 'Random'), { javRandomMode: false, javRandomSeed: null })
  }
  return items
}
