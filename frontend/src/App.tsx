import { useState } from 'react'
import { $api } from './api/client'
import { SignOutButton } from './auth/AuthGate'
import { CatalogScreen } from './features/catalog/CatalogScreen'
import { StudyScreen } from './features/study/StudyScreen'

type Tab = 'study' | 'catalog'

const tabs: { id: Tab; label: string }[] = [
  { id: 'study', label: 'Study' },
  { id: 'catalog', label: 'Catalog' },
]

export default function App() {
  const [tab, setTab] = useState<Tab>('study')
  const health = $api.useQuery('get', '/health')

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
        {tab === 'catalog' ? <CatalogScreen /> : <StudyScreen />}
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
