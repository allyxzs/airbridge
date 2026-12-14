import { useState, type ChangeEvent } from 'react'
import { api, apiUrl, useApi, type LibraryItem } from '../services/api'
import { isDemoMode } from '../demo/flags'
import { demoLibrary } from '../demo/data'

export default function Library() {
  const demo = isDemoMode()
  const [query, setQuery] = useState('')
  const { data, error, loading, reload } = useApi<{ items: LibraryItem[] }>(`/api/v1/library?q=${encodeURIComponent(query)}`, [query])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [ok, setOk] = useState<string | null>(null)

  const items = demo ? demoLibrary : (data?.items ?? [])
  const filtered = items.filter((i) => !query || `${i.title} ${i.description} ${i.tags}`.toLowerCase().includes(query.toLowerCase()))

  const upload = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    setBusy(true)
    setErr(null)
    setOk(null)
    try {
      const res = await api.uploadBlob(file)
      if (!res.ok) throw new Error(`Upload failed (${res.status})`)
      const { sha256 } = (await res.json()) as { sha256: string }
      const visibility = window.confirm('OK = public within the community · Cancel = private to you') ? 'community' : 'private'
      const title = window.prompt('Material title', file.name)
      if (title === null) { setErr('Upload stored but not registered (title cancelled).'); return }
      await api.addLibrary({ title, blob_sha256: sha256, visibility })
      setOk('Material stored and registered in the library.')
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
      <section className="hero">
        <div>
          <p className="eyebrow"><span className="live-line" />Knowledge</p>
          <h1>Offline library</h1>
          <p className="hero-copy">Materials stored on this node remain available without external internet.</p>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div><span className="section-kicker">Collection</span><h2>Materials</h2></div>
          {!demo && <label className="primary-button file-label">{busy ? 'Uploading…' : 'Upload material'}<input type="file" hidden onChange={upload} /></label>}
        </div>
        {demo && <p className="status-line">Demonstration collection — uploads are disabled in demo mode.</p>}
        <input className="search-input" placeholder="Search title, description, tags…" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="Search library" />
        {ok && <p className="status-line ok">{ok}</p>}
        {err && <p className="status-line error">{err}</p>}
        {loading && !demo && <p className="status-line">Loading library…</p>}
        {error && !demo && <p className="status-line error">{error}</p>}
        {!loading && !error && !demo && filtered.length === 0 && (
          <p className="status-line">No materials found. Upload the first file to start the collection.</p>
        )}
        <div className="library-row-list">
          {filtered.map((item) => (
            <div className="library-row" key={item.id}>
              <span className="book-icon green-cover">▤</span>
              <span>
                <b>{item.title}</b>
                <small>{item.category || 'general'} · v{item.version} · {item.visibility} · {item.available_offline ? 'available offline' : 'linked'}</small>
              </span>
              {!demo && (
                <a className="download-count" href={apiUrl(`/api/v1/blobs/${item.sha256}`)} download>
                  download
                </a>
              )}
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
