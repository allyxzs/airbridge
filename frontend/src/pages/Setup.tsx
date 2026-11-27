import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../services/api'

/** First-run administrator setup. Shown only while the node has zero users. */
export default function Setup() {
  const navigate = useNavigate()
  const [checking, setChecking] = useState(true)
  const [required, setRequired] = useState(false)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let alive = true
    api
      .setupStatus()
      .then((d) => {
        if (!alive) return
        setRequired(d.setup_required)
        setChecking(false)
      })
      .catch(() => {
        if (alive) {
          setError('Node unreachable. Start the AirBridge backend and reload.')
          setChecking(false)
        }
      })
    return () => {
      alive = false
    }
  }, [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (password !== confirm) {
      setError('Passwords do not match')
      return
    }
    if (password.length < 10) {
      setError('Password must be at least 10 characters')
      return
    }
    setBusy(true)
    try {
      await api.setup(username, password)
      navigate('/login', { replace: true })
    } catch (ex) {
      setError(ex instanceof Error ? ex.message : 'Setup failed')
    } finally {
      setBusy(false)
    }
  }

  if (checking) return <p className="status-line">Checking node…</p>
  if (!required) {
    return (
      <main className="login-wrap">
        <div className="login-card">
          <h1>Setup already completed</h1>
          <p className="hero-copy">This node already has an administrator. Continue to sign in.</p>
          <button className="primary-button" onClick={() => navigate('/login', { replace: true })}>Go to sign in</button>
        </div>
      </main>
    )
  }

  return (
    <main className="login-wrap">
      <form className="login-card" onSubmit={submit}>
        <span className="brand-mark" aria-hidden="true"><span /><span /><span /></span>
        <h1>Set up this node</h1>
        <p className="hero-copy">Create the first administrator account. It is stored only on this node.</p>
        <label>Administrator username
          <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" minLength={3} maxLength={64} required />
        </label>
        <label>Password (min 10 characters)
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" minLength={10} required />
        </label>
        <label>Confirm password
          <input type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="new-password" required />
        </label>
        {error && <p className="status-line error">{error}</p>}
        <button className="primary-button" disabled={busy}>{busy ? 'Creating…' : 'Create administrator'}</button>
      </form>
    </main>
  )
}
