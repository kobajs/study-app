import { useState } from 'react'
import { $api, type Schema } from './api/client'
import { accessView, tabsFor, type Tab } from './auth/access'
import { SignOutButton } from './auth/AuthGate'
import { CatalogScreen } from './features/catalog/CatalogScreen'
import { StudyScreen } from './features/study/StudyScreen'
import { UsersScreen } from './features/users/UsersScreen'
import { ErrorText } from './ui'

export default function App() {
  const me = $api.useQuery('get', '/me')
  const view = accessView({ isPending: me.isPending, me: me.data })

  if (view === 'app' && me.data) return <Main me={me.data} />
  if (view === 'loading') return <p className="placeholder auth-loading">Loading…</p>
  return (
    <div className="app auth">
      <div className="card stack auth-card">
        <h1>Study</h1>
        {view === 'error' && <ErrorText error={me.error} />}
        {view === 'waiting' && (
          <>
            <p>Waiting for access</p>
            <p className="muted small">
              You are signed in as {me.data?.email}. The admin has to let you in before you can start; try again once
              they have.
            </p>
          </>
        )}
        {view === 'disabled' && (
          <p className="muted small">The account {me.data?.email} has been disabled. Ask the admin if this is a mistake.</p>
        )}
        <div className="row spread">
          <button onClick={() => void me.refetch()} disabled={me.isFetching}>
            {me.isFetching ? '…' : 'Try again'}
          </button>
          <SignOutButton />
        </div>
      </div>
    </div>
  )
}

function Main({ me }: { me: Schema<'User'> }) {
  const [tab, setTab] = useState<Tab>('study')
  const health = $api.useQuery('get', '/health')
  const tabs = tabsFor(me.role)

  return (
    <div className="app">
      <header className="app-header">
        <h1>Study</h1>
        <span className={`status ${health.isSuccess ? 'ok' : 'down'}`}>
          {health.isPending ? '…' : health.isSuccess ? 'API ok' : 'API offline'}
        </span>
        <SignOutButton />
      </header>
      <main className="app-main">
        {tab === 'catalog' ? <CatalogScreen /> : tab === 'users' ? <UsersScreen me={me} /> : <StudyScreen />}
      </main>
      <nav className="tabbar">
        {tabs.map((t) => (
          <button key={t.id} aria-current={tab === t.id} onClick={() => setTab(t.id)}>
            {t.label}
          </button>
        ))}
      </nav>
    </div>
  )
}
