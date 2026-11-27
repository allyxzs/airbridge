import type { Health, LibraryItem, NodeRecord, SyncOperation } from '../types'

export const demoHealth: Health = { status: 'demo', version: '2.0.0', node_id: '00000000demo0000' }

export const demoNodes: NodeRecord[] = [
  { id: 'demo-1', name: 'Mtoni base', address: 'demo://mtoni-base', approved: true, status: 'online', latency_ms: 12, last_seen: 'demo', version: '2.0.0' },
  { id: 'demo-2', name: 'Learning hub', address: 'demo://learning-hub', approved: true, status: 'online', latency_ms: 27, last_seen: 'demo', version: '2.0.0' },
  { id: 'demo-3', name: 'Market node', address: 'demo://market-node', approved: true, status: 'needs attention', latency_ms: 140, last_seen: 'demo', version: '2.0.0' },
]

// Original placeholder descriptions written for the demo; no third-party content.
export const demoLibrary: LibraryItem[] = [
  { id: 'demo-lib-1', title: 'Water care for small communities', description: 'Original demo text about safe water handling.', category: 'health', tags: 'water,safety', version: '1', available_offline: true, sha256: '0'.repeat(64) },
  { id: 'demo-lib-2', title: 'Reading practice — level 1', description: 'Demo literacy exercises created for AirBridge.', category: 'education', tags: 'literacy', version: '2', available_offline: true, sha256: '0'.repeat(64) },
  { id: 'demo-lib-3', title: 'Community garden planning', description: 'Seasonal planning notes (demo material).', category: 'agriculture', tags: 'garden,planning', version: '1', available_offline: false, sha256: '0'.repeat(64) },
]

export const demoSync: SyncOperation[] = [
  { id: 'demo-op-1', kind: 'library.publish', payload: '{}', priority: 1, status: 'pending', attempts: 3, checkpoint: '', last_error: 'peer unreachable (demo)', created_at: '2026-11-26T09:00:00Z', updated_at: '2026-11-26T09:12:00Z' },
  { id: 'demo-op-2', kind: 'node.heartbeat', payload: '{}', priority: 0, status: 'done', attempts: 1, checkpoint: 'done', last_error: '', created_at: '2026-11-26T08:40:00Z', updated_at: '2026-11-26T08:41:00Z' },
]
