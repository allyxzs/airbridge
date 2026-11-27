import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { HashRouter, Routes, Route, Navigate } from 'react-router-dom'
import { SessionProvider, useSession } from './stores/session'
import AppShell from './components/AppShell'
import Dashboard from './pages/Dashboard'
import Nodes from './pages/Nodes'
import Library from './pages/Library'
import Sync from './pages/Sync'
import Login from './pages/Login'
import { isDemoMode } from './demo/flags'
import DemoBanner from './demo/DemoBanner'
import './styles.css'

function Protected({ children }: { children: ReactNode }) {
  const { user, loading } = useSession()
  if (loading) return <p className="status-line">Checking session…</p>
  if (!user) return <Navigate to="/login" replace />
  return <>{children}</>
}

function Root() {
  if (isDemoMode()) {
    return (
      <>
        <DemoBanner />
        <AppShell>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/nodes" element={<Nodes />} />
            <Route path="/library" element={<Library />} />
            <Route path="/sync" element={<Sync />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </AppShell>
      </>
    )
  }
  return (
    <SessionProvider>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          path="/*"
          element={
            <Protected>
              <AppShell>
                <Routes>
                  <Route path="/" element={<Dashboard />} />
                  <Route path="/nodes" element={<Nodes />} />
                  <Route path="/library" element={<Library />} />
                  <Route path="/sync" element={<Sync />} />
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
              </AppShell>
            </Protected>
          }
        />
      </Routes>
    </SessionProvider>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <HashRouter>
      <Root />
    </HashRouter>
  </StrictMode>
)

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => navigator.serviceWorker.register('./sw.js').catch(() => {}))
}

window.addEventListener('online', () => {
  import('./services/offline').then((m) => m.flushOffline()).catch(() => {})
})
