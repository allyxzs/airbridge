import { useEffect, useState } from 'react'

const BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? ''

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request(path: string, init?: RequestInit): Promise<unknown> {
  const res = await fetch(`${BASE}${path}`, { credentials: 'include', ...init })
  if (res.status === 401 && !path.startsWith('/api/v1/auth')) throw new ApiError(401, 'Session expired')
  if (!res.ok) {
    let message = `Request failed (${res.status})`
    try {
      const body = (await res.json()) as { error?: string }
      if (body.error) message = body.error
    } catch { /* keep default */ }
    throw new ApiError(res.status, message)
  }
  if (res.status === 204) return null
  return res.json()
}

export const api = {
  get: (path: string) => request(path),
  post: (path: string, body?: unknown) =>
    request(path, { method: 'POST', headers: body ? { 'Content-Type': 'application/json' } : undefined, body: body ? JSON.stringify(body) : undefined }),
  login: (username: string, password: string) => api.post('/api/v1/auth/login', { username, password }),
  logout: () => api.post('/api/v1/auth/logout'),
  me: () => api.get('/api/v1/me'),
  nodes: () => api.get('/api/v1/nodes'),
  addNode: (input: { id?: string; name: string; address: string; token: string }) => api.post('/api/v1/nodes', input),
  library: (q: string) => api.get(`/api/v1/library?q=${encodeURIComponent(q)}`),
  sync: () => api.get('/api/v1/sync'),
  enqueue: (kind: string, payload: unknown, priority = 0) => api.post('/api/v1/sync', { kind, payload, priority }),
}

export function useApi<T>(path: string, deps: unknown[] = []): { data: T | null; error: string | null; loading: boolean; reload: () => void } {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    let alive = true
    setLoading(true)
    api
      .get(path)
      .then((d) => alive && (setData(d as T), setError(null)))
      .catch((e) => alive && setError(e instanceof Error ? e.message : 'Unknown error'))
      .finally(() => alive && setLoading(false))
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path, tick, ...deps])
  return { data, error, loading, reload: () => setTick((t) => t + 1) }
}
