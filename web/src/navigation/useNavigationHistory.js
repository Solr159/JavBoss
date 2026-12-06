import { useLocation, useNavigate, useNavigationType } from 'react-router-dom'
import { useRef, useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { useStore } from '@/store'
import {
  withJavDetail,
  normalizeJavDetailState,
  JAV_DETAIL_HISTORY_KEY,
} from '@/utils/javDetailHistory'
import {
  withStudioDetail,
  normalizeStudioDetailState,
  STUDIO_DETAIL_HISTORY_KEY,
} from '@/utils/studioDetailHistory'
import useBrowserHistory from '@/navigation/useBrowserHistory'
import useDetailNavigation from '@/navigation/useDetailNavigation'
import {
  normalizeHistoryScrollPosition,
  getHistoryAppStateValue,
  getHistoryUserState,
  HISTORY_SCROLL_KEY,
  readWindowScrollPosition,
  HISTORY_INDEX_KEY,
  HISTORY_FILTER_PINS_KEY,
  HISTORY_TAG_MUTATION_VERSION_KEY,
  withHistoryAppState,
} from '@/navigation/historyState'
import { parseUrlState, buildUrlFromState } from '@/utils/urlState'
import { RESET_JAV_FILTERS_PARAM, applyPinnedFilterRoute } from '@/navigation/pinnedFilterRoutes'
import { navigationRoute } from '@/navigation/queryState'
import {
  reconcileTagPins,
  hasLegacyTagPins,
  migrateTagPins,
} from '@/features/tags/tagFilterMutations'
import { fetchTags } from '@/features/tags/api'

const tabKey = (route) => (route.view === 'video' ? 'video' : route.jav.tab)
const pageOnly = (route) => withJavDetail(withStudioDetail(route, null), null)
const COMMIT_KEY = '__javbossNavigationCommit'

function createNavigationSessionId() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  // LAN HTTP origins lack randomUUID; getRandomValues also works outside secure contexts.
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), (value) =>
    value.toString(16).padStart(8, '0')
  ).join('')
}

