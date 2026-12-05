import { useState } from 'react'
import { $api } from './api/client'
import { CatalogScreen } from './features/catalog/CatalogScreen'

type Tab = 'lesson' | 'review' | 'catalog'

const tabs: { id: Tab; label: string }[] = [
  { id: 'lesson', label: 'Lição' },
  { id: 'review', label: 'Review' },
  { id: 'catalog', label: 'Catálogo' },
]

export default function App() {
  const [tab, setTab] = useState<Tab>('catalog')
  const health = $api.useQuery('get', '/health')

  return (
    <div className="app">
      <header className="app-header">
        <h1>Study</h1>
        <span className={`status ${health.isSuccess ? 'ok' : 'down'}`}>
          {health.isPending ? '…' : health.isSuccess ? 'API ok' : 'API offline'}
        </span>
      </header>
      <main className="app-main">
        {tab === 'catalog' ? (
          <CatalogScreen />
        ) : (
          <p className="placeholder">{tabs.find((t) => t.id === tab)?.label}: em construção.</p>
        )}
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
