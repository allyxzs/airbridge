import { useApi } from '../services/api'
import type { NodeRecord } from '../types'
import { isDemoMode } from '../demo/flags'
import { demoNodes } from '../demo/data'

export default function NodeMap() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ nodes: NodeRecord[] }>('/api/v1/nodes')
  const nodes = demo ? demoNodes : data?.nodes ?? []
  return (
    <section className="panel network-panel">
      <div className="panel-heading">
        <div><span className="section-kicker">The mesh</span><h2>Community nodes</h2></div>
        {!demo && <button className="text-button" onClick={reload}>Refresh <span>↗</span></button>}
      </div>
      {demo && <p className="status-line">Demonstration topology — not a live network.</p>}
      {loading && <p className="status-line">Loading nodes…</p>}
      {error && !demo && <p className="status-line error">Could not load nodes: {error}</p>}
      {!loading && !error && nodes.length === 0 && <p className="status-line">No authorized nodes yet. Add one from the Nodes page.</p>}
      <div className="node-list">
        {nodes.map((n) => (
          <div key={n.id}>
            <span className="node-avatar teal">{n.name.slice(0, 2).toUpperCase()}</span>
            <span><b>{n.name}</b><small>{n.address}</small></span>
            <span className={`node-health ${n.status === 'online' ? '' : 'attention'}`}><i />{n.status}{n.latency_ms ? ` · ${n.latency_ms} ms` : ''}</span>
          </div>
        ))}
      </div>
    </section>
  )
}
