import { useState, type FormEvent } from 'react'
import { api, useApi, type Message } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoMessages } from '../demo/data'

export default function Messages() {
  const demo = isDemoMode()
  const [channel, setChannel] = useState('general')
  const { data, error, loading, reload } = useApi<{ messages: Message[] }>(`/api/v1/messages/${encodeURIComponent(channel)}`, [channel])
  const [body, setBody] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const messages = demo ? demoMessages : (data?.messages ?? [])

  const send = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    try {
      await api.postMessage(channel, body)
      setBody('')
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Could not send')
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Community</p><h1>Messages</h1><p className="hero-copy">Local channels stored on this node — available without external internet.</p></div></section>
      <section className="panel">
        <div className="panel-heading">
          <div><span className="section-kicker">Channel</span><h2>#{channel}</h2></div>
          <label className="inline-label">Channel
            <input className="search-input slim" value={channel} onChange={(e) => setChannel(e.target.value.replace(/[^a-z0-9-]/gi, '') || 'general')} aria-label="Channel name" />
          </label>
        </div>
        {demo && <p className="status-line">Demonstration messages — not a live channel.</p>}
        {!demo && (
          <form className="message-form" onSubmit={send}>
            <input value={body} onChange={(e) => setBody(e.target.value)} placeholder={`Message #${channel}`} maxLength={4000} required aria-label="Message text" />
            <button className="primary-button">Send</button>
          </form>
        )}
        {err && <p className="status-line error">{err}</p>}
        {loading && !demo && <p className="status-line">Loading messages…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && messages.length === 0 && <p className="status-line">No messages in this channel yet.</p>}
        <div className="message-list">
          {messages.map((m) => (
            <div className="message-row" key={m.id}>
              <span className="avatar">{m.author.slice(0, 2).toUpperCase()}</span>
              <span><b>{m.author}</b><small>{m.created_at.slice(0, 16).replace('T', ' ')}{m.hidden ? ' · hidden by moderator' : ''}</small><p>{m.body}</p></span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
