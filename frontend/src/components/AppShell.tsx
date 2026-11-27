import { NavLink } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useSession } from '../stores/session'
import { isDemoMode } from '../demo/flags'

const links = [
  { to: '/', label: 'Overview' },
  { to: '/nodes', label: 'Nodes' },
  { to: '/library', label: 'Library' },
  { to: '/sync', label: 'Sync center' },
]

export default function AppShell({ children }: { children: ReactNode }) {
  const { user, signOut } = useSession()
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="./">
          <span className="brand-mark"><span /><span /><span /></span>
          <span><strong>airbridge</strong><small>community network</small></span>
        </a>
        <div className="sidebar-rule" />
        <nav>
          {links.map((l) => (
            <NavLink key={l.to} to={l.to} className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}>
              {l.label}
            </NavLink>
          ))}
        </nav>
        <div className="sidebar-bottom">
          {user && !isDemoMode() && (
            <div className="profile">
              <span className="avatar">{user.username.slice(0, 2).toUpperCase()}</span>
              <span><b>{user.username}</b><small>{user.role}</small></span>
              <button className="text-button" onClick={() => void signOut()}>Sign out</button>
            </div>
          )}
        </div>
      </aside>
      <main className="main-content">{children}</main>
    </div>
  )
}
