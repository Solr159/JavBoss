import { useEffect, useState } from 'react'

const STORAGE_KEY = 'javboss.jav.idolSidebarCollapsed'

function readCollapsed() {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'true'
  } catch {
    return false
  }
}

export default function useIdolSidebarPreference() {
  const [collapsed, setCollapsed] = useState(readCollapsed)

  useEffect(() => {
    let storage
    try {
      storage = window.localStorage
    } catch {
      return
    }
    // Native storage events synchronize other tabs without affecting query state.
    const onStorage = (event) => {
      if (event.storageArea === storage && (event.key === STORAGE_KEY || event.key === null)) {
        setCollapsed(event.newValue === 'true')
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const toggleCollapsed = () => {
    const next = !collapsed
    setCollapsed(next)
    try {
      localStorage.setItem(STORAGE_KEY, String(next))
    } catch {
      // Keep the control usable when browser storage is blocked or full.
    }
  }

  return [collapsed, toggleCollapsed]
}
