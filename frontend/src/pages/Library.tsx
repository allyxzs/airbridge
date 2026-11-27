import { useState, type ChangeEvent } from 'react'
import { api, useApi } from '../services/api'
import type { LibraryItem } from '../types'
import { isDemoMode } from '../demo/flags'
import { demoLibrary } from '../demo/data'

export default function Library() {
  const demo = isDemoMode()
  const [query, setQuery] = useState('')
  const { data, error, loading, reload } = useApi<{ items: LibraryItem[] }>(`/api/v1/library?q=${encodeURIComponent(query)}`, [query])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const items = demo ? demoLibrary : data?.items ?? []

  const upload = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    setBusy(true); setErr(null)
    try {
      const res = await fetch(`/api/v1/blobs`, { method: 'POST', credentials: 'include', headers: { 'Content-Type': file.type || 'application/octet-stream' }, body: file })
      if (!res.ok) throw new Error(`Upload failed (${res.status})`)
      const { sha256 } = (await res.json()) as { sha256: string }
      await api.post('/api/v1/library', { title: file.name, blob_sha256: sha256, category: 'uploads', description: '' })
      reload()
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : 'Upload failed')
    } finally {
      setBusy(false)
      e.target.value = ''
    }
  }

  return (
    <>
      <section className="hero"><div><p className="eyebrow"><span className="live-line" />Knowledge</p><h1>Offline library</h1><p className="hero-copy">Materials stored on this node stay available without external internet.</p></div></section>
      <section className="panel">
        <div className="panel-heading">
          <div><span className="section-kicker">Collection</span><h2>Materials</h2></div>
          {!demo && <label className="primary-button file-label">{busy ? 'Uploading…' : 'Upload material'}<input type="file" hidden onChange={upload} /></label>}
        </div>
        {demo && <p className="status-line">Demonstration collection — uploads are disabled in demo mode.</p>}
        <input className="search-input" placeholder="Search title, description, tags…" value={query} onChange={(e) => setQuery(e.target.value)} />
        {loading && !demo && <p className="status-line">Loading library…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && items.length === 0 && <p className="status-line">No materials yet. Upload the first file to start the collection.</p>}
        <div className="library-row-list">
          {items
            .filter((i) => !query || `${i.title} ${i.description} ${i.tags}`.toLowerCase().includes(query.toLowerCase()))
            .map((item) => (
            <div className="library-row" key={item.id}>
              <span className="book-icon green-cover">▤</span>
              <span><b>{item.title}</b><small>{item.category} · v{item.version} · {item.available_offline ? 'available offline' : 'linked content'}</small></span>
              {!demo && <a className="download-count" href={`/api/v1/blobs/${item.sha256}`}>download</a>}
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
