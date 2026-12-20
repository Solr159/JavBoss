import { favoriteGroupFilters, reconcileFavoriteGroupPins } from '@/features/favorites/filterState'
import {
  fetchJavFavoriteSelection,
  fetchJavFavoriteGroups,
  deleteJavFavoriteGroup,
  createJavFavoriteGroup,
  renameJavFavoriteGroup,
  reorderJavFavoriteGroups,
  reorderJavFavoriteGroupItems,
  removeJavFavoriteGroupItems,
  replaceJavFavoriteGroups,
  addJavsToFavoriteGroups,
} from '@/features/favorites/api'
import { getErrorMessage } from '@/utils/errors'

export function createFavoriteSlice({ set, get }) {
  const lastFavoriteGroupFetchKeys = {}
  const requests = {}
  const pendingCounts = new Map()
  const reconcile = (type, refreshCounts = false) =>
    get().reconcileMedia('favorites', { favoriteType: type, refreshCounts })
  return {
    deletedFavoriteGroups: {},
    createFavoriteGroup: async (type, name) => {
      const group = await createJavFavoriteGroup(type, name)
      get().invalidateFavoriteRequests(type)
      set((state) => {
        const current = Array.isArray(state.favoriteGroupsByType?.[type])
          ? state.favoriteGroupsByType[type]
          : []
        const exists = current.some((item) => Number(item?.id) === Number(group?.id))
        const next = exists ? current : [...current, { ...group, count: group?.count || 0 }]
        if (exists) return state
        next.sort((a, b) => {
          const orderA = Number(a?.sort_order) || 0
          const orderB = Number(b?.sort_order) || 0
          if (orderA !== orderB) return orderA - orderB
          return String(a?.name || '').localeCompare(String(b?.name || ''))
        })
        return {
          favoriteGroupsByType: {
            ...(state.favoriteGroupsByType || {}),
            [type]: next,
          },
        }
      })
      return group
    },
    renameFavoriteGroup: async (type, groupId, name) => {
      await renameJavFavoriteGroup(type, groupId, name)
      set((state) => ({
        favoriteGroupsByType: {
          ...(state.favoriteGroupsByType || {}),
          [type]: (state.favoriteGroupsByType?.[type] || []).map((group) =>
            Number(group.id) === Number(groupId) ? { ...group, name } : group
          ),
        },
      }))
      await get().loadJavFavoriteGroups(type, { force: true })
    },
    reorderFavoriteGroups: async (type, groupIds) => {
      await reorderJavFavoriteGroups(type, groupIds)
      await get().loadJavFavoriteGroups(type, { force: true })
    },
    saveFavoriteGroups: async (type, id, groupIds) => {
      await replaceJavFavoriteGroups(type, id, groupIds)
      get().patchJavFavoriteCount(type, id, groupIds, get()[type + 'FavoriteGroupId'])
      await reconcile(type)
    },
    addJavFavorites: async (ids, groupIds) => {
      const result = await addJavsToFavoriteGroups(ids, groupIds)
      const counts = Object.fromEntries(
        (result.items || []).map((item) => [item.id, item.favorite_count])
      )
      set((state) => ({
        favoriteCountsByType: {
          ...state.favoriteCountsByType,
          jav: { ...state.favoriteCountsByType.jav, ...counts },
        },
        javItems: state.javItems.map((item) =>
          Object.hasOwn(counts, item.id) ? { ...item, favorite_count: counts[item.id] } : item
        ),
      }))
      await reconcile('jav')
    },
    reorderFavoriteItems: async (type, id, items) => {
      await reorderJavFavoriteGroupItems(type, id, items)
      await reconcile(type)
    },
    removeFavoriteItems: async (type, id, items) => {
      await removeJavFavoriteGroupItems(type, id, items)
      await reconcile(type, true)
    },
    deleteFavoriteGroup: async (type, groupId) => {
      const entry = Object.values(favoriteGroupFilters).find((filter) => filter.type === type)
      const id = Number(groupId)
      if (!entry || !Number.isSafeInteger(id) || id <= 0) return
      await deleteJavFavoriteGroup(type, id)
      set(
        (state) => {
          const deletedFavoriteGroups = {
            ...state.deletedFavoriteGroups,
            [type]: [...new Set([...(state.deletedFavoriteGroups[type] || []), id])],
          }
          return {
            deletedFavoriteGroups,
            pinnedFilters: reconcileFavoriteGroupPins(state.pinnedFilters, deletedFavoriteGroups),
            ...(state[entry.field] === id ? { [entry.field]: null, [entry.page]: 1 } : {}),
            favoriteGroupsByType: {
              ...state.favoriteGroupsByType,
              [type]: state.favoriteGroupsByType[type].filter((group) => Number(group.id) !== id),
            },
          }
        },
        false,
        { history: 'replace' }
      )
      await reconcile(type, true)
    },
    javFavoriteRatingEnabled: false,
    javFavoriteRatingMin: 0.5,
    javFavoriteRatingMax: 5,
    javFavoriteGroupId: null,
    idolFavoriteGroupId: null,
    favoriteGroupsByType: {
      jav: [],
      idol: [],
      studio: [],
      series: [],
    },
    favoriteGroupsLoadingByType: {},
    favoriteGroupsErrorByType: {},
    studioFavoriteGroupId: null,
    seriesFavoriteGroupId: null,
    patchJavFavoriteCount: (type, entityID, groupIds, activeGroupId) => {
      const id = Number(entityID)
      if (!Number.isFinite(id) || id <= 0) return

      const nextGroupIds = Array.from(
        new Set((groupIds || []).map((value) => Number(value)).filter((value) => value > 0))
      )
      const nextGroupSet = new Set(nextGroupIds)
      const activeGroupID = Number(activeGroupId)
      const removeFromCurrentList =
        Number.isFinite(activeGroupID) && activeGroupID > 0
          ? !nextGroupSet.has(activeGroupID)
          : false
      const listKey =
        type === 'jav'
          ? 'javItems'
          : type === 'studio'
            ? 'studioItems'
            : type === 'series'
              ? 'seriesItems'
              : 'idolItems'
      const totalKey =
        type === 'jav'
          ? 'javTotal'
          : type === 'studio'
            ? 'studioTotal'
            : type === 'series'
              ? 'seriesTotal'
              : 'idolTotal'

      set((state) => {
        // Details and previews need updates even when absent from the current list.
        const sharedCounts = {
          favoriteCountsByType: {
            ...state.favoriteCountsByType,
            [type]: {
              ...state.favoriteCountsByType[type],
              [id]: nextGroupIds.length,
            },
          },
        }
        const items = Array.isArray(state[listKey]) ? state[listKey] : []
        let changed = false
        const nextItems = removeFromCurrentList
          ? items.filter((item) => {
              const keep = Number(item?.id) !== id
              if (!keep) changed = true
              return keep
            })
          : items.map((item) => {
              if (Number(item?.id) !== id) return item
              changed = true
              return { ...item, favorite_count: nextGroupIds.length }
            })
        if (!changed) return sharedCounts
        return {
          ...sharedCounts,
          [listKey]: nextItems,
          ...(removeFromCurrentList
            ? { [totalKey]: Math.max(0, Number(state[totalKey] || 0) - 1) }
            : {}),
        }
      })
    },
    favoriteCountsByType: {},
    loadFavoriteCount: (type, id) => {
      const revision = get().favoriteCountsRevision[type]
      const key = [type, id, revision].join(':')
      if (pendingCounts.has(key)) return pendingCounts.get(key)
      const pending = fetchJavFavoriteSelection(type, id)
        .then((groups) => {
          const state = get()
          if (
            state.favoriteCountsRevision[type] !== revision ||
            state.favoriteCountsByType[type]?.[id] !== undefined
          )
            return
          set({
            favoriteCountsByType: {
              ...state.favoriteCountsByType,
              [type]: {
                ...state.favoriteCountsByType[type],
                [id]: groups.length,
              },
            },
          })
        })
        .catch((error) => console.warn('refresh favorite count failed', error))
        .finally(() => pendingCounts.delete(key))
      pendingCounts.set(key, pending)
      return pending
    },
    favoriteCountsRevision: {},
    invalidateJavFavoriteCounts: (type) =>
      set((state) => ({
        favoriteCountsByType: { ...state.favoriteCountsByType, [type]: {} },
        favoriteCountsRevision: {
          ...state.favoriteCountsRevision,
          [type]: (state.favoriteCountsRevision[type] || 0) + 1,
        },
      })),
    setIdolFavoriteGroupId: (id) => {
      const parsed = Number(id)
      const next = Number.isFinite(parsed) && parsed > 0 ? parsed : null
      set({ idolFavoriteGroupId: next, idolTempSort: '', idolPage: 1 })
    },
    setJavFavoriteGroupId: (id) => {
      const parsed = Number(id)
      const next = Number.isFinite(parsed) && parsed > 0 ? parsed : null
      set({
        javFavoriteGroupId: next,
        javPage: 1,
        javRandomMode: false,
        javRandomSeed: null,
      })
    },
    setStudioFavoriteGroupId: (id) => {
      const parsed = Number(id)
      const next = Number.isFinite(parsed) && parsed > 0 ? parsed : null
      set({ studioFavoriteGroupId: next, studioPage: 1 })
    },
    setSeriesFavoriteGroupId: (id) => {
      const parsed = Number(id)
      const next = Number.isFinite(parsed) && parsed > 0 ? parsed : null
      set({ seriesFavoriteGroupId: next, seriesPage: 1 })
    },
    loadJavFavoriteGroups: async (entityType = 'idol', options = {}) => {
      const type = ['jav', 'idol', 'studio', 'series'].includes(entityType) ? entityType : 'idol'
      const key = `${type}-favorite-groups`
      if (!options.force && key === lastFavoriteGroupFetchKeys[type]) {
        return get().favoriteGroupsByType?.[type] || []
      }
      const request = Symbol()
      requests[type] = request
      lastFavoriteGroupFetchKeys[type] = key
      set((state) => ({
        favoriteGroupsLoadingByType: {
          ...(state.favoriteGroupsLoadingByType || {}),
          [type]: true,
        },
        favoriteGroupsErrorByType: {
          ...(state.favoriteGroupsErrorByType || {}),
          [type]: null,
        },
      }))
      try {
        const groups = await fetchJavFavoriteGroups(type)
        if (requests[type] !== request) return get().favoriteGroupsByType[type]
        set((state) => ({
          favoriteGroupsByType: {
            ...(state.favoriteGroupsByType || {}),
            [type]: groups || [],
          },
        }))
        return groups || []
      } catch (e) {
        if (requests[type] !== request) return get().favoriteGroupsByType[type]
        delete lastFavoriteGroupFetchKeys[type]
        const message = getErrorMessage(e)
        set((state) => ({
          favoriteGroupsErrorByType: {
            ...(state.favoriteGroupsErrorByType || {}),
            [type]: message,
          },
        }))
        return get().favoriteGroupsByType?.[type] || []
      } finally {
        if (requests[type] === request)
          set((state) => ({
            favoriteGroupsLoadingByType: {
              ...(state.favoriteGroupsLoadingByType || {}),
              [type]: false,
            },
          }))
      }
    },
    invalidateFavoriteRequests: (type) => {
      const targets = type ? [type] : Object.keys(lastFavoriteGroupFetchKeys)
      for (const key of targets) {
        delete lastFavoriteGroupFetchKeys[key]
        delete requests[key]
      }
      set((state) => ({
        favoriteGroupsLoadingByType: {
          ...state.favoriteGroupsLoadingByType,
          ...Object.fromEntries(targets.map((key) => [key, false])),
        },
      }))
    },
  }
}
