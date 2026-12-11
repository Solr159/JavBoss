import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { defaultRangeExtractor, useVirtualizer } from '@tanstack/react-virtual'

export default function useVirtualIdolList(items, selectedId, visible) {
  const scrollRef = useRef(null)
  const pendingFocus = useRef(null)
  const revealedSelection = useRef({ id: null, index: -1 })
  const [focusedIndex, setFocusedIndex] = useState(null)
  const selectedIndex = useMemo(
    () => items.findIndex((item) => Number(item.id) === Number(selectedId)),
    [items, selectedId]
  )
  const rangeExtractor = useCallback(
    (range) => {
      const indexes = defaultRangeExtractor(range)
      // Retain the focused link when wheel scrolling moves it outside the viewport.
      if (focusedIndex != null && focusedIndex < items.length && !indexes.includes(focusedIndex)) {
        indexes.push(focusedIndex)
        indexes.sort((a, b) => a - b)
      }
      return indexes
    },
    [focusedIndex, items.length]
  )
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => scrollRef.current,
    getItemKey: useCallback((index) => items[index].id, [items]),
    estimateSize: () => 40,
    gap: 4,
    overscan: 6,
    // Account for the scroll container's top and bottom p-1 inset.
    scrollPaddingEnd: 8,
    rangeExtractor,
  })

  const measurable = (virtualizer.scrollRect?.height ?? 0) > 0
  useEffect(() => {
    // Resize observation retries selection after a hidden list becomes measurable.
    if (!visible || !measurable) return
    // Preserve manual scrolling when expanding without a selection change.
    if (
      revealedSelection.current.id === selectedId &&
      revealedSelection.current.index === selectedIndex
    )
      return
    revealedSelection.current = { id: selectedId, index: selectedIndex }
    if (selectedIndex < 0) return
    // Let auto alignment detect visibility, then center only if scrolling is needed.
    const target = virtualizer.getOffsetForIndex(selectedIndex, 'auto')
    if (target && Math.abs(target[0] - scrollRef.current.scrollTop) > 1)
      virtualizer.scrollToIndex(selectedIndex, { align: 'center' })
  }, [visible, measurable, selectedId, selectedIndex, virtualizer])

  useLayoutEffect(() => {
    const index = pendingFocus.current
    if (index == null) return
    const link = scrollRef.current?.querySelector(`li[data-index="${index}"] a`)
    if (link) {
      pendingFocus.current = null
      // The virtualizer scrolls only this list; focusing must not move the page.
      link.focus({ preventScroll: true })
    }
  }, [focusedIndex])

  const onKeyDown = (event) => {
    const row = event.target.closest('li[data-index]')
    if (!row || event.altKey || event.ctrlKey || event.metaKey || event.isComposing) return
    if (event.key === 'Enter') {
      event.stopPropagation()
      return
    }
    const index = Number(row.dataset.index)
    let next
    switch (event.key) {
      case 'Tab':
        next = index + (event.shiftKey ? -1 : 1)
        break
      case 'ArrowDown':
        next = Math.min(items.length - 1, index + 1)
        break
      case 'ArrowUp':
        next = Math.max(0, index - 1)
        break
      case 'Home':
        next = 0
        break
      case 'End':
        next = items.length - 1
        break
      default:
        return
    }
    // Tab at either end leaves the list using the browser's normal focus order.
    if (next < 0 || next >= items.length) return
    event.preventDefault()
    event.stopPropagation()
    if (next === index) return
    pendingFocus.current = next
    setFocusedIndex(next)
    virtualizer.scrollToIndex(next, { align: 'auto' })
  }

  return {
    scrollRef,
    virtualizer,
    onKeyDown,
    onFocusCapture: (event) => {
      const row = event.target.closest('li[data-index]')
      if (row) setFocusedIndex(Number(row.dataset.index))
    },
    onBlurCapture: (event) => {
      if (!event.currentTarget.contains(event.relatedTarget)) setFocusedIndex(null)
    },
  }
}
