import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { api } from '../services/api'
import type { User } from '../types'

interface SessionState { user: User | null; loading: boolean; signIn: (u: string, p: string) => Promise<void>; signOut: () => Promise<void>; refresh: () => void }

const SessionContext = createContext<SessionState>({ user: null, loading: true, signIn: async () => {}, signOut: async () => {}, refresh: () => {} })

export function SessionProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const refresh = () => {
    setLoading(true)
    api
      .me()
      .then((d) => setUser((d as { user: User }).user))
      .catch(() => setUser(null))
      .finally(() => setLoading(false))
  }
  useEffect(refresh, [])
  const signIn = async (username: string, password: string) => {
    await api.login(username, password)
    refresh()
  }
  const signOut = async () => {
    await api.logout().catch(() => {})
    setUser(null)
  }
  return <SessionContext.Provider value={{ user, loading, signIn, signOut, refresh }}>{children}</SessionContext.Provider>
}

export const useSession = () => useContext(SessionContext)
