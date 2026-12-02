import { useState } from 'react'
import { NavLink } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useSession } from '../stores/session'
import { isDemoMode } from '../demo/flags'
import { useConnection } from '../hooks/useConnection'

const nav = [
  { to: '/', label: 'Overview' },
  { to: '/nodes', label: 'Nodes' },
  { to: '/library', label: 'Library' },
  { to: '/sync', label: 'Sync center' },
  { to: '/messages', label: 'Messages' },
  { to: '/announcements', label: 'Announcements' },
  { to: '/services', label: 'Services' },
  { to: '/queues', label: 'Queues' },
  { to: '/diagnostics', label: 'Diagnostics' },
]

export default function AppShell({ children }: { children: ReactNode }) {
  const { user, signOut } = useSession()
  const [menuOpen, setMenuOpen] = useState(false)
  const online = useConnection()
  const demo = isDemoMode()

  return (
    <div className="app-shell">
      <aside className={`sidebar${menuOpen ? ' open' : ''}`}>
        <a className="brand" href="./">
          <span className="brand-mark" aria-hidden="true"><span /><span /><span /></span>
          <span><strong>airbridge</strong><small>community network</small></span>
        </a>
        <div className="sidebar-rule" />
        <nav aria-label="Primary">
          {nav.map((l) => (
            <NavLink key={l.to} to={l.to} end={l.to === '/'} className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`} onClick={() => setMenuOpen(false)}>
              {l.label}
            </NavLink>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className={`sync-status ${online ? '' : 'offline'}`}>
            <span className="pulse-dot" />
            <span><b>{demo ? 'Demo mode' : online ? 'Node reachable' : 'Node offline'}</b><small>{demo ? 'illustrative data only' : online ? 'local API responding' : 'queued actions flush on return'}</small></span>
          </div>
          {user && (
            <div className="profile">
              <span className="avatar">{user.username.slice(0, 2).toUpperCase()}</span>
              <span><b>{user.username}</b><small>{user.role}</small></span>
              <button className="text-button" onClick={() => void signOut()}>Sign out</button>
            </div>
          )}
        </div>
      </aside>
      <button className="mobile-menu" aria-label="Toggle navigation" aria-expanded={menuOpen} onClick={() => setMenuOpen((o) => !o)}>☰</button>
      <main className="main-content">{children}</main>
    </div>
  )
}
