import { useState } from 'react'
import { $api, type Schema } from '../../api/client'
import { categoryLabel } from '../../labels'
import { ErrorText, StageBadge } from '../../ui'
import { Quiz } from '../quiz/Quiz'

const categories: Schema<'Category'>[] = ['video', 'reading', 'practice']
const timeOptions = [10, 20, 30, 60]

type Step =
  | { kind: 'choose' }
  | { kind: 'outcome'; result: Schema<'LessonPickResult'>; request: Schema<'LessonPickRequest'> }
  | { kind: 'quiz'; lesson: Schema<'Lesson'>; questions: Schema<'QuestionPublic'>[] }
  | { kind: 'finished'; lesson: Schema<'Lesson'>; results: Schema<'AttemptResult'>[] }

export function LessonScreen({ onGoReview }: { onGoReview: () => void }) {
  const [category, setCategory] = useState<Schema<'Category'>>('video')
  const [minutes, setMinutes] = useState<number | undefined>()
  const [step, setStep] = useState<Step>({ kind: 'choose' })

  const pickLesson = $api.useMutation('post', '/lessons/pick')
  const complete = $api.useMutation('post', '/lessons/{id}/complete')
  const skip = $api.useMutation('post', '/lessons/{id}/skip')

  const pickWith = (request: Schema<'LessonPickRequest'>) =>
    pickLesson.mutate({ body: request }, { onSuccess: (result) => setStep({ kind: 'outcome', result, request }) })

  const finish = (lesson: Schema<'Lesson'>) =>
    complete.mutate(
      { params: { path: { id: lesson.id } } },
      {
        onSuccess: ({ questions }) =>
          setStep(questions.length > 0 ? { kind: 'quiz', lesson, questions } : { kind: 'finished', lesson, results: [] }),
      },
    )

  const restart = () => setStep({ kind: 'choose' })

  // Skipping undoes the pick's in_progress mark, so the lesson is not favored next time.
  const skipLesson = (lesson: Schema<'Lesson'>) =>
    skip.mutate({ params: { path: { id: lesson.id } } }, { onSuccess: restart })

  if (step.kind === 'quiz') {
    return (
      <div className="stack">
        <h2>Quick check: {step.lesson.concept.name}</h2>
        <Quiz
          questions={step.questions}
          sessionId={step.lesson.id}
          context="post_lesson"
          onDone={(results) => setStep({ kind: 'finished', lesson: step.lesson, results })}
        />
      </div>
    )
  }

  if (step.kind === 'finished') {
    return <Finished lesson={step.lesson} results={step.results} onAgain={restart} />
  }

  if (step.kind === 'outcome') {
    const { result, request } = step
    const lesson = result.lesson
    if (result.outcome === 'lesson' && lesson) {
      return (
        <div className="stack">
          <LessonCard lesson={lesson} />
          <button onClick={() => finish(lesson)} disabled={complete.isPending || skip.isPending}>
            Done
          </button>
          <button className="link" onClick={() => skipLesson(lesson)} disabled={complete.isPending || skip.isPending}>
            ‹ Pick something else
          </button>
          <ErrorText error={complete.error ?? skip.error} />
        </div>
      )
    }
    return (
      <div className="stack">
        <OutcomeMessage result={result} request={request} onPick={pickWith} onGoReview={onGoReview} />
        <button className="link" onClick={restart}>
          ‹ Back
        </button>
        <ErrorText error={pickLesson.error} />
      </div>
    )
  }

  return (
    <div className="stack">
      <h2>What can you do now?</h2>
      <div className="segmented" role="radiogroup" aria-label="Category">
        {categories.map((c) => (
          <button key={c} role="radio" aria-checked={category === c} onClick={() => setCategory(c)}>
            {categoryLabel[c]}
          </button>
        ))}
      </div>
      <p className="muted small">How much time? (optional)</p>
      <div className="chips" role="radiogroup" aria-label="Available time">
        <button role="radio" aria-checked={minutes === undefined} onClick={() => setMinutes(undefined)}>
          Any
        </button>
        {timeOptions.map((m) => (
          <button key={m} role="radio" aria-checked={minutes === m} onClick={() => setMinutes(m)}>
            {m} min
          </button>
        ))}
      </div>
      <button onClick={() => pickWith({ category, minutes })} disabled={pickLesson.isPending}>
        Give me a lesson
      </button>
      <ErrorText error={pickLesson.error} />
    </div>
  )
}

function LessonCard({ lesson }: { lesson: Schema<'Lesson'> }) {
  const { concept, resource: cr } = lesson
  const minutes = cr.minutes ?? cr.resource.minutes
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
        <p className="muted small">{[cr.segment, minutes && `${minutes} min`].filter(Boolean).join(' · ')}</p>
      </div>
    </div>
  )
}

function OutcomeMessage({
  result,
  request,
  onPick,
  onGoReview,
}: {
  result: Schema<'LessonPickResult'>
  request: Schema<'LessonPickRequest'>
  onPick: (r: Schema<'LessonPickRequest'>) => void
  onGoReview: () => void
}) {
  const label = categoryLabel[request.category].toLowerCase()
  const time = request.minutes ? ` in ${request.minutes} min` : ''
  switch (result.outcome) {
    case 'suggest_categories':
      return (
        <div className="card stack">
          <p>
            No {label}
            {time} right now. How about:
          </p>
          {result.alternatives?.map((a) => (
            <button key={a.category} onClick={() => onPick({ ...request, category: a.category })}>
              {categoryLabel[a.category]} ({a.count})
            </button>
          ))}
        </div>
      )
    case 'review_first':
      return (
        <div className="card stack">
          <p>
            You have {result.review_queue_size} concepts waiting for review. Clear some before starting new ones.
          </p>
          <button onClick={onGoReview}>Go to review</button>
        </div>
      )
    case 'suggest_review':
      return (
        <div className="card stack">
          <p>
            Nothing new to learn{time}, but {result.review_queue_size} concepts are due for review.
          </p>
          <button onClick={onGoReview}>Go to review</button>
        </div>
      )
    default:
      return request.minutes ? (
        <div className="card stack">
          <p>Nothing fits in {request.minutes} min right now.</p>
          <button onClick={() => onPick({ ...request, minutes: undefined })}>Any length</button>
        </div>
      ) : (
        <div className="card">
          <p>Nothing to study right now. Add concepts and resources in the Catalog.</p>
        </div>
      )
  }
}

function Finished({
  lesson,
  results,
  onAgain,
}: {
  lesson: Schema<'Lesson'>
  results: Schema<'AttemptResult'>[]
  onAgain: () => void
}) {
  const right = results.filter((r) => r.correct).length
  const concept = results.at(-1)?.concept
  return (
    <div className="stack">
      <div className="card stack">
        <h2>Lesson done: {lesson.concept.name}</h2>
        {results.length === 0 ? (
          <p>No questions for this concept yet, so it went straight into your reviews.</p>
        ) : (
          <p>
            {right} of {results.length} right.{' '}
            {right === results.length
              ? 'It is now in your reviews.'
              : 'It is in your reviews and will come back soon.'}
          </p>
        )}
        {concept && (
          <p className="row small">
            Stage: <StageBadge stage={concept.stage} />
          </p>
        )}
      </div>
      <button onClick={onAgain}>Another lesson</button>
    </div>
  )
}