export default function useNavigationHistory({ configLoaded, initialViewMode }) {
  const location = useLocation(),
    navigate = useNavigate(),
    navigationType = useNavigationType()
  const currentRoute = `${location.pathname}${location.search}`
  const pageRoute = pageOnly(currentRoute)
  const session = useRef(null)
  if (session.current === null) session.current = createNavigationSessionId()
  const sequence = useRef(0)
  const restoration = useRef(0)
  const [migration, setMigration] = useState(null)
  const [migrationAttempt, setMigrationAttempt] = useState(0)
  const retryMigration = useCallback(() => setMigrationAttempt((attempt) => attempt + 1), [])
  const processedLocation = useRef(null)
  const tabPagesRef = useRef(new Map())
  const rememberTabPage = useCallback(
    (route, scroll) => {
      if (route !== pageOnly(route)) return
      const state = parseUrlState(new URL(route, window.location.origin).search, {
        defaultView: initialViewMode,
      })
      tabPagesRef.current.set(tabKey(state), { state, scroll })
    },
    [initialViewMode]
  )
  const {
    browserHistoryIndexRef,
    browserHistoryMaxRef,
    pendingScrollRestoreRef,
    browserNavigation,
    setBrowserNavigationFromIndex,
    readBrowserHistoryIndex,
    saveCurrentScrollPosition,
    saveScrollBeforeUrlStateChange,
    ensureBrowserHistoryState,
    handleBrowserBack,
    handleBrowserForward,
    cancelScheduledScrollRestore,
    schedulePendingScrollRestore,
  } = useBrowserHistory({ currentRoute, onSaveScroll: rememberTabPage })
  const {
    javDetailId,
    javDetailCacheRef,
    studioDetailId,
    studioDetailCacheRef,
    cacheStudioDetail,
    openStudioDetail,
    closeStudioDetail,
    saveStudioDetailState,
    cacheJavDetail,
    openJavDetail,
    closeJavDetail,
    saveJavDetailState,
  } = useDetailNavigation({
    location,
    currentRoute,
    saveCurrentScrollPosition,
    browserHistoryIndexRef,
    navigate,
    setBrowserNavigationFromIndex,
    handleBrowserBack,
    pageRoute,
  })

  // Explicit commands write history synchronously. There is deliberately no
  // effect watching query fields and writing them back to the URL.
  const writeNavigation = useCallback(
    (snapshot, options = {}) => {
      if (!useStore.getState().navigationReady) return
      const oldRoute = `${window.location.pathname}${window.location.search}`
      const route = navigationRoute(snapshot)
      const nextRoute = buildUrlFromState(route, window.location.pathname)
      const metadata = {
        [HISTORY_FILTER_PINS_KEY]: snapshot.pins,
        [HISTORY_TAG_MUTATION_VERSION_KEY]:
          options.tagMutationVersion ?? useStore.getState().tagFilterMutations.length,
      }
      if (nextRoute === pageOnly(oldRoute) && !options.closeDetail) {
        window.history.replaceState(
          withHistoryAppState(window.history.state, metadata),
          '',
          oldRoute
        )
        return
      }
      saveCurrentScrollPosition()
      const replace = options.history === 'replace'
      const index = readBrowserHistoryIndex() + (replace ? 0 : 1)
      const previous = parseUrlState(window.location.search, { defaultView: initialViewMode })
      const directoryChanged =
        route.view === 'video' &&
        (previous.view !== 'video' ||
          previous.video.directoryId !== route.video.directoryId ||
          previous.video.subdirectory !== route.video.subdirectory)
      const scroll =
        options.scroll || (directoryChanged ? { x: 0, y: 0 } : readWindowScrollPosition())
      if (options.scroll || directoryChanged)
        pendingScrollRestoreRef.current = { ...scroll, attempts: 0 }
      navigate(nextRoute, {
        replace,
        state: {
          ...(replace ? getHistoryUserState(window.history.state) : {}),
          ...metadata,
          [HISTORY_INDEX_KEY]: index,
          [HISTORY_SCROLL_KEY]: scroll,
          [COMMIT_KEY]: `${session.current}:${++sequence.current}`,
        },
      })
      setBrowserNavigationFromIndex(
        index,
        replace ? Math.max(browserHistoryMaxRef.current, index) : index
      )
      if (options.scroll || directoryChanged) schedulePendingScrollRestore()
    },
    [
      navigate,
      initialViewMode,
      readBrowserHistoryIndex,
      saveCurrentScrollPosition,
      pendingScrollRestoreRef,
      setBrowserNavigationFromIndex,
      browserHistoryMaxRef,
      schedulePendingScrollRestore,
    ]
  )
  useLayoutEffect(() => useStore.getState().attachNavigation(writeNavigation), [writeNavigation])

  useEffect(() => {
    if (!configLoaded || currentRoute !== `${window.location.pathname}${window.location.search}`)
      return
    const stamp = `${location.key}:${currentRoute}`
    if (processedLocation.current === stamp) return
    const ownCommit = getHistoryAppStateValue(location.state, COMMIT_KEY)?.startsWith(
      `${session.current}:`
    )
    if (ownCommit && navigationType !== 'POP') {
      processedLocation.current = stamp
      rememberTabPage(currentRoute, readWindowScrollPosition())
      return
    }
    const generation = ++restoration.current
    ensureBrowserHistoryState()
    const initial = !useStore.getState().navigationReady
    const fromHistory = navigationType === 'POP'
    const entry = window.history.state
    const original = parseUrlState(location.search, { defaultView: initialViewMode })
    const reset =
      original.view === 'jav' &&
      original.jav.tab === 'list' &&
      new URLSearchParams(location.search).get(RESET_JAV_FILTERS_PARAM) === '1'
    const state = useStore.getState()
    const savedPins =
      initial || fromHistory ? getHistoryAppStateValue(entry, HISTORY_FILTER_PINS_KEY) : undefined
    const version = savedPins
      ? getHistoryAppStateValue(entry, HISTORY_TAG_MUTATION_VERSION_KEY) || 0
      : state.tagFilterMutations.length
    let pins = reconcileTagPins(
      savedPins || state.pinnedFilters,
      state.tagFilterMutations.slice(version)
    )
    if (reset) pins = { ...pins, 'jav-list': {} }
    const accept = (resolvedPins) => {
      if (generation !== restoration.current || entry?.key !== window.history.state?.key) return
      const current = useStore.getState()
      resolvedPins = reconcileTagPins(
        resolvedPins,
        current.tagFilterMutations.slice(state.tagFilterMutations.length)
      )
      const parsed = applyPinnedFilterRoute(original, { ...current, pinnedFilters: resolvedPins })
      current.restoreNavigation(parsed, resolvedPins)
      setMigration(null)
      const committed = useStore.getState().navigation
      const target = withJavDetail(
        withStudioDetail(
          buildUrlFromState(navigationRoute(committed), location.pathname),
          studioDetailId
        ),
        javDetailId
      )
      const metadata = {
        [HISTORY_FILTER_PINS_KEY]: committed.pins,
        [HISTORY_TAG_MUTATION_VERSION_KEY]: current.tagFilterMutations.length,
      }
      processedLocation.current = stamp
      if (target !== currentRoute) {
        navigate(target, {
          replace: true,
          state: {
            ...getHistoryUserState(entry),
            ...metadata,
            [COMMIT_KEY]: `${session.current}:${++sequence.current}`,
          },
        })
      } else {
        window.history.replaceState(withHistoryAppState(window.history.state, metadata), '', target)
      }
      const index = readBrowserHistoryIndex(entry)
      setBrowserNavigationFromIndex(index, Math.max(browserHistoryMaxRef.current, index))
      if (fromHistory && !initial) {
        pendingScrollRestoreRef.current = {
          ...normalizeHistoryScrollPosition(getHistoryAppStateValue(entry, HISTORY_SCROLL_KEY)),
          attempts: 0,
        }
        cancelScheduledScrollRestore()
        schedulePendingScrollRestore()
      }
      rememberTabPage(
        target,
        normalizeHistoryScrollPosition(getHistoryAppStateValue(entry, HISTORY_SCROLL_KEY))
      )
    }
    // Only old name-based snapshots need this one-time compatibility migration.
    // New navigation never waits for display metadata or uses it to change IDs.
    if (hasLegacyTagPins(pins)) {
      useStore.setState({ navigationReady: false })
      setMigration({ error: null })
      fetchTags({ hideJav: false })
        .then((tags) => accept(migrateTagPins(pins, tags)))
        .catch((error) => {
          if (generation === restoration.current) setMigration({ error: error.message })
        })
    } else accept(pins)
    return () => {
      restoration.current = generation + 1
    }
  }, [
    migrationAttempt,
    configLoaded,
    currentRoute,
    location.key,
    location.search,
    location.pathname,
    location.state,
    navigationType,
    initialViewMode,
    navigate,
    studioDetailId,
    javDetailId,
    ensureBrowserHistoryState,
    readBrowserHistoryIndex,
    setBrowserNavigationFromIndex,
    browserHistoryMaxRef,
    pendingScrollRestoreRef,
    cancelScheduledScrollRestore,
    schedulePendingScrollRestore,
    rememberTabPage,
  ])

  const switchLibraryTab = useCallback(
    (tab) => {
      const state = useStore.getState(),
        current = navigationRoute(state.navigation)
      if (tabKey(current) === tab && currentRoute === pageRoute) return false
      const saved = tabPagesRef.current.get(tab)
      const route =
        saved?.state || parseUrlState(tab === 'video' ? '?view=video' : `?view=jav&tab=${tab}`)
      state.navigateToRoute(route, { scroll: saved?.scroll || { x: 0, y: 0 }, closeDetail: true })
      return true
    },
    [currentRoute, pageRoute]
  )
  const navigateFromStudioDetail = useCallback(
    (action) => useStore.getState().runNavigation(action, { force: true, closeDetail: true }),
    []
  )

  return {
    migration,
    retryMigration,
    switchLibraryTab,
    javDetailId,
    javDetailItem: javDetailCacheRef.current.get(javDetailId) || null,
    javDetailState: normalizeJavDetailState(
      getHistoryAppStateValue(window.history.state, JAV_DETAIL_HISTORY_KEY)
    ),
    cacheJavDetail,
    openJavDetail,
    closeJavDetail,
    saveJavDetailState,
    navigateFromJavDetail: navigateFromStudioDetail,
    studioDetailId,
    studioDetailKey: location.key,
    studioDetailItem: studioDetailCacheRef.current.get(studioDetailId) || null,
    cacheStudioDetail,
    studioDetailState: normalizeStudioDetailState(
      getHistoryAppStateValue(window.history.state, STUDIO_DETAIL_HISTORY_KEY)
    ),
    openStudioDetail,
    closeStudioDetail,
    saveStudioDetailState,
    navigateFromStudioDetail,
    browserNavigation,
    currentRoute,
    handleBrowserBack,
    handleBrowserForward,
    pathname: location.pathname,
    pendingScrollRestoreRef,
    saveScrollBeforeUrlStateChange,
    schedulePendingScrollRestore,
  }
}
