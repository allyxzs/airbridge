import type { LibraryItem, Message, Announcement, DirectoryEntry, SyncOperation } from '../types'

export interface Health { status: string; version: string; node_id: string }

export const demoHealth: Health = { status: 'demo', version: '10.0.0', node_id: '00000000demo0000' }

export interface DemoNode {
  id: string
  name: string
  address: string
  pubkey: string
  approved: boolean
  status: string
  latency_ms: number
  version: string
  last_seen: string
}

export const demoNodes: DemoNode[] = [
  { id: 'demo-1', name: 'Mtoni base', address: 'demo://mtoni-base', pubkey: 'demo', approved: true, status: 'online', latency_ms: 12, version: '10.0.0', last_seen: 'demo' },
  { id: 'demo-2', name: 'Learning hub', address: 'demo://learning-hub', pubkey: 'demo', approved: true, status: 'online', latency_ms: 27, version: '10.0.0', last_seen: 'demo' },
  { id: 'demo-3', name: 'Market node', address: 'demo://market-node', pubkey: 'demo', approved: true, status: 'unreachable', latency_ms: 0, version: '10.0.0', last_seen: 'demo' },
]

// Original placeholder texts written for the demo; no third-party content.
export const demoLibrary: LibraryItem[] = [
  { id: 'demo-lib-1', title: 'Water care for small communities', description: 'Original demo text about safe water handling.', category: 'health', tags: 'water,safety', version: '1', available_offline: true, sha256: '0'.repeat(64), visibility: 'community' },
  { id: 'demo-lib-2', title: 'Reading practice — level 1', description: 'Demo literacy exercises created for AirBridge.', category: 'education', tags: 'literacy', version: '2', available_offline: true, sha256: '0'.repeat(64), visibility: 'public' },
  { id: 'demo-lib-3', title: 'Community garden planning', description: 'Seasonal planning notes (demo material).', category: 'agriculture', tags: 'garden,planning', version: '1', available_offline: false, sha256: '0'.repeat(64), visibility: 'community' },
]

export const demoSync: SyncOperation[] = [
  { id: 'demo-op-1', kind: 'fetch', payload: '{}', priority: 1, status: 'RETRYING', attempts: 3, last_error: 'peer unreachable (demo)', created_at: '2026-11-26T09:00:00Z', updated_at: '2026-11-26T09:12:00Z' },
  { id: 'demo-op-2', kind: 'fetch', payload: '{}', priority: 0, status: 'COMPLETED', attempts: 1, last_error: '', created_at: '2026-11-26T08:40:00Z', updated_at: '2026-11-26T08:41:00Z' },
]

export const demoMessages: Message[] = [
  { id: 'demo-m1', channel: 'general', author: 'steward', body: 'Welcome to the community channel (demo).', hidden: false, created_at: '2026-11-26T08:00:00Z' },
  { id: 'demo-m2', channel: 'general', author: 'teacher', body: 'Reading circle moves to Thursday this week (demo).', hidden: false, created_at: '2026-11-26T09:30:00Z' },
]

export const demoAnnouncements: Announcement[] = [
  { id: 'demo-a1', title: 'Water maintenance Friday', body: 'The shared tap is closed Friday morning (demo notice).', priority: 2, category: 'maintenance', created_by: 'steward', created_at: '2026-11-26T07:00:00Z' },
  { id: 'demo-a2', title: 'Harvest market Saturday', body: 'Bring your produce to the square at 8am (demo notice).', priority: 0, category: 'event', created_by: 'market', created_at: '2026-11-25T15:00:00Z' },
]

export const demoServices: DirectoryEntry[] = [
  { id: 'demo-s1', name: 'Village library desk', address: 'http://192.168.1.30:9000', category: 'education', node_id: 'demo-1', status: 'available', details: 'Mon–Fri mornings (demo)', updated_at: '2026-11-26T08:00:00Z' },
  { id: 'demo-s2', name: 'Clinic information desk', address: '', category: 'health', node_id: 'demo-1', status: 'available', details: 'Queue system in use (demo)', updated_at: '2026-11-26T08:00:00Z' },
]
