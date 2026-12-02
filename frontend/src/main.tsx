import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { HashRouter, Routes, Route, Navigate } from 'react-router-dom'
import { SessionProvider, useSession } from './stores/session'
import AppShell from './components/AppShell'
import Dashboard from './pages/Dashboard'
import Nodes from './pages/Nodes'
import Library from './pages/Library'
import Sync from './pages/Sync'
import Messages from './pages/Messages'
import Announcements from './pages/Announcements'
import Services from './pages/Services'
import Queues from './pages/Queues'
import Diagnostics from './pages/Diagnostics'
import Login from './pages/Login'
import Setup from './pages/Setup'
import { isDemoMode } from './demo/flags'
import DemoBanner from './demo/DemoBanner'
import './styles.css'
import { flushOffline } from './services/offline'

const appRoutes = (
  <Routes>
    <Route path="/" element={<Dashboard />} />
    <Route path="/nodes" element={<Nodes />} />
    <Route path="/library" element={<Library />} />
    <Route path="/sync" element={<Sync />} />
    <Route path="/messages" element={<Messages />} />
    <Route path="/announcements" element={<Announcements />} />
    <Route path="/services" element={<Services />} />
    <Route path="/queues" element={<Queues />} />
    <Route path="/diagnostics" element={<Diagnostics />} />
    <Route path="*" element={<Navigate to="/" replace />} />
  </Routes>
)

function Protected({ children }: { children: ReactNode }) {
  const { user, loading } = useSession()
  if (loading) return <p className="status-line">Checking session…</p>
  if (!user) return <Navigate to="/login" replace />
  return <>{children}</>
}

function Root() {
  if (isDemoMode()) {
    return (
      <SessionProvider>
        <DemoBanner />
        <AppShell>{appRoutes}</AppShell>
      </SessionProvider>
    )
  }
  return (
    <SessionProvider>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/setup" element={<Setup />} />
        <Route
          path="/*"
          element={
            <Protected>
              <AppShell>{appRoutes}</AppShell>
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
  </StrictMode>,
)

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('./sw.js').catch(() => {})
  })
}

window.addEventListener('online', () => {
  void flushOffline().catch(() => {})
})
