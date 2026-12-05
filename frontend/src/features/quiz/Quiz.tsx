import { useState } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText, StageBadge } from '../../ui'

type Props = {
  questions: Schema<'QuestionPublic'>[]
  sessionId: number
  context: Schema<'AttemptContext'>
  /** Shows a "Stop here" button that ends the quiz early. */
  canStop?: boolean
  /** Called after the last question (or on stop), with every attempt result so far. */
  onDone: (results: Schema<'AttemptResult'>[]) => void
}

/** Asks the questions one at a time and grades each answer on the server. */
export function Quiz({ questions, sessionId, context, canStop, onDone }: Props) {
  const [index, setIndex] = useState(0)
  const [results, setResults] = useState<Schema<'AttemptResult'>[]>([])
  const q = questions[index]
  const result = results[index]

  const next = () => {
    if (index + 1 < questions.length) setIndex(index + 1)
    else onDone(results)
  }

  return (
    <div className="stack">
      <p className="muted small">
        Question {index + 1} of {questions.length}
      </p>
      <QuestionCard
        key={q.id}
        question={q}
        result={result}
        sessionId={sessionId}
        context={context}
        onAnswered={(r) => setResults([...results, r])}
      />
      {result && (
        <button onClick={next}>{index + 1 < questions.length ? 'Next question' : 'Finish'}</button>
      )}
      {canStop && index + 1 < questions.length && (
        <button className="link" onClick={() => onDone(results)}>
          Stop here
        </button>
      )}
    </div>
  )
}

function QuestionCard({
  question,
  result,
  sessionId,
  context,
  onAnswered,
}: {
  question: Schema<'QuestionPublic'>
  result?: Schema<'AttemptResult'>
  sessionId: number
  context: Schema<'AttemptContext'>
  onAnswered: (r: Schema<'AttemptResult'>) => void
}) {
  const [selected, setSelected] = useState<number[]>([])
  const attempt = $api.useMutation('post', '/attempts', { onSuccess: onAnswered })
  const multi = question.format === 'multi'

  const toggle = (i: number) =>
    setSelected(multi ? (selected.includes(i) ? selected.filter((s) => s !== i) : [...selected, i]) : [i])

  const optionClass = (i: number) => {
    if (!result) return selected.includes(i) ? 'option selected' : 'option'
    if (result.correct_options.includes(i)) return 'option right'
    return selected.includes(i) ? 'option wrong' : 'option'
  }

  return (
    <div className="card stack">
      <p className="prompt">{question.prompt}</p>
      {multi && <p className="muted small">Select all that apply.</p>}
      <div className="stack options-list" role={multi ? 'group' : 'radiogroup'}>
        {question.options.map((o, i) => (
          <button
            key={i}
            className={optionClass(i)}
            role={multi ? 'checkbox' : 'radio'}
            aria-checked={selected.includes(i)}
            disabled={!!result}
            onClick={() => toggle(i)}
          >
            {o}
          </button>
        ))}
      </div>
      {!result ? (
        <button
          disabled={selected.length === 0 || attempt.isPending}
          onClick={() =>
            attempt.mutate({ body: { question_id: question.id, session_id: sessionId, context, selected } })
          }
        >
          Check
        </button>
      ) : (
        <div className={`feedback ${result.correct ? 'right' : 'wrong'}`}>
          <strong>{result.correct ? 'Right!' : 'Not quite.'}</strong>
          {result.explanation && <p>{result.explanation}</p>}
          <p className="small row">
            {result.concept.name}: <StageBadge stage={result.concept.stage} />
          </p>
        </div>
      )}
      <ErrorText error={attempt.error} />
    </div>
  )
}
