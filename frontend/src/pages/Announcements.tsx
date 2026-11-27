import { useState, type FormEvent } from 'react'
import { api, useApi, type Announcement } from '../services/api'
import { useSession } from '../stores/session'
import { isDemoMode } from '../demo/flags'
import { demoAnnouncements } from '../demo/data'

export default function Announcements() {
  const demo = isDemoMode()
  const { user } = useSession()
  const canPost = !demo && user !== null && ['admin', 'moderator'].includes(user.role)
  const { data, error, loading, reload } = useApi<{ announcements: Announcement[] }>('/api/v1/announcements')
  const [form, setForm] = useState({ title: '', body: '', priority: 0, category: 'general' })
  const [err, setErr] = useState<string | null>(null)
  const items = demo ? demoAnnouncements : (data?.announcements ?? [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    try {
      await api.postAnnouncement(form)
      setForm({ title: '', body: '', priority: 0, category: 'general' })
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Could not publish')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Notice board</p><h1>Central de avisos</h1><p className="hero-copy">Administrative notices and community events, ranked by priority.</p></div></section>
      {canPost && (
        <section className="panel">
          <div className="panel-heading"><div><span className="section-kicker">Publish</span><h2>New announcement</h2></div></div>
          <form className="form-grid" onSubmit={submit}>
            <label>Title<input value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} maxLength={200} required /></label>
            <label>Category
              <select value={form.category} onChange={(e) => setForm({ ...form, category: e.target.value })}>
                <option value="general">General</option>
                <option value="event">Event</option>
                <option value="school">School</option>
                <option value="maintenance">Maintenance</option>
                <option value="network">Network status</option>
              </select>
            </label>
            <label>Priority
              <select value={form.priority} onChange={(e) => setForm({ ...form, priority: Number(e.target.value) })}>
                <option value={0}>Normal</option>
                <option value={1}>Important</option>
                <option value={2}>Urgent</option>
              </select>
            </label>
            <label className="wide">Body<textarea value={form.body} onChange={(e) => setForm({ ...form, body: e.target.value })} maxLength={8000} required rows={3} /></label>
            <button className="primary-button">Publish</button>
          </form>
          {err && <p className="status-line error">{err}</p>}
        </section>
      )}
      <section className="panel">
        <div className="panel-heading"><div><span className="section-kicker">Board</span><h2>Current notices</h2></div></div>
        {demo && <p className="status-line">Demonstration notices.</p>}
        {loading && !demo && <p className="status-line">Loading…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && items.length === 0 && <p className="status-line">No announcements yet.</p>}
        <div className="announcement-list">
          {items.map((a) => (
            <article className={`announcement priority-${a.priority}`} key={a.id}>
              <div>
                <b>{a.title}</b>
                <small>{a.category} · {a.created_at.slice(0, 16).replace('T', ' ')}{a.created_by ? ` · ${a.created_by}` : ''}</small>
                <p>{a.body}</p>
              </div>
              {a.priority > 0 && <span className={`priority-chip p${a.priority}`}>{a.priority > 1 ? 'urgent' : 'important'}</span>}
            </article>
          ))}
        </div>
      </section>
    </>
  )
}
