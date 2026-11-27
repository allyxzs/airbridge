export interface User { id: string; username: string; role: string }
export interface NodeRecord { id: string; name: string; address: string; approved: boolean; status: string; latency_ms: number; last_seen: string | null; version: string }
export interface LibraryItem { id: string; title: string; description: string; category: string; tags: string; version: string; available_offline: boolean; sha256: string }
export interface SyncOperation { id: string; kind: string; payload: string; priority: number; status: string; attempts: number; checkpoint: string; last_error: string; created_at: string; updated_at: string }
export interface Health { status: string; version: string; node_id: string }
