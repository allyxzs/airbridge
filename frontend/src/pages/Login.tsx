import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { useSession } from '../stores/session'

export default function Login() {
  const { signIn, user, loading } = useSession()
  const navigate = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await signIn(username, password)
      navigate('/', { replace: true })
    } catch {
      setError('Sign-in failed. Check your credentials and the node availability.')
    } finally {
      setBusy(false)
    }
  }

  if (!loading && user) return <Navigate to="/" replace />
  return (
    <main className="login-wrap">
      <form className="login-card" onSubmit={submit}>
        <span className="brand-mark" aria-hidden="true"><span /><span /><span /></span>
        <h1>Sign in to this node</h1>
        <p className="hero-copy">Accounts are stored locally on the AirBridge node.</p>
        <label>Username<input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required /></label>
        <label>Password<input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required /></label>
        {error && <p className="status-line error" role="alert">{error}</p>}
        <button className="primary-button" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
      </form>
    </main>
  )
}
