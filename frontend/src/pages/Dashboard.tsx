import { useApi } from '../services/api'
import NodeMap from '../components/NodeMap'
import { useSession } from '../stores/session'
import { isDemoMode } from '../demo/flags'
import { demoHealth, demoLibrary, demoSync } from '../demo/data'

interface Health { status: string; version: string; node_id: string }

export default function Dashboard() {
  const demo = isDemoMode()
  const { node } = useSession()
  const health = useApi<Health>('/healthz')
  const sync = useApi<{ operations: SyncOperation[] }>('/api/v1/sync')
  const library = useApi<{ items: unknown[] }>('/api/v1/library')

  const h = demo ? { data: demoHealth, error: null, loading: false } : health
  const activeOps = demo ? demoSync.filter((o) => o.status !== 'COMPLETED' && o.status !== 'CANCELLED') : (sync.data?.operations ?? []).filter((o) => !['COMPLETED', 'CANCELLED', 'FAILED'].includes(o.status))

  return (
    <>
      <section className="hero">
        <div>
          <p className="eyebrow"><span className="live-line" />Live network view</p>
          <h1>Your community,<br /><em>in reach.</em></h1>
          <p className="hero-copy">Real state of this node — health, peers and pending work, straight from the local API.</p>
        </div>
        <div className="hero-aside">
          <span className="weather-icon">◒</span>
          <span>{node ? node.name : 'AirBridge node'}</span>
          <small>{h.data ? `v${h.data.version} · ${h.data.status}` : 'connecting…'}</small>
        </div>
      </section>
      <section className="metric-grid">
        <article className="metric-card featured">
          <div className="metric-label">Node status <span className="tiny-dot green" /></div>
          <strong className="metric-value">{h.loading ? '…' : (h.data?.status ?? '—')}</strong>
          <div className="metric-meta">{h.error ?? 'from /healthz'}</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Node identity</div>
          <strong className="metric-value metric-small">{h.data ? h.data.node_id.slice(0, 18) : '…'}</strong>
          <div className="metric-meta">persistent Ed25519 identity</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Active sync operations</div>
          <strong className="metric-value">{demo ? activeOps.length : sync.loading ? '…' : activeOps.length}</strong>
          <div className="metric-meta">{sync.error ?? 'durable queue'}</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Library materials</div>
          <strong className="metric-value">{demo ? demoLibrary.length : library.loading ? '…' : (library.data?.items.length ?? '—')}</strong>
          <div className="metric-meta">{library.error ?? 'available on this node'}</div>
        </article>
      </section>
      <NodeMap />
    </>
  )
}

interface SyncOperation {
  id: string
  status: string
}
