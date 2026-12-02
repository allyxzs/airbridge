import { useCallback, useEffect, useState } from 'react'
import { isDemoMode } from '../demo/flags'

type Check = { id: string; title: string; path: string; state: 'checking' | 'ok' | 'error'; detail: string; latency?: number }

const initial: Check[] = [
  { id: 'health', title: 'Node health', path: '/healthz', state: 'checking', detail: 'Waiting for check…' },
  { id: 'ready', title: 'Database readiness', path: '/readyz', state: 'checking', detail: 'Waiting for check…' },
]

export default function Diagnostics() {
  const demo = isDemoMode()
  const [checks, setChecks] = useState<Check[]>(initial)
  const [running, setRunning] = useState(false)
  const [checkedAt, setCheckedAt] = useState<string | null>(null)
  const [message, setMessage] = useState('')

  const refresh = useCallback(async () => {
    if (demo) return
    setRunning(true)
    setChecks(initial)
    const results = await Promise.all(initial.map(async (check): Promise<Check> => {
      const controller = new AbortController()
      const timeout = window.setTimeout(() => controller.abort(), 5000)
      const start = performance.now()
      try {
        const response = await fetch(check.path, { credentials: 'include', cache: 'no-store', signal: controller.signal })
        const elapsed = Math.round(performance.now() - start)
        const body = await response.json().catch(() => ({})) as { status?: string; version?: string }
        if (!response.ok) return { ...check, state: 'error', latency: elapsed, detail: `HTTP ${response.status}` }
        const detail = check.id === 'health'
          ? `Node ${body.status ?? 'responding'}${body.version ? ` · v${body.version}` : ''}`
          : `Database ${body.status ?? 'ready'}`
        return { ...check, state: 'ok', latency: elapsed, detail }
      } catch (error) {
        const detail = error instanceof Error && error.name === 'AbortError' ? 'Timed out after 5 seconds' : 'Node could not be reached'
        return { ...check, state: 'error', detail }
      } finally {
        window.clearTimeout(timeout)
      }
    }))
    setChecks(results)
    setCheckedAt(new Date().toLocaleString())
    setRunning(false)
  }, [demo])

  useEffect(() => {
    if (demo) return
    void refresh()
    const timer = window.setInterval(() => void refresh(), 30000)
    return () => window.clearInterval(timer)
  }, [demo, refresh])

  const copyReport = async () => {
    const report = [
      'AirBridge node diagnostics',
      `Browser online: ${navigator.onLine ? 'yes' : 'no'}`,
      `Service worker active: ${Boolean(navigator.serviceWorker?.controller) ? 'yes' : 'no'}`,
      `Checked at: ${checkedAt ?? 'not checked'}`,
      ...checks.map((check) => `${check.title}: ${check.state} — ${check.detail}${check.latency === undefined ? '' : ` (${check.latency} ms)`}`),
    ].join('\n')
    try {
      await navigator.clipboard.writeText(report)
      setMessage('Diagnostic report copied.')
    } catch {
      setMessage('Clipboard access is unavailable in this browser.')
    }
  }

  return (
    <>
      <section className="hero">
        <div><p className="eyebrow"><span className="live-line" />Operations</p><h1>Node diagnostics</h1><p className="hero-copy">Check browser connectivity, API health and database readiness. Copy a concise report when troubleshooting a node.</p></div>
        <div className="hero-aside"><span className="weather-icon">⌁</span><span>{navigator.onLine ? 'Browser online' : 'Browser offline'}</span><small>{checkedAt ? `Last check · ${checkedAt}` : 'Checks refresh every 30 seconds'}</small></div>
      </section>
      {demo ? <section className="panel"><p className="status-line">Diagnostics are not connected in demonstration mode. The displayed application data is illustrative.</p></section> : (
        <section className="panel">
          <div className="panel-heading"><div><span className="section-kicker">Live checks</span><h2>Node and storage</h2></div><button className="primary-button" onClick={() => void refresh()} disabled={running}>{running ? 'Checking…' : 'Run checks'}</button></div>
          <div className="diagnostic-grid">
            {checks.map((check) => <article className="diagnostic-card" key={check.id}>
              <h3>{check.title}</h3><p>{check.path}{check.latency === undefined ? '' : ` · ${check.latency} ms`}</p>
              <span className={`diagnostic-state ${check.state === 'ok' ? 'ok' : check.state === 'error' ? 'bad' : 'wait'}`}>{check.state === 'ok' ? 'Healthy' : check.state === 'error' ? 'Needs attention' : 'Checking'}</span>
              <p>{check.detail}</p>
            </article>)}
            <article className="diagnostic-card"><h3>Browser connection</h3><p>navigator.onLine</p><span className={`diagnostic-state ${navigator.onLine ? 'ok' : 'bad'}`}>{navigator.onLine ? 'Online' : 'Offline'}</span><p>Browser network status</p></article>
            <article className="diagnostic-card"><h3>Offline app shell</h3><p>Service worker</p><span className={`diagnostic-state ${navigator.serviceWorker?.controller ? 'ok' : 'wait'}`}>{navigator.serviceWorker?.controller ? 'Active' : 'Not controlling this page'}</span><p>Controls cached static app files only.</p></article>
          </div>
          <div className="panel-heading" style={{ marginTop: 18, marginBottom: 0 }}><p className="status-line" aria-live="polite">{message || (checkedAt ? `Last checked ${checkedAt}` : 'Waiting for first check…')}</p><button className="text-button" onClick={() => void copyReport()}>Copy report</button></div>
        </section>
      )}
    </>
  )
}
