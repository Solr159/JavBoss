import { useEffect, useState } from 'react'

function parsePreference(value, fallback) {
  return value === 'true' || (value !== 'false' && fallback)
}

export default function useIdolSidebarPreference(key, fallback) {
  const [enabled, setEnabled] = useState(() => {
    try {
      return parsePreference(localStorage.getItem(key), fallback)
    } catch {
      return fallback
    }
  })

  useEffect(() => {
    let storage
    try {
      storage = window.localStorage
    } catch {
      return
    }
    // Native storage events synchronize other tabs without affecting query state.
    const onStorage = (event) => {
      if (event.storageArea === storage && (event.key === key || event.key === null)) {
        setEnabled(parsePreference(event.newValue, fallback))
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [key, fallback])

  const toggle = () => {
    const next = !enabled
    setEnabled(next)
    try {
      localStorage.setItem(key, String(next))
    } catch {
      // Keep the control usable when browser storage is blocked or full.
    }
  }

  return [enabled, toggle]
}
