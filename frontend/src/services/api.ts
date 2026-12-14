import { useCallback, useEffect, useState } from 'react'
import { isDemoMode } from '../demo/flags'

export const BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? ''
export const apiUrl = (path: string) => `${BASE}${path}`

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, { credentials: 'include', ...init })
  if (res.status === 401 && !path.startsWith('/api/v1/auth')) throw new ApiError(401, 'Session expired')
  if (!res.ok) {
    let message = `Request failed (${res.status})`
    try {
      const body = (await res.json()) as { error?: string }
      if (body.error) message = body.error
    } catch {
      // keep default message
    }
    throw new ApiError(res.status, message)
  }
  if (res.status === 204) return null as T
  return (await res.json()) as T
}

export interface Paged<T> {
  data: T | null
  error: string | null
  loading: boolean
  reload: () => void
}

/** Small data hook with loading, error and manual reload. */
export function useApi<T>(path: string, deps: unknown[] = [], enabled = true): Paged<T> {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    // Demo mode renders labeled illustrative data and must not call the API
    // (on GitHub Pages there is no backend; the calls only produced 404s).
    if (!enabled || isDemoMode()) {
      setLoading(false)
      return
    }
    let alive = true
    setLoading(true)
    request<T>(path)
      .then((d) => {
        if (!alive) return
        setData(d)
        setError(null)
      })
      .catch((e) => {
        if (alive) setError(e instanceof Error ? e.message : 'Unknown error')
      })
      .finally(() => {
        if (alive) setLoading(false)
      })
    return () => {
      alive = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path, tick, enabled, ...deps])
  const reload = useCallback(() => setTick((t) => t + 1), [])
  return { data, error, loading, reload }
}

export const api = {
  get: <T,>(path: string) => request<T>(path),
  post: <T,>(path: string, body?: unknown) =>
    request<T>(path, {
      method: 'POST',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    }),
  login: (username: string, password: string) => api.post<{ user: unknown }>('/api/v1/auth/login', { username, password }),
  logout: () => api.post('/api/v1/auth/logout'),
  me: () => api.get<{ user: User; node: NodeInfo }>('/api/v1/me'),
  setupStatus: () => api.get<{ setup_required: boolean }>('/api/v1/auth/status'),
  setup: (username: string, password: string) => api.post('/api/v1/auth/setup', { username, password }),
  nodes: () => api.get<{ nodes: NodeRecord[] }>('/api/v1/nodes'),
  addNode: (input: { id: string; name: string; address: string; pubkey: string }) => api.post('/api/v1/nodes', input),
  uploadBlob: (file: File) => fetch(`${BASE}/api/v1/blobs`, { method: 'POST', credentials: 'include', headers: { 'Content-Type': file.type || 'application/octet-stream' }, body: file }),
  library: (q: string) => api.get<{ items: LibraryItem[] }>(`/api/v1/library?q=${encodeURIComponent(q)}`),
  addLibrary: (input: { title: string; blob_sha256: string; description?: string; category?: string; tags?: string; visibility?: string }) => api.post<{ id: string }>('/api/v1/library', input),
  favorite: (id: string) => api.post(`/api/v1/library/${id}/favorite`),
  sync: () => api.get<{ operations: SyncOperation[] }>('/api/v1/sync'),
  syncHistory: () => api.get<{ history: HistoryEntry[] }>('/api/v1/sync/history'),
  enqueueFetch: (peer_id: string, sha256: string) => api.post<{ id: string }>('/api/v1/sync', { kind: 'fetch', payload: { peer_id, sha256 }, priority: 1 }),
  cancelSync: (id: string) => api.post(`/api/v1/sync/${id}/cancel`),
  peerCatalog: () => api.get<{ entries: PeerCatalogEntry[] }>('/api/v1/peer-catalog'),
  messages: (channel: string) => api.get<{ messages: Message[] }>(`/api/v1/messages/${encodeURIComponent(channel)}`),
  postMessage: (channel: string, body: string) => api.post('/api/v1/messages', { channel, body }),
  announcements: () => api.get<{ announcements: Announcement[] }>('/api/v1/announcements'),
  postAnnouncement: (input: { title: string; body: string; priority: number; category: string }) => api.post('/api/v1/announcements', input),
  services: (category: string) => api.get<{ services: DirectoryEntry[] }>(`/api/v1/services${category ? `?category=${encodeURIComponent(category)}` : ''}`),
  addService: (input: { name: string; address: string; category: string; details: string }) => api.post('/api/v1/services', input),
  queues: () => api.get<{ queues: Queue[] }>('/api/v1/queues'),
  createQueue: (name: string) => api.post<Queue>('/api/v1/queues', { name }),
  tickets: (queueId: string) => api.get<{ tickets: Ticket[] }>(`/api/v1/queues/${queueId}/tickets`),
  issueTicket: (queueId: string) => api.post<Ticket>(`/api/v1/queues/${queueId}/tickets`),
  callTicket: (queueId: string) => api.post<Ticket>(`/api/v1/queues/${queueId}/call`),
}

export interface User { id: string; username: string; role: string }
export interface NodeInfo { id: string; name: string; version: string; pubkey?: string }
export interface PeerCatalogEntry { peer_id: string; peer_name: string; sha256: string; size: number; seen_at: string; stored_locally: boolean }
export interface NodeRecord { id: string; name: string; address: string; pubkey: string; approved: boolean; status: string; latency_ms: number; version: string; last_seen: string }
export interface LibraryItem { id: string; title: string; description: string; category: string; tags: string; version: string; available_offline: boolean; sha256: string; visibility: string }
export interface SyncOperation { id: string; kind: string; payload: string; priority: number; status: string; attempts: number; last_error: string; created_at: string; updated_at: string }
export interface HistoryEntry { op_id: string; state: string; detail: string; created_at: string }
export interface Message { id: string; channel: string; author: string; body: string; hidden: boolean; created_at: string }
export interface Announcement { id: string; title: string; body: string; priority: number; category: string; created_by: string; created_at: string }
export interface DirectoryEntry { id: string; name: string; address: string; category: string; node_id: string; status: string; details: string; updated_at: string }
export interface Queue { id: string; name: string; created_at: string }
export interface Ticket { id: string; queue_id: string; number: number; status: string; issued_to: string; created_at: string; called_at: string; done_at: string }
