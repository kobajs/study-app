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

export function ReviewScreen() {
  const [step, setStep] = useState<Step>({ kind: 'start' })
  const queue = $api.useQuery('get', '/reviews/queue', {}, { enabled: step.kind === 'start' })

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
        <button onClick={() => setStep({ kind: 'start' })}>Back</button>
      </div>
    )
  }

  const items = queue.data?.items ?? []
  return (
    <div className="stack">
      <h2>Review</h2>
      {queue.isPending ? (
        <p className="muted">Loading…</p>
      ) : items.length === 0 ? (
        <div className="card">
          <p>All caught up. Nothing is due for review right now.</p>
        </div>
      ) : (
        <>
          <div className="card">
            <p>
              {items.length} {items.length === 1 ? 'concept is' : 'concepts are'} due. One question each; stop
              whenever you want.
            </p>
          </div>
          <button onClick={() => queue.data && setStep({ kind: 'quiz', queue: queue.data })}>Start review</button>
        </>
      )}
      <ErrorText error={queue.error} />
    </div>
  )
}
