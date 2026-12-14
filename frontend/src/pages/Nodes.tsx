import { useState, type FormEvent } from 'react'
import { api, useApi, type NodeRecord } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoNodes } from '../demo/data'
import { useSession } from '../stores/session'

export default function Nodes() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ nodes: NodeRecord[] }>('/api/v1/nodes')
  const [form, setForm] = useState({ id: '', name: '', address: '', pubkey: '' })
  const [msg, setMsg] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const nodes = demo ? demoNodes : (data?.nodes ?? [])
  const { node: self } = useSession()

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setMsg(null)
    setErr(null)
    try {
      await api.addNode(form)
      setMsg('Peer authorized. It will be contacted on the next heartbeat.')
      setForm({ id: '', name: '', address: '', pubkey: '' })
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Registration failed')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Network</p><h1>Manage nodes</h1></div></section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Authorization</span><h2>Register an authorized peer</h2></div></div>
        {demo && <p className="status-line">Demonstration mode — peer registration requires a running node.</p>}
        {!demo && (
          <form className="form-grid" onSubmit={submit}>
            <label>Node ID (32 hex chars)<input value={form.id} onChange={(e) => setForm({ ...form, id: e.target.value })} pattern="[0-9a-f]{32}" required /></label>
            <label>Name<input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required /></label>
            <label>Address<input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} placeholder="http://192.168.1.20:8080" required /></label>
            <label>Public key (64 hex chars)<input value={form.pubkey} onChange={(e) => setForm({ ...form, pubkey: e.target.value })} pattern="[0-9a-f]{64}" required /></label>
            <button className="primary-button">Authorize peer</button>
          </form>
        )}
        {msg && <p className="status-line ok">{msg}</p>}
        {err && <p className="status-line error">{err}</p>}
        <p className="status-line">Both nodes must register each other's ID and public key. Signatures are verified on every hello exchange.</p>
        {!demo && self && (
          <div className="identity-card">
            <span className="section-kicker">This node — share with the other node</span>
            <code>id: {self.id}</code>
            <code>public key: {self.pubkey ?? '—'}</code>
          </div>
        )}
      </section>
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Known nodes</span><h2>Network list</h2></div>{!demo && <button className="text-button" onClick={reload}>Refresh <span aria-hidden>↗</span></button>}</div>
        {demo && <p className="status-line">Demonstration topology — not a live network.</p>}
        {loading && !demo && <p className="status-line">Loading…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && nodes.length === 0 && <p className="status-line">No peers registered yet.</p>}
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
