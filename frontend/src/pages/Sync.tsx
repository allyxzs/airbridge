import { useState } from 'react'
import { api, useApi, type SyncOperation, type HistoryEntry } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoSync } from '../demo/data'

const ACTIVE = ['PENDING', 'RETRYING', 'CONNECTING', 'TRANSFERRING', 'VERIFYING']

export default function Sync() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ operations: SyncOperation[] }>('/api/v1/sync')
  const history = useApi<{ history: HistoryEntry[] }>('/api/v1/sync/history')
  const [msg, setMsg] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const ops = demo ? demoSync : (data?.operations ?? [])

  const cancel = async (id: string) => {
    if (!window.confirm('Cancel this operation?')) return
    try {
      await api.cancelSync(id)
      setMsg('Operation cancelled.')
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Cancel failed')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Resilience</p><h1>Sync center</h1><p className="hero-copy">Durable transfers between authorized peers with verification, backoff and restart recovery.</p></div></section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Durable queue</span><h2>Operations</h2></div>{!demo && <button className="text-button" onClick={reload}>Refresh <span aria-hidden>↗</span></button>}</div>
        {demo && <p className="status-line">Demonstration queue — no real operations are created here.</p>}
        {msg && <p className="status-line ok">{msg}</p>}
        {err && <p className="status-line error">{err}</p>}
        {loading && !demo && <p className="status-line">Loading queue…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && ops.length === 0 && <p className="status-line">Queue is empty — everything is consistent.</p>}
        <div className="node-list">
          {ops.map((op) => {
            const active = ACTIVE.includes(op.status)
            return (
              <div key={op.id}>
                <span className={`node-avatar ${active ? 'gold' : 'teal'}`}>{op.kind.slice(0, 2).toUpperCase()}</span>
                <span>
                  <b>{op.kind}</b>
                  <small>{op.status} · attempts {op.attempts}{op.last_error ? ` · ${op.last_error}` : ''}</small>
                </span>
                {!demo && active && <button className="text-button" onClick={() => void cancel(op.id)}>Cancel</button>}
              </div>
            )
          })}
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Audit</span><h2>Recent history</h2></div></div>
        {demo && <p className="status-line">Demonstration history.</p>}
        {history.error && !demo && <p className="status-line error">{history.error}</p>}
        <div className="node-list">
          {(demo ? demoSync.map((o) => ({ op_id: o.id, state: o.status, detail: o.last_error, created_at: o.updated_at })) : (history.data?.history ?? [])).slice(0, 20).map((h, i) => (
            <div key={`${h.op_id}-${i}`}>
              <span><b>{h.state}</b><small>{h.op_id.slice(0, 12)}…{h.detail ? ` · ${h.detail}` : ''}</small></span>
              <span className="node-health"><i />{h.created_at.slice(0, 16).replace('T', ' ')}</span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
