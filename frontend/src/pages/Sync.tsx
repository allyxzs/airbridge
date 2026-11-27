import { useState } from 'react'
import { api, useApi } from '../services/api'
import type { SyncOperation } from '../types'
import { isDemoMode } from '../demo/flags'
import { demoSync } from '../demo/data'

export default function Sync() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ operations: SyncOperation[] }>('/api/v1/sync')
  const [msg, setMsg] = useState<string | null>(null)
  const operations = demo ? demoSync : data?.operations ?? []

  const enqueue = async () => {
    if (demo) return
    await api.enqueue('manual-checkpoint', { requested_by: 'dashboard', at: new Date().toISOString() })
    setMsg('Operation queued. The sync worker will retry automatically with backoff.')
    reload()
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Resilience</p><h1>Sync center</h1><p className="hero-copy">Operations survive restarts and retry with exponential backoff until an authorized peer is reachable.</p></div></section>
      <section className="panel">
        <div className="panel-heading">
          <div><span className="section-kicker">Durable queue</span><h2>Pending operations</h2></div>
          <button className="primary-button" onClick={() => void enqueue()} disabled={demo}>{demo ? 'Disabled in demo' : 'Queue manual checkpoint'}</button>
        </div>
        {demo && <p className="status-line">Demonstration queue — no real operations are created here.</p>}
        {msg && <p className="status-line ok">{msg}</p>}
        {loading && !demo && <p className="status-line">Loading queue…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && operations.length === 0 && <p className="status-line">Queue is empty — everything is consistent.</p>}
        <div className="node-list">
          {operations.map((op) => (
            <div key={op.id}>
              <span className="node-avatar gold">{op.kind.slice(0, 2).toUpperCase()}</span>
              <span><b>{op.kind}</b><small>attempts: {op.attempts} · {op.status}{op.last_error ? ` · ${op.last_error}` : ''}</small></span>
              <span className="node-health"><i />{op.updated_at.slice(0, 10)}</span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
