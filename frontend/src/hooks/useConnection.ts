import { useEffect, useState } from 'react'
import { api } from '../services/api'
import { isDemoMode } from '../demo/flags'

/** Tracks whether the local node API is actually reachable (not just the browser). */
export function useConnection(): boolean {
  const [reachable, setReachable] = useState(isDemoMode())
  useEffect(() => {
    if (isDemoMode()) {
      setReachable(false)
      return
    }
    let alive = true
    const check = () => {
      fetch('/healthz', { credentials: 'include' })
        .then((r) => alive && setReachable(r.ok))
        .catch(() => alive && setReachable(false))
    }
    check()
    const t = window.setInterval(check, 20000)
    const onOnline = () => check()
    window.addEventListener('online', onOnline)
    return () => {
      alive = false
      window.clearInterval(t)
      window.removeEventListener('online', onOnline)
    }
  }, [])
  return reachable
}
