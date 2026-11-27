const DB_NAME = 'airbridge-offline'
const STORE = 'operations'

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'id' })
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

export interface QueuedOperation { id: string; kind: string; payload: unknown; created_at: string }

export async function enqueueOffline(kind: string, payload: unknown): Promise<QueuedOperation> {
  const db = await open()
  const op: QueuedOperation = { id: crypto.randomUUID(), kind, payload, created_at: new Date().toISOString() }
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite')
    tx.objectStore(STORE).add(op)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  return op
}

export async function listOffline(): Promise<QueuedOperation[]> {
  const db = await open()
  return new Promise((resolve, reject) => {
    const req = db.transaction(STORE, 'readonly').objectStore(STORE).getAll()
    req.onsuccess = () => resolve(req.result as QueuedOperation[])
    req.onerror = () => reject(req.error)
  })
}

export async function clearOffline(id: string): Promise<void> {
  const db = await open()
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite')
    tx.objectStore(STORE).delete(id)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
}

/** Replays locally queued operations to the node once it is reachable again. */
export async function flushOffline(): Promise<number> {
  const ops = await listOffline()
  let sent = 0
  for (const op of ops) {
    try {
      await apiPost('/api/v1/sync', { kind: op.kind, payload: op.payload, priority: 1 })
      await clearOffline(op.id)
      sent += 1
    } catch {
      break // keep the queue intact until the node responds again
    }
  }
  return sent
}

async function apiPost(path: string, body: unknown) {
  const res = await fetch(path, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (!res.ok) throw new Error(`offline flush failed (${res.status})`)
}
