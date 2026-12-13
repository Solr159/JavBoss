import { zh } from '@/utils/i18n'
import { getJavPreferredTitle } from '@/utils/jav'

export function formatPageTitle(...parts) {
  const content = parts.map((part) => String(part || '').trim()).filter(Boolean)
  return content.join(' - ')
}

export function buildLibraryPageTitle({
  isJavMode,
  javTab,
  filterItems = [],
  favoriteGroupName = '',
  javSearchTerm = '',
}) {
  const section = !isJavMode
    ? zh('视频', 'Videos')
    : {
        list: 'JAV',
        idol: zh('女优', 'Idols'),
        studio: zh('片商', 'Studios'),
        series: zh('系列', 'Series'),
      }[javTab] || 'JAV'
  const filters = filterItems
    .filter((item) => item.key !== 'favorite-group' || !favoriteGroupName)
    .map((item) => item.label)
    .filter(Boolean)
  // Catalog searches have no filter chips.
  if (isJavMode && ['idol', 'studio', 'series'].includes(javTab) && javSearchTerm.trim()) {
    filters.unshift(zh(`搜索: ${javSearchTerm.trim()}`, `Search: ${javSearchTerm.trim()}`))
  }
  const context = [isJavMode ? favoriteGroupName : '', ...filters].filter(Boolean).join(' · ')
  return formatPageTitle(context, section)
}

export function buildJavDetailPageTitle(item, translateTitle = false) {
  const code = String(item?.code || '').trim()
  const title = getJavPreferredTitle(item, translateTitle)
  return formatPageTitle(
    [...new Set([code, title].filter(Boolean))].join(' ') || zh('JAV 详情', 'JAV details')
  )
}
