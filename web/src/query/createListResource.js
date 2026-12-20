const emptyItems = []

// One owner for a list's requests. The state adapter keeps this independent of React/Zustand.
export function createListResource({
  get,
  set,
  fields,
  query,
  key,
  fetcher,
  indexRows,
  keyOf,
  batchLimit,
  random = () => false,
  errorMessage = (error) => error.message,
  hasNextField,
  randomTotal = false,
  active = () => true,
  waterfall = () => false,
  correctPage = (page) => set({ [fields.page]: page }),
}) {
  let generation = 0
  let successfulKey = null
  // Invalidation makes the cache stale without discarding its loaded range.
  const itemsKeyField = fields.items + 'Key'
  let pending = null
  let pendingMore = null
  let exhaustedKey = null

  const isCurrent = (request) => request.generation === generation && request.key === key(get())
  const cancelRequests = () => {
    generation += 1
    pending?.controller.abort()
    pendingMore?.controller.abort()
    pending = null
    pendingMore = null
    successfulKey = null
    exhaustedKey = null
  }
  const invalidate = () => {
    cancelRequests()
    set({ [fields.loading]: false, [fields.loadingMore]: false })
  }

  // Drop the previous scope's rows in the same store update as the directories.
  // Ordinary invalidation still preserves the loaded waterfall range.
  function resetScope() {
    cancelRequests()
    return {
      [itemsKeyField]: null,
      [fields.items]: [],
      [fields.total]: 0,
      [fields.error]: null,
      [fields.loading]: false,
      [fields.loadingMore]: false,
      ...(hasNextField ? { [hasNextField]: false } : {}),
    }
  }

  const load = (options = {}) => {
    const state = get()
    const requestKey = key(state)
    if (!options.force && pending?.key === requestKey) return pending.promise
    if (!options.force && successfulKey === requestKey) return Promise.resolve()
    cancelRequests()
    const params = query(state)
    const sameQuery = state[itemsKeyField] === requestKey
    const background = options.reconcile && (sameQuery || options.background)
    // Revalidate the remaining loaded range without replacing the grid with a spinner.
    if (options.reconcile && sameQuery && waterfall(state) && !random(state)) {
      params.limit = Math.max(1, options.range ?? state[fields.items]?.length ?? 0)
    }
    const request = { generation, key: requestKey, controller: new AbortController() }
    request.silent = background && options.silent
    pending = request
    set({
      [fields.loading]: !background,
      [fields.loadingMore]: Boolean(background && !request.silent),
      [fields.error]: null,
    })
    request.promise = (async () => {
      try {
        const response = await fetcher({ ...params, signal: request.controller.signal })
        if (!isCurrent(request)) return
        const items = response.items || []
        const total = random(state) && randomTotal ? items.length : (response.total ?? 0)
        if (
          options.reconcile &&
          fields.page &&
          !random(state) &&
          params.offset > 0 &&
          params.offset >= total
        ) {
          const lastPage = Math.max(1, Math.ceil(total / query(state).limit))
          set({ [fields.total]: total })
          correctPage(lastPage)
          return load({ force: true, reconcile: true, background, silent: options.silent })
        }
        const patch = { [fields.items]: items, [fields.total]: total }
        if (hasNextField)
          patch[hasNextField] = !random(state) && params.offset + params.limit < total
        successfulKey = requestKey
        patch[itemsKeyField] = requestKey
        set(indexRows ? { ...patch, ...indexRows(items, state) } : patch)
      } catch (error) {
        if (isCurrent(request) && !request.controller.signal.aborted) {
          const patch = { [fields.error]: errorMessage(error) }
          // A failed refresh can keep matching rows. Never attribute another query's rows to this one.
          if (!sameQuery) {
            patch[itemsKeyField] = null
            patch[fields.items] = []
            patch[fields.total] = 0
            if (hasNextField) patch[hasNextField] = false
          }
          set(patch)
        }
      } finally {
        if (pending === request) {
          pending = null
          set({ [fields.loading]: false, [fields.loadingMore]: false })
        }
      }
    })()
    return request.promise
  }

  const loadMore = () => {
    const state = get()
    const requestKey = key(state)
    // A background reconciliation must finish before choosing the next offset.
    if (pending?.key === requestKey) {
      const refresh = pending
      // A silent refresh leaves the waterfall observer active. Honor a scroll
      // to the bottom once the refreshed rows determine the next offset.
      if (refresh.silent) {
        return refresh.promise.then(() => {
          if (isCurrent(refresh) && successfulKey === requestKey && active(get())) return loadMore()
        })
      }
      return refresh.promise
    }
    if (pendingMore?.key === requestKey) return pendingMore.promise
    if (
      state[fields.loading] ||
      random(state) ||
      requestKey !== state[itemsKeyField] ||
      exhaustedKey === requestKey
    )
      return Promise.resolve()
    const params = query(state)
    const loaded = state[fields.items]?.length || 0
    const total = state[fields.total] || 0
    const offset = params.offset + loaded
    if (total > 0 && offset >= total) return Promise.resolve()
    const request = { generation, key: requestKey, controller: new AbortController() }
    pendingMore = request
    set({ [fields.loadingMore]: true, [fields.error]: null })
    request.promise = (async () => {
      try {
        const response = await fetcher({ ...params, offset, signal: request.controller.signal })
        if (!isCurrent(request)) return
        const items = response.items || []
        const nextTotal = response.total ?? total
        if (!items.length) exhaustedKey = requestKey
        const patch = {
          [fields.items]: [...(get()[fields.items] || []), ...items],
          [fields.total]: nextTotal,
        }
        if (hasNextField)
          patch[hasNextField] =
            items.length > 0 &&
            (nextTotal > 0 ? offset + items.length < nextTotal : items.length >= params.limit)
        set(indexRows ? { ...patch, ...indexRows(items, state) } : patch)
      } catch (error) {
        if (isCurrent(request) && !request.controller.signal.aborted) {
          set({ [fields.error]: errorMessage(error) })
        }
      } finally {
        if (pendingMore === request) {
          pendingMore = null
          set({ [fields.loadingMore]: false })
        }
      }
    })()
    return request.promise
  }

  const reconcile = (remove, { silent = false, range } = {}) => {
    if (remove) {
      const state = get()
      const items = (state[fields.items] || []).filter((item) => !remove(item))
      const removed = (state[fields.items]?.length || 0) - items.length
      set({
        [fields.items]: items,
        [fields.total]: Math.max(0, (state[fields.total] || 0) - removed),
      })
    }
    if (active(get())) return load({ force: true, reconcile: true, silent, range })
    invalidate()
    return Promise.resolve()
  }

  // Navigation commits before the loading effect runs. Only expose rows belonging
  // to the committed query, including during that first render.
  const select = (state) => {
    const requestKey = key(state)
    const mismatch = state[itemsKeyField] != null && state[itemsKeyField] !== requestKey
    const items = mismatch ? emptyItems : state[fields.items]
    const page = state[fields.page] ?? 1
    const totalItems = state[fields.total]
    const pageSize = state[fields.pageSize] ?? query(state).limit
    const lastPage = Math.max(1, Math.ceil(totalItems / pageSize))
    return {
      requestKey,
      fresh: successfulKey === requestKey,
      randomMode: random(state),
      items,
      page,
      totalItems,
      lastPage,
      hasPrev: page > 1,
      hasNext: hasNextField ? state[hasNextField] : page < lastPage,
      hasMore: !mismatch && !random(state) && (page - 1) * pageSize + items.length < totalItems,
      loading: mismatch || Boolean(state[fields.loading]),
      loadingMore: !mismatch && Boolean(state[fields.loadingMore]),
      error: mismatch ? null : state[fields.error],
    }
  }

  // Publish the whole selection and its entity snapshot together. A refresh,
  // scope change or superseding query retires the entire multi-page read.
  async function readAll(consume, { index = false } = {}) {
    const started = get()
    const request = { generation, key: key(started) }
    const valid = () => isCurrent(request) && active(get()) === active(started)
    const items = await fetchAllRows(fetcher, {
      items: started[fields.items],
      total: started[fields.total],
      random: random(started),
      query: query(started),
      keyOf,
      batchLimit,
      isCurrent: valid,
    })
    if (!items || !valid()) return
    const indexed = index && !random(started) ? indexRows(items, started) : undefined
    return consume(items, indexed?.entities)
  }
  return { load, loadMore, invalidate, resetScope, reconcile, select, readAll }
}

export async function fetchAllRows(
  fetcher,
  {
    items,
    total,
    random,
    query,
    keyOf = (item) => item.id,
    isCurrent = () => true,
    batchLimit = () => 500,
  }
) {
  if (random) return items || []

  const result = new Map()
  let expectedTotal = Math.max(0, Number(total) || 0)
  let offset = 0
  while (offset < expectedTotal) {
    const response = await fetcher({ ...query, limit: batchLimit(expectedTotal - offset), offset })
    if (!isCurrent()) return null
    const batch = Array.isArray(response?.items) ? response.items : []
    for (const item of batch) {
      if (Number(item?.id) > 0) result.set(keyOf(item), item)
    }
    if (Number.isFinite(Number(response?.total))) {
      expectedTotal = Math.max(0, Number(response.total))
    }
    if (batch.length === 0) break
    offset += batch.length
  }
  return Array.from(result.values())
}
