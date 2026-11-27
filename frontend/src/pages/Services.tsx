import { useState, type FormEvent } from 'react'
import { api, useApi, type DirectoryEntry } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoServices } from '../demo/data'

export default function Services() {
  const demo = isDemoMode()
  const [category, setCategory] = useState('')
  const { data, error, loading, reload } = useApi<{ services: DirectoryEntry[] }>(`/api/v1/services${category ? `?category=${encodeURIComponent(category)}` : ''}`, [category])
  const [form, setForm] = useState({ name: '', address: '', category: '', details: '' })
  const [err, setErr] = useState<string | null>(null)
  const items = demo ? demoServices : (data?.services ?? [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    try {
      await api.addService(form)
      setForm({ name: '', address: '', category: '', details: '' })
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Could not register service')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Directory</p><h1>Local services</h1><p className="hero-copy">What the community offers on this network — with the node responsible for each entry.</p></div></section>
      {!demo && (
        <section className="panel">
          <div className="panel-heading"><div><span className="section-kicker">Register</span><h2>Add a service</h2></div></div>
          <form className="form-grid" onSubmit={submit}>
            <label>Name<input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} maxLength={200} required /></label>
            <label>Local address<input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} placeholder="http://192.168.1.30:9000" /></label>
            <label>Category<input value={form.category} onChange={(e) => setForm({ ...form, category: e.target.value })} placeholder="education, health…" /></label>
            <label className="wide">Details<input value={form.details} onChange={(e) => setForm({ ...form, details: e.target.value })} /></label>
            <button className="primary-button">Add service</button>
          </form>
          {err && <p className="status-line error">{err}</p>}
        </section>
      )}
      <section className="panel">
        <div className="panel-heading">
          <div><span className="section-kicker">Directory</span><h2>Available services</h2></div>
          <label className="inline-label">Filter
            <input className="search-input slim" value={category} onChange={(e) => setCategory(e.target.value)} placeholder="category" aria-label="Filter by category" />
          </label>
        </div>
        {demo && <p className="status-line">Demonstration directory.</p>}
        {loading && !demo && <p className="status-line">Loading…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && items.length === 0 && <p className="status-line">No services registered yet.</p>}
        <div className="node-list">
          {items.map((s) => (
            <div key={s.id}>
              <span className="node-avatar gold">{(s.category || 'sv').slice(0, 2).toUpperCase()}</span>
              <span><b>{s.name}</b><small>{s.address || 'no address'}{s.details ? ` · ${s.details}` : ''}</small></span>
              <span className="node-health"><i />{s.status}</span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
