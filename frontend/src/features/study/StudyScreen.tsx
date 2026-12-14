import { useState } from 'react'
import { $api, type Schema } from '../../api/client'
import { categoryLabel } from '../../labels'
import { ErrorText, StageBadge } from '../../ui'
import { StarterOffer } from '../catalog/StarterOffer'
import { Quiz } from '../quiz/Quiz'
import { ReviewScreen } from '../review/ReviewScreen'
import { type CardModel, type StudyMode, nextExclude, resourceHint, resourceMeta, studyCards } from './cards'

type Pick = { mode: StudyMode; result: Schema<'ConceptPickResult'>; exclude: number[]; wrapped: boolean }

type Step =
  | { kind: 'home' }
  | { kind: 'pick'; pick: Pick }
  | { kind: 'lesson'; lesson: Schema<'Lesson'>; from: Pick }
  | { kind: 'quiz'; lesson: Schema<'Lesson'>; questions: Schema<'QuestionPublic'>[] }
  | { kind: 'finished'; lesson: Schema<'Lesson'>; results: Schema<'AttemptResult'>[]; followUp: boolean }
  | { kind: 'review' }

/** The Study tab: Learn, Practice and Review cards, and the flows they start. */
export function StudyScreen() {
  const [step, setStep] = useState<Step>({ kind: 'home' })
  const home = () => setStep({ kind: 'home' })

  const pickConcept = $api.useMutation('post', '/concepts:pick')
  const start = $api.useMutation('post', '/lessons')
  const complete = $api.useMutation('post', '/lessons/{id}/complete')
  const skip = $api.useMutation('post', '/lessons/{id}/skip')

  const pick = (mode: StudyMode, exclude: number[] = []) =>
    pickConcept.mutate(
      { body: { mode, exclude } },
      {
        onSuccess: (result) => {
          const next = result.concept ? nextExclude(exclude, result.concept.id) : { exclude, wrapped: false }
          setStep({ kind: 'pick', pick: { mode, result, ...next } })
        },
      },
    )

  const startLesson = (from: Pick, resource: Schema<'ConceptResource'>) =>
    start.mutate(
      { body: { concept_id: resource.concept_id, resource_id: resource.resource.id } },
      { onSuccess: (lesson) => setStep({ kind: 'lesson', lesson, from }) },
    )

  const finish = (lesson: Schema<'Lesson'>) =>
    complete.mutate(
      { params: { path: { id: lesson.id } } },
      {
        onSuccess: ({ questions, follow_up }) =>
          setStep(
            questions.length > 0
              ? { kind: 'quiz', lesson, questions }
              : { kind: 'finished', lesson, results: [], followUp: follow_up ?? false },
          ),
      },
    )

  // Skipping undoes the in_progress mark, so the resource is not favored next time.
  const backToPick = (lesson: Schema<'Lesson'>, from: Pick) =>
    skip.mutate({ params: { path: { id: lesson.id } } }, { onSuccess: () => setStep({ kind: 'pick', pick: from }) })

  switch (step.kind) {
    case 'review':
      return <ReviewScreen onExit={home} />

    case 'quiz':
      return (
        <div className="stack">
          <h2>Quick check: {step.lesson.concept.name}</h2>
          <Quiz
            questions={step.questions}
            sessionId={step.lesson.id}
            context="post_lesson"
            onDone={(results) => setStep({ kind: 'finished', lesson: step.lesson, results, followUp: false })}
          />
        </div>
      )

    case 'finished':
      return <Finished {...step} onBack={home} />

    case 'lesson': {
      const busy = complete.isPending || skip.isPending
      return (
        <div className="stack">
          <LessonCard lesson={step.lesson} />
          <button onClick={() => finish(step.lesson)} disabled={busy}>
            Done
          </button>
          <button className="link back" onClick={() => backToPick(step.lesson, step.from)} disabled={busy}>
            ‹ Choose another resource
          </button>
          <ErrorText error={complete.error ?? skip.error} />
        </div>
      )
    }

    case 'pick':
      return (
        <PickView
          pick={step.pick}
          busy={pickConcept.isPending || start.isPending}
          error={pickConcept.error ?? start.error}
          onStart={(r) => startLesson(step.pick, r)}
          onSomethingElse={(id) => pick(step.pick.mode, [...step.pick.exclude, id])}
          onReview={() => setStep({ kind: 'review' })}
          onBack={home}
        />
      )

    case 'home':
      return (
        <Home
          busy={pickConcept.isPending}
          error={pickConcept.error}
          onOpen={(id) => (id === 'review' ? setStep({ kind: 'review' }) : pick(id))}
        />
      )
  }
}

