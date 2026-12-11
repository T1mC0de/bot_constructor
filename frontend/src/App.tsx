import { useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import OrdersList from './OrdersList.tsx'
import SurveyEditor from './SurveyEditor.tsx'

const tabs = [
  { id: 'survey', label: 'Анкета' },
  { id: 'orders', label: 'Заявки' },
] as const

type Tab = (typeof tabs)[number]['id']

export default function App() {
  const [tab, setTab] = useState<Tab>('survey')
  const [focusedTab, setFocusedTab] = useState<Tab>('survey')
  const tabButtons = useRef<Partial<Record<Tab, HTMLButtonElement>>>({})

  function handleTabKey(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    let next: number
    switch (event.key) {
      case 'ArrowLeft':
        next = (index + tabs.length - 1) % tabs.length
        break
      case 'ArrowRight':
        next = (index + 1) % tabs.length
        break
      case 'Home':
        next = 0
        break
      case 'End':
        next = tabs.length - 1
        break
      default:
        return
    }
    event.preventDefault()
    tabButtons.current[tabs[next].id]?.focus()
  }

  return (
    <div className="app">
      <header className="app-header">
        <h1 className="brand-wordmark">Конструктор ботов</h1>
        <nav
          className="tabs"
          role="tablist"
          aria-label="Разделы"
          onBlur={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget)) setFocusedTab(tab)
          }}
        >
          {tabs.map((t, index) => (
            <button
              key={t.id}
              id={`tab-${t.id}`}
              type="button"
              role="tab"
              aria-selected={tab === t.id}
              aria-controls={`panel-${t.id}`}
              tabIndex={focusedTab === t.id ? 0 : -1}
              ref={(button) => {
                if (button !== null) tabButtons.current[t.id] = button
              }}
              onFocus={() => setFocusedTab(t.id)}
              onKeyDown={(event) => handleTabKey(event, index)}
              onClick={() => setTab(t.id)}
            >
              {t.label}
            </button>
          ))}
        </nav>
      </header>

      {/* The editor stays mounted so unsaved changes survive a look at the
          orders; the orders are loaded again each time their tab is opened. */}
      <main id="panel-survey" role="tabpanel" aria-labelledby="tab-survey" hidden={tab !== 'survey'}>
        <SurveyEditor />
      </main>
      <main id="panel-orders" role="tabpanel" aria-labelledby="tab-orders" hidden={tab !== 'orders'}>
        {tab === 'orders' && <OrdersList />}
      </main>
    </div>
  )
}
