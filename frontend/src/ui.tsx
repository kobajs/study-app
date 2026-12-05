import type { ReactNode } from 'react'
import type { Schema } from './api/client'
import { dueLabel } from './due'
import { stageLabel } from './labels'

export function StageBadge({ stage }: { stage: Schema<'Stage'> }) {
  return <span className={`badge stage-${stage}`}>{stageLabel[stage]}</span>
}

/** Time until the next review, with the exact date on hover. Nothing when not scheduled. */
export function DueText({ due }: { due?: string | null }) {
  const label = dueLabel(due)
  if (!label || !due) return null
  const overdue = label === 'review due'
  return (
    <span className={`due small ${overdue ? 'due-now' : 'muted'}`} title={new Date(due).toLocaleString()}>
      {label}
    </span>
  )
}

/** Shows the message of the Problem returned by the API (or of a network error). */
export function ErrorText({ error }: { error: unknown }) {
  if (!error) return null
  const msg =
    typeof error === 'object' && error && 'message' in error ? String(error.message) : 'Something went wrong'
  return <p className="error">{msg}</p>
}

export function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="section">
      <div className="section-head">
        <h3>{title}</h3>
        {action}
      </div>
      {children}
    </section>
  )
}
