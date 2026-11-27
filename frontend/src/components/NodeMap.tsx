import { useApi, type NodeRecord } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoNodes } from '../demo/data'

export default function NodeMap() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ nodes: NodeRecord[] }>('/api/v1/nodes')
  const nodes = demo ? demoNodes : (data?.nodes ?? [])
  const online = nodes.filter((n) => n.status === 'online').length

  return (
    <section className="panel network-panel">
      <div className="panel-heading">
        <div>
          <span className="section-kicker">The mesh</span>
          <h2>Community nodes {nodes.length > 0 && <small className="muted">({online}/{nodes.length} online)</small>}</h2>
        </div>
        {!demo && <button className="text-button" onClick={reload}>Refresh <span aria-hidden>↗</span></button>}
      </div>
      {demo && <p className="status-line">Demonstration topology — not a live network.</p>}
      {loading && !demo && <p className="status-line">Loading nodes…</p>}
      {error && !demo && <p className="status-line error">Could not load nodes: {error}</p>}
      {!loading && !error && !demo && nodes.length === 0 && (
        <p className="status-line">No authorized peers yet. Add one from the Nodes page using its node ID and public key.</p>
      )}
      <div className="node-list">
        {nodes.map((n) => (
          <div key={n.id}>
            <span className="node-avatar teal">{n.name.slice(0, 2).toUpperCase()}</span>
            <span>
              <b>{n.name}</b>
              <small>{n.address} · {n.latency_ms > 0 ? `${n.latency_ms} ms · ` : ''}{n.version || 'unknown version'}</small>
            </span>
            <span className={`node-health ${n.status === 'online' ? '' : 'attention'}`}><i />{n.status}</span>
          </div>
        ))}
      </div>
    </section>
  )
}
