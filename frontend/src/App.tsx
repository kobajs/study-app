import { useState } from 'react'
import { $api } from './api/client'
import { CatalogScreen } from './features/catalog/CatalogScreen'
import { LessonScreen } from './features/lesson/LessonScreen'

type Tab = 'lesson' | 'review' | 'catalog'

const tabs: { id: Tab; label: string }[] = [
  { id: 'lesson', label: 'Lesson' },
  { id: 'review', label: 'Review' },
  { id: 'catalog', label: 'Catalog' },
]

export default function App() {
  const [tab, setTab] = useState<Tab>('lesson')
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
        ) : tab === 'lesson' ? (
          <LessonScreen onGoReview={() => setTab('review')} />
        ) : (
          <p className="placeholder">{tabs.find((t) => t.id === tab)?.label}: coming soon.</p>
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
