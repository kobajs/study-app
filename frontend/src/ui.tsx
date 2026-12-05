import type { ReactNode } from 'react'
import type { Schema } from './api/client'
import { stageLabel } from './labels'

export function StageBadge({ stage }: { stage: Schema<'Stage'> }) {
  return <span className={`badge stage-${stage}`}>{stageLabel[stage]}</span>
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
