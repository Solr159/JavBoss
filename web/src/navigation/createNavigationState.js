import { reconcileFavoriteGroupPins } from '@/features/favorites/filterState'
import {
  createNavigationState,
  changeQuery,
  restoreQuery,
  projectQuery,
  queryFields,
} from '@/navigation/queryState'
import { applyPinnedFilterRoute } from '@/navigation/pinnedFilterRoutes'
import { snapshotFilter, filterPinScope } from '@/state/pinnedFilters'

// Commands commit once; server data writes never run filter/pin rules. Components
// read a memoized projection, so there is no writable mirror of the route fields.
export const withNavigation = (createState) => (set, get, api) => {
  const projections = new WeakMap()
  const project = (state) => {
    if (!state) return state
    if (!projections.has(state))
      projections.set(state, { ...state, ...projectQuery(state.navigation) })
    return projections.get(state)
  }
  let writer = null
  let transaction = null
  const currentState = () => transaction?.state || get()
  const read = () => project(currentState())
  const write = (data, replace) => {
    if (transaction) transaction.state = replace ? data : { ...currentState(), ...data }
    else set(data, replace)
  }
  const commit = (navigation, data = {}, options = {}) => {
    const current = currentState()
    const changed = navigation !== current.navigation
    const revision = current.navigationRevision + (changed ? 1 : 0)
    if ((changed || options.force || data.tagFilterMutations) && !transaction)
      writer?.(navigation, {
        ...options,
        revision,
        tagMutationVersion: data.tagFilterMutations?.length,
      })
    write({ ...data, navigation, navigationRevision: revision })
  }
  const update = (update, replace, options = {}) => {
    const partial = typeof update === 'function' ? update(read()) : update
    if (!partial || partial === read()) return
    const changes = {},
      data = {}
    for (const [key, value] of Object.entries(partial)) {
      if (queryFields.has(key)) changes[key] = value
      else data[key] = value
    }
    if (!Object.keys(changes).length) {
      write(data, replace)
      return
    }
    const navigation = changeQuery(currentState().navigation, changes, options)
    const pinOnly = Object.keys(changes).every((key) => key === 'pinnedFilters')
    commit(navigation, data, { history: pinOnly ? 'replace' : 'push', ...options })
  }
  const subscribe = api.subscribe
  const initialState = api.getInitialState
  api.getInitialState = () => project(initialState())
  api.getState = read
  api.subscribe = (listener) =>
    subscribe((state, previous) => listener(project(state), project(previous)))
  api.setState = update
  const initial = createState(update, read, api)
  const changes = {},
    data = {}
  for (const [key, value] of Object.entries(initial))
    (queryFields.has(key) ? changes : data)[key] = value
  return {
    ...data,
    navigation: changeQuery(createNavigationState(), changes),
    navigationRevision: 0,
    navigationReady: false,
    updateQuery: (changes, options) => update(changes, false, options),
    attachNavigation: (handler) => {
      writer = handler
      return () => {
        if (writer === handler) writer = null
      }
    },
    navigateToRoute: (route, options) =>
      commit(
        restoreQuery(currentState().navigation, applyPinnedFilterRoute(route, read())),
        {},
        { history: 'push', ...options }
      ),
    restoreNavigation: (route, pins) => {
      const state = read()
      pins = reconcileFavoriteGroupPins(pins ?? state.pinnedFilters, state.deletedFavoriteGroups)
      const navigation = restoreQuery(
        currentState().navigation,
        applyPinnedFilterRoute(route, { ...state, pinnedFilters: pins }),
        pins
      )
      write({
        navigation,
        navigationReady: true,
        navigationRevision: currentState().navigationRevision + 1,
      })
    },
    runNavigation: (action, options = {}) => {
      if (transaction) return action()
      // Zustand has no transaction API: stage a synchronous composite intent so
      // subscribers and history both receive only its completed snapshot.
      const before = get()
      transaction = { state: before }
      let result, next
      try {
        result = action()
        next = transaction.state
      } finally {
        transaction = null
      }
      if (before.navigation !== next.navigation || options.force)
        writer?.(next.navigation, {
          history: 'push',
          ...options,
          revision: next.navigationRevision,
          tagMutationVersion: next.tagFilterMutations.length,
        })
      if (next !== before) set(next)
      return result
    },
    applyFilterSelection: (changes, { resetPins = false } = {}) =>
      update(changes, false, { resetPins }),
    toggleFilterPin: (key) => {
      const state = read(),
        scope = filterPinScope(state)
      if (!scope) return
      const pins = { ...state.pinnedFilters[scope] }
      if (pins[key]) delete pins[key]
      else {
        const value = snapshotFilter(state, key)
        if (value) pins[key] = value
      }
      update({ pinnedFilters: { ...state.pinnedFilters, [scope]: pins } }, false, {
        history: 'replace',
      })
    },
  }
}
