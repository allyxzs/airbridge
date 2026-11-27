import { useState, type FormEvent } from 'react'
import { api, useApi } from '../services/api'
import type { NodeRecord } from '../types'
import { isDemoMode } from '../demo/flags'
import { demoNodes } from '../demo/data'

export default function Nodes() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ nodes: NodeRecord[] }>('/api/v1/nodes')
  const [form, setForm] = useState({ name: '', address: '', token: '' })
  const [msg, setMsg] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const nodes = demo ? demoNodes : data?.nodes ?? []

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setMsg(null); setErr(null)
    try {
      await api.addNode(form)
      setMsg('Node authorized. It will appear in the network list.')
      setForm({ name: '', address: '', token: '' })
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Registration failed')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Network</p><h1>Manage nodes</h1></div></section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Authorization</span><h2>Register an authorized node</h2></div></div>
        {demo && <p className="status-line">Demonstration mode — node registration requires a running AirBridge node.</p>}
        {!demo && <form className="form-grid" onSubmit={submit}>
          <label>Name<input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required minLength={1} /></label>
          <label>Address<input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} placeholder="http://192.168.1.20:8080" required /></label>
          <label>Shared token<input value={form.token} onChange={(e) => setForm({ ...form, token: e.target.value })} required /></label>
          <button className="primary-button">Authorize node</button>
        </form>}
        {msg && <p className="status-line ok">{msg}</p>}
        {err && <p className="status-line error">{err}</p>}
      </section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Known nodes</span><h2>Network list</h2></div>{!demo && <button className="text-button" onClick={reload}>Refresh <span>↗</span></button>}</div>
        {demo && <p className="status-line">Demonstration topology — not a live network.</p>}
        {loading && !demo && <p className="status-line">Loading…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && nodes.length === 0 && <p className="status-line">No nodes registered yet.</p>}
        <div className="node-list">
          {nodes.map((n) => (
            <div key={n.id}>
              <span className="node-avatar teal">{n.name.slice(0, 2).toUpperCase()}</span>
              <span><b>{n.name}</b><small>{n.address} · {n.status}</small></span>
              <span className="node-health"><i />{n.approved ? 'approved' : 'pending'}</span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
