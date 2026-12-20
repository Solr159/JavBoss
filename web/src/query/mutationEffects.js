import { javQuery, seriesQuery } from '@/query/listQueries'
import { invalidateLibrary } from '@/query/libraryInvalidation'

const all = ['video', 'jav', 'idol', 'studio', 'series']
const catalog = ['jav', 'idol', 'studio', 'series']
// Each rule describes server-derived data which cannot be inferred by merging
// entity fields. Unmounted lists are invalidated by the list resource itself.
const effects = {
  autoSeries: { lists: ['series'], search: seriesQuery, options: true },
  autoTitle: { lists: ['jav'], search: javQuery },
  series: { lists: ['series', 'studio'], options: true },
  studio: { lists: ['studio'], options: true },
  idol: { lists: ['idol'], options: true },
  jav: { lists: ['jav'], options: true },
  metadata: { lists: all, details: ['studio', 'series', 'idol'], options: true },
  video: { lists: ['video'] },
  videoTags: { lists: ['video'], tags: ['video'] },
  javTags: { lists: ['jav'], tags: ['jav'], options: true },
  translateSeries: {
    background: true,
    lists: ['series', 'studio', 'jav'],
    details: ['series', 'studio', 'jav'],
    options: true,
  },
  translateTitle: { background: true, lists: ['jav'], details: ['jav'] },
  library: {
    lists: all,
    details: catalog,
    options: true,
    tags: ['video', 'jav'],
    favorites: catalog,
  },
}
export function createMutationEffects({ get, set, lists, details }) {
  return function reconcile(
    change,
    { remove = {}, ranges = {}, favoriteType, refreshCounts = false, silent = true } = {}
  ) {
    const rule = favoriteType
      ? { lists: [favoriteType], favorites: [favoriteType] }
      : effects[change]
    const state = get()
    if (rule.details) details.invalidate(rule.details)
    if (rule.options || rule.details)
      set({
        ...(rule.options ? { optionsRevision: state.optionsRevision + 1 } : {}),
        ...(rule.details
          ? {
              detailRevisions: Object.fromEntries(
                catalog.map((type) => [
                  type,
                  state.detailRevisions[type] + Number(rule.details.includes(type)),
                ])
              ),
            }
          : {}),
      })
    const tasks = (rule.search && !rule.search(state).search ? [] : rule.lists).map((name) =>
      rule.background
        ? lists[name].load({ force: true, reconcile: true, background: true, silent })
        : lists[name].reconcile(remove[name], { silent, range: ranges[name] })
    )
    if (rule.tags?.includes('video')) tasks.push(get().loadTags({ force: true }))
    if (rule.tags?.includes('jav')) tasks.push(get().loadJavTags({ force: true }))
    if (rule.favorites) {
      get().invalidateFavoriteRequests(favoriteType)
      for (const type of rule.favorites) {
        if (refreshCounts) get().invalidateJavFavoriteCounts(type)
        if (favoriteType || type === 'jav' || get().javTab === type)
          tasks.push(get().loadJavFavoriteGroups(type, { force: true }))
      }
    }
    return Promise.all(tasks)
  }
}

export function refreshLibrary(get) {
  invalidateLibrary()
  return get().reconcileMedia('library')
}
