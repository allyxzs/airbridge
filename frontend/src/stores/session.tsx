import { isDemoMode } from '../demo/flags'
import { purgeUser } from '../services/offline'
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, type User, type NodeInfo } from '../services/api'

interface SessionState {
  user: User | null
  node: NodeInfo | null
  loading: boolean
  signIn: (u: string, p: string) => Promise<void>
  signOut: () => Promise<void>
  refresh: () => Promise<void>
}

const SessionContext = createContext<SessionState | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [node, setNode] = useState<NodeInfo | null>(null)
  const [loading, setLoading] = useState(true)

  const refresh = useCallback(async () => {
    if (isDemoMode()) {
      setLoading(false)
      return
    }
    setLoading(true)
    try {
      const d = await api.me()
      setUser(d.user)
      setNode(d.node)
    } catch {
      setUser(null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const signIn = useCallback(
    async (username: string, password: string) => {
      await api.login(username, password)
      await refresh()
    },
    [refresh],
  )

  const signOut = useCallback(async () => {
    try {
      if (user) await purgeUser(user.id).catch(() => {})
      await api.logout()
    } finally {
      setUser(null)
      setNode(null)
    }
  }, [user])

  const value = useMemo(
    () => ({ user, node, loading, signIn, signOut, refresh }),
    [user, node, loading, signIn, signOut, refresh],
  )

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export function useSession(): SessionState {
  const ctx = useContext(SessionContext)
  if (!ctx) throw new Error('useSession must be used inside SessionProvider')
  return ctx
}