function Home({ busy, error, onOpen }: { busy: boolean; error: unknown; onOpen: (id: CardModel['id']) => void }) {
  const summary = $api.useQuery('get', '/study/summary')
  const concepts = $api.useQuery('get', '/concepts')
  if (summary.isPending) return <p className="muted">Loading…</p>
  if (!summary.data) return <ErrorText error={summary.error} />
  const cards = studyCards(summary.data)
  const nothing = cards.every((c) => c.count === 0)
  return (
    <div className="stack">
      {cards.map((c) => (
        <button key={c.id} className="study-card" disabled={busy || c.disabled} onClick={() => onOpen(c.id)}>
          <span className="study-card-title">{c.title}</span>
          <span className="study-card-count">{c.count}</span>
          <span className="study-card-detail">{c.detail}</span>
          {c.note && <span className="study-card-note">{c.note}</span>}
        </button>
      ))}
      {nothing && concepts.data?.length === 0 && <StarterOffer />}
      {nothing && <p className="muted small">Add concepts and resources in the Catalog to get started.</p>}
      <ErrorText error={error} />
    </div>
  )
}

function PickView({
  pick,
  busy,
  error,
  onStart,
  onSomethingElse,
  onReview,
  onBack,
}: {
  pick: Pick
  busy: boolean
  error: unknown
  onStart: (r: Schema<'ConceptResource'>) => void
  onSomethingElse: (conceptId: number) => void
  onReview: () => void
  onBack: () => void
}) {
  const { result } = pick
  const back = (
    <button className="link back" onClick={onBack}>
      ‹ Back
    </button>
  )
  if (result.outcome === 'review_first') {
    return (
      <div className="stack">
        <div className="card stack">
          <p>
            You have {result.review_queue_size} concepts waiting for review. Clear some before starting new ones.
          </p>
          <button onClick={onReview}>Go to review</button>
        </div>
        {back}
      </div>
    )
  }
  const concept = result.concept
  if (result.outcome !== 'concept' || !concept) {
    return (
      <div className="stack">
        <div className="card">
          <p>{pick.mode === 'practice' ? 'Nothing to practice right now.' : 'Nothing new to learn right now.'}</p>
        </div>
        {back}
      </div>
    )
  }
  const resources = result.resources ?? []
  return (
    <div className="stack">
      <div className="card stack">
        <div className="row spread">
          <span className="muted small">{pick.mode === 'practice' ? 'Practice' : 'Learn'}</span>
          <StageBadge stage={concept.stage} />
        </div>
        <h2>{concept.name}</h2>
        {concept.description && <p className="muted">{concept.description}</p>}
      </div>
      <p className="muted small">Choose a resource to start:</p>
      <ul className="plain stack">
        {resources.map((r) => {
          const hint = resourceHint(r, resources)
          const meta = resourceMeta(r)
          return (
            <li key={r.resource.id}>
              <button className="resource-choice" disabled={busy} onClick={() => onStart(r)}>
                <span className="row">
                  <span className="tag">{categoryLabel[r.resource.kind]}</span>
                  {r.progress === 'in_progress' && <span className="tag">in progress</span>}
                </span>
                <span className="resource-choice-title">{r.resource.title}</span>
                {(meta || hint) && <span className="muted small">{[meta, hint].filter(Boolean).join(' · ')}</span>}
              </button>
            </li>
          )
        })}
      </ul>
      {pick.wrapped && <p className="muted small">You have seen them all, so the picks start over.</p>}
      <button className="secondary" disabled={busy} onClick={() => onSomethingElse(concept.id)}>
        Something else
      </button>
      {back}
      <ErrorText error={error} />
    </div>
  )
}

function LessonCard({ lesson }: { lesson: Schema<'Lesson'> }) {
  const { concept, resource: cr } = lesson
  const meta = resourceMeta(cr)
  return (
    <div className="card stack">
      <div className="row spread">
        <span className="muted small">Concept</span>
        <StageBadge stage={concept.stage} />
      </div>
      <h2>{concept.name}</h2>
      {concept.description && <p className="muted">{concept.description}</p>}
      <div className="lesson-resource">
        <span className="tag">{categoryLabel[cr.resource.kind]}</span>
        <h3>
          {cr.resource.url ? (
            <a href={cr.resource.url} target="_blank" rel="noreferrer">
              {cr.resource.title} ↗
            </a>
          ) : (
            cr.resource.title
          )}
        </h3>
        {meta && <p className="muted small">{meta}</p>}
      </div>
    </div>
  )
}

function Finished({
  lesson,
  results,
  followUp,
  onBack,
}: {
  lesson: Schema<'Lesson'>
  results: Schema<'AttemptResult'>[]
  followUp: boolean
  onBack: () => void
}) {
  const right = results.filter((r) => r.correct).length
  const concept = results.at(-1)?.concept
  const what = categoryLabel[lesson.resource.resource.kind]
  return (
    <div className="stack">
      <div className="card stack">
        <h2>
          {what} done: {lesson.concept.name}
        </h2>
        {followUp ? (
          <p>This concept was already in your reviews, so its schedule did not change.</p>
        ) : results.length === 0 ? (
          <p>No questions for this concept yet, so it went straight into your reviews.</p>
        ) : (
          <p>
            {right} of {results.length} right.{' '}
            {right === results.length ? 'It is now in your reviews.' : 'It is in your reviews and will come back soon.'}
          </p>
        )}
        {concept && (
          <p className="row small">
            Stage: <StageBadge stage={concept.stage} />
          </p>
        )}
      </div>
      <button onClick={onBack}>Back to Study</button>
    </div>
  )
}
