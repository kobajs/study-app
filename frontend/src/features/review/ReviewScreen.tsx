import { useState } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText, StageBadge } from '../../ui'
import { Quiz } from '../quiz/Quiz'
import { summarize } from './summary'

type Step =
  | { kind: 'start' }
  // The queue is copied when the review starts: answers refetch it, and the
  // quiz must not change under the user.
  | { kind: 'quiz'; queue: Schema<'ReviewQueue'> }
  | { kind: 'finished'; results: Schema<'AttemptResult'>[] }

/** Opened from the Review card: starts right away when something is due. */
export function ReviewScreen({ onExit }: { onExit: () => void }) {
  const [step, setStep] = useState<Step>({ kind: 'start' })
  const queue = $api.useQuery('get', '/reviews/queue', {}, { enabled: step.kind === 'start' })
  const items = queue.data?.items ?? []

  // Fresh data only (not a cached queue), so answered concepts are not asked again.
  const ready = step.kind === 'start' && !queue.isFetching && queue.data && items.length > 0
  // Adjusting state during render (not in an effect) starts the quiz without a flash.
  if (ready && queue.data) setStep({ kind: 'quiz', queue: queue.data })

  if (step.kind === 'quiz') {
    return (
      <div className="stack">
        <h2>Review</h2>
        <Quiz
          key={step.queue.session_id}
          questions={step.queue.items.map((i) => i.question)}
          sessionId={step.queue.session_id}
          context="review"
          canStop
          onDone={(results) => setStep({ kind: 'finished', results })}
        />
      </div>
    )
  }

  if (step.kind === 'finished') {
    const { right, total, concepts } = summarize(step.results)
    return (
      <div className="stack">
        <div className="card stack">
          <h2>Review done</h2>
          <p>{total === 0 ? 'You stopped before answering.' : `${right} of ${total} right.`}</p>
          {concepts.length > 0 && (
            <ul className="plain stack">
              {concepts.map((c) => (
                <li key={c.id} className="row spread">
                  {c.name} <StageBadge stage={c.stage} />
                </li>
              ))}
            </ul>
          )}
        </div>
        <button onClick={onExit}>Back to Study</button>
      </div>
    )
  }

  return (
    <div className="stack">
      <h2>Review</h2>
      {queue.isFetching || ready ? (
        <p className="muted">Loading…</p>
      ) : (
        items.length === 0 &&
        !queue.error && (
          <div className="card">
            <p>All caught up. Nothing is due for review right now.</p>
          </div>
        )
      )}
      <button className="link back" onClick={onExit}>
        ‹ Back
      </button>
      <ErrorText error={queue.error} />
    </div>
  )
}
