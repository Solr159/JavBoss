export function withDefaultTagCategory(categories) {
  const storedCategories = [...categories]
  const occupiedSortOrders = new Set(
    storedCategories
      .map((category) => Number(category?.sort_order))
      .filter((sortOrder) => Number.isInteger(sortOrder) && sortOrder >= 0)
  )
  let defaultSortOrder = 0
  while (occupiedSortOrders.has(defaultSortOrder)) defaultSortOrder += 1
  return [
    ...storedCategories,
    {
      id: 0,
      name: '默认分类',
      is_default: true,
      sort_order: defaultSortOrder,
    },
  ].sort((a, b) => {
    const orderA = Number(a?.sort_order) || 0
    const orderB = Number(b?.sort_order) || 0
    if (orderA !== orderB) return orderA - orderB
    return Number(a?.id) - Number(b?.id)
  })
}

export function groupTagsByCategory(tags, categories) {
  const groups = new Map()
  for (const tag of tags) {
    const category = String(tag?.category || '').trim()
    if (!groups.has(category)) groups.set(category, [])
    groups.get(category).push(tag)
  }
  const categoryOrder = new Map(
    categories.map((category, index) => [
      category?.is_default ? '' : String(category?.name || '').trim(),
      index,
    ])
  )
  return Array.from(groups.entries())
    .map(([category, groupTags]) => ({ category, tags: groupTags }))
    .sort((a, b) => {
      const orderA = categoryOrder.get(a.category) ?? categoryOrder.size
      const orderB = categoryOrder.get(b.category) ?? categoryOrder.size
      if (orderA !== orderB) return orderA - orderB
      return a.category.localeCompare(b.category)
    })
}

export const JAV_TAG_CATEGORY_ENGLISH_LABELS = {
  默认分类: 'Default',
  主题: 'Theme',
  角色: 'Role',
  服装: 'Clothing',
  体型: 'Body type',
  行为: 'Activity',
  玩法: 'Play',
  类别: 'Type',
  场景: 'Scene',
  其他: 'Other',
}
