import { useState, type FormEvent } from 'react'
import { api, useApi, type Queue, type Ticket } from '../services/api'
import { isDemoMode } from '../demo/flags'

export default function Queues() {
  const demo = isDemoMode()
  const { data, error, loading, reload } = useApi<{ queues: Queue[] }>('/api/v1/queues')
  const [name, setName] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  const tickets = useApi<{ tickets: Ticket[] }>(selected ? `/api/v1/queues/${selected}/tickets` : '/api/v1/queues', [selected], selected !== null)
  const queues = demo ? [] : (data?.queues ?? [])

  const create = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    try {
      await api.createQueue(name)
      setName('')
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Could not create queue')
    }
  }

  const takeTicket = async (queueId: string) => {
    setErr(null)
    try {
      const t = await api.issueTicket(queueId)
      window.alert(`Your number is ${t.number}. Keep this screen open.`)
      setSelected(queueId)
      tickets.reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Could not take ticket')
    }
  }

  const callNext = async (queueId: string) => {
    if (!window.confirm('Call the next person?')) return
    setErr(null)
    try {
      const t = await api.callTicket(queueId)
      window.alert(`Now serving number ${t.number}.`)
      tickets.reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'No waiting tickets')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Attendance</p><h1>Community queues</h1><p className="hero-copy">Local ticket queues that work entirely offline.</p></div></section>
      {!demo && (
        <section className="panel">
          <div className="panel-heading"><div><span className="section-kicker">Manage</span><h2>Create a queue</h2></div></div>
          <form className="form-grid" onSubmit={create}>
            <label>Queue name<input value={name} onChange={(e) => setName(e.target.value)} maxLength={200} required /></label>
            <button className="primary-button">Create</button>
          </form>
          {err && <p className="status-line error">{err}</p>}
        </section>
      )}
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Active</span><h2>Queues</h2></div></div>
        {demo && <p className="status-line">Queues require a running node; unavailable in demo mode.</p>}
        {loading && !demo && <p className="status-line">Loading…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && queues.length === 0 && <p className="status-line">No queues yet.</p>}
        <div className="node-list">
          {queues.map((q) => (
            <div key={q.id}>
              <span className="node-avatar gold">{q.name.slice(0, 2).toUpperCase()}</span>
              <span><b>{q.name}</b><small>created {q.created_at.slice(0, 16).replace('T', ' ')}</small></span>
              <span className="queue-actions">
                <button className="text-button" onClick={() => void takeTicket(q.id)}>Take number</button>
                <button className="text-button" onClick={() => void callNext(q.id)}>Call next</button>
                <button className="text-button" onClick={() => { setSelected(q.id); tickets.reload() }}>View</button>
              </span>
            </div>
          ))}
        </div>
        {selected && !demo && (
          <div className="queue-detail">
            <h3>Tickets</h3>
            {tickets.loading && <p className="status-line">Loading tickets…</p>}
            <div className="node-list">
              {(tickets.data?.tickets ?? []).map((t) => (
                <div key={t.id}>
                  <span><b>#{t.number}</b><small>{t.status}{t.issued_to ? ` · ${t.issued_to}` : ''}</small></span>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>
    </>
  )
}
