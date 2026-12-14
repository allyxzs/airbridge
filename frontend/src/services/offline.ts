import { api, apiUrl } from './api'
import { isDemoMode } from '../demo/flags'

// Offline operation queue backed by IndexedDB. Operations survive reloads and
// flush to the node when it becomes reachable again. Queues are namespaced by
// user and cleared on logout so private data does not leak between accounts.
const DB_NAME = 'airbridge-offline'
const STORE = 'operations'

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 2)
    req.onupgradeneeded = () => {
      const db = req.result
      if (!db.objectStoreNames.contains(STORE)) {
        db.createObjectStore(STORE, { keyPath: 'id' })
      }
    }
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

export interface QueuedOperation {
  id: string
  user: string
  kind: string
  payload: unknown
  created_at: string
}

export async function enqueueOffline(kind: string, payload: unknown, user: string): Promise<QueuedOperation> {
  const db = await open()
  const op: QueuedOperation = { id: crypto.randomUUID(), user, kind, payload, created_at: new Date().toISOString() }
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite')
    tx.objectStore(STORE).add(op)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
  return op
}

export async function listOffline(user?: string): Promise<QueuedOperation[]> {
  const db = await open()
  return new Promise((resolve, reject) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).getAll()
    req.onsuccess = () => {
      const all = (req.result as QueuedOperation[])
        .filter((op) => !user || op.user === user)
        .sort((a, b) => a.created_at.localeCompare(b.created_at))
      db.close()
      resolve(all)
    }
    req.onerror = () => reject(req.error)
  })
}

async function clearOffline(id: string): Promise<void> {
  const db = await open()
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite')
    tx.objectStore(STORE).delete(id)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}

/** Removes every queued operation for a user (called on logout). */
export async function purgeUser(user: string): Promise<void> {
  const ops = await listOffline(user)
  for (const op of ops) {
    await clearOffline(op.id)
  }
}

let flushing = false

/** Replays queued operations to the node once reachable. Returns the sent count. */
export async function flushOffline(): Promise<number> {
  if (isDemoMode() || flushing) return 0
  flushing = true
  try {
    return await flushOfflineInner()
  } finally {
    flushing = false
  }
}

async function flushOfflineInner(): Promise<number> {
  const session = await api.me().catch(() => null)
  if (!session?.user?.id) return 0
  const ops = await listOffline(session.user.id)
  let sent = 0
  for (const op of ops) {
    try {
      const res = await fetch(apiUrl('/api/v1/sync'), {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ kind: op.kind, payload: op.payload, priority: 1 }),
      })
      if (!res.ok) {
        // A permanent rejection (4xx other than auth/rate-limit) would block
        // the queue forever: drop that operation and keep flushing the rest.
        if (res.status >= 400 && res.status < 500 && res.status !== 401 && res.status !== 429) {
          await clearOffline(op.id)
          continue
        }
        break
      }
      await clearOffline(op.id)
      sent += 1
    } catch {
      break // keep the queue intact until the node responds again
    }
  }
  return sent
}
