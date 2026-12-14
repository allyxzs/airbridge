import { useEffect, useState } from 'react'
import { isDemoMode } from '../demo/flags'
import { apiUrl } from '../services/api'

/** Tracks whether the local node API is actually reachable (not just the browser). */
export function useConnection(): boolean {
  const [reachable, setReachable] = useState(false)
  useEffect(() => {
    if (isDemoMode()) {
      setReachable(false)
      return
    }
    let alive = true
    const check = () => {
      fetch(apiUrl('/healthz'), { credentials: 'include' })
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
