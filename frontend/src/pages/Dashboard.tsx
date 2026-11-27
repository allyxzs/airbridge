import { useApi } from '../services/api'
import type { Health } from '../types'
import NodeMap from '../components/NodeMap'
import { isDemoMode } from '../demo/flags'
import { demoHealth } from '../demo/data'

export default function Dashboard() {
  const demo = isDemoMode()
  const health = useApi<Health>('/healthz')
  const data = demo ? { data: demoHealth, error: null, loading: false, reload: () => {} } : health
  return (
    <>
      <section className="hero">
        <div>
          <p className="eyebrow"><span className="live-line" />Live network view</p>
          <h1>Your community,<br /><em>in reach.</em></h1>
          <p className="hero-copy">A clear view of the knowledge, services, and connection moving through your AirBridge network.</p>
        </div>
        <div className="hero-aside"><span className="weather-icon">◒</span><span>{data.data ? `Node ${data.data.node_id.slice(0, 8)}` : 'Node'}</span><small>{data.data ? `v${data.data.version} · ${data.data.status}` : 'connecting…'}</small></div>
      </section>
      <section className="metric-grid">
        <article className="metric-card featured">
          <div className="metric-label">AirBridge status <span className="tiny-dot green" /></div>
          <strong className="metric-value">{data.loading ? '…' : data.data ? data.data.status : '—'}</strong>
          <div className="metric-meta">{data.error ? data.error : 'from the local node health endpoint'}</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Node identity</div>
          <strong className="metric-value" style={{ fontSize: 24 }}>{data.data ? data.data.node_id.slice(0, 18) : '…'}</strong>
          <div className="metric-meta">persistent node identity</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Software version</div>
          <strong className="metric-value">{data.data ? data.data.version : '…'}</strong>
          <div className="metric-meta">installed on this node</div>
        </article>
        <article className="metric-card">
          <div className="metric-label">Offline queue</div>
          <strong className="metric-value" style={{ fontSize: 24 }}>IndexedDB</strong>
          <div className="metric-meta">operations flush on reconnect</div>
        </article>
      </section>
      <NodeMap />
    </>
  )
}
