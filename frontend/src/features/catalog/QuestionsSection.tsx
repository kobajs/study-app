import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText, Section } from '../../ui'
import { buildChoices } from './questionDraft'

const statusLabel: Record<Schema<'QuestionStatus'>, string> = {
  suggested: 'suggested',
  active: 'active',
  rejected: 'rejected',
}

export function QuestionsSection({ conceptId }: { conceptId: number }) {
  const questions = $api.useQuery('get', '/concepts/{id}/questions', { params: { path: { id: conceptId } } })
  const update = $api.useMutation('patch', '/questions/{id}')
  const del = $api.useMutation('delete', '/questions/{id}')
  const generate = $api.useMutation('post', '/concepts/{id}/questions:generate')
  const [adding, setAdding] = useState(false)

  const setStatus = (id: number, status: Schema<'QuestionStatus'>) =>
    update.mutate({ params: { path: { id } }, body: { status } })

  const list = (questions.data ?? []).filter((q) => q.status !== 'rejected')

  return (
    <Section
      title="Questions"
      action={
        !adding && (
          <div className="row">
            <button
              className="link"
              disabled={generate.isPending}
              onClick={() => generate.mutate({ params: { path: { id: conceptId } }, body: {} })}
            >
              {generate.isPending ? 'asking the AI…' : '+ suggest with AI'}
            </button>
            <button className="link" onClick={() => setAdding(true)}>+ write</button>
          </div>
        )
      }
    >
      {generate.isSuccess && (
        <p className="muted small">
          {generate.data.length} suggested. Approve the good ones; only active questions are asked.
        </p>
      )}
      {questions.isSuccess && list.length === 0 && !adding && (
        <p className="muted small">No active questions: there will be no quiz for this concept after the lesson.</p>
      )}
      <ul className="list">
        {list.map((q) => (
          <li key={q.id} className={`question ${q.status}`}>
            <div className="row spread">
              <span className="small muted">{q.level} · {q.format === 'multi' ? 'multiple correct' : 'one correct'}</span>
              <span className={`badge q-${q.status}`}>{statusLabel[q.status]}</span>
            </div>
            <p>{q.prompt}</p>
            <ol className="options">
              {q.options.map((o, i) => (
                <li key={i} className={q.correct_options.includes(i) ? 'correct' : undefined}>{o}</li>
              ))}
            </ol>
            {q.explanation && <p className="small muted">{q.explanation}</p>}
            <div className="row">
              {q.status === 'suggested' && (
                <>
                  <button onClick={() => setStatus(q.id, 'active')}>Approve</button>
                  <button className="link danger" onClick={() => setStatus(q.id, 'rejected')}>reject</button>
                </>
              )}
              {q.status === 'active' && (
                <button className="link danger" onClick={() => confirm('Delete this question?') && del.mutate({ params: { path: { id: q.id } } })}>
                  delete
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {adding && <QuestionForm conceptId={conceptId} onDone={() => setAdding(false)} />}
      <ErrorText error={questions.error ?? update.error ?? del.error ?? generate.error} />
    </Section>
  )
}

function QuestionForm({ conceptId, onDone }: { conceptId: number; onDone: () => void }) {
  const create = $api.useMutation('post', '/concepts/{id}/questions', { onSuccess: onDone })
  const [options, setOptions] = useState(['', ''])
  const [correct, setCorrect] = useState<number[]>([0])
  const [multi, setMulti] = useState(false)

  const toggle = (i: number) =>
    setCorrect(multi ? (correct.includes(i) ? correct.filter((c) => c !== i) : [...correct, i]) : [i])

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    create.mutate({
      params: { path: { id: conceptId } },
      body: {
        level: f.get('level') as Schema<'QuestionLevel'>,
        format: multi ? 'multi' : 'single',
        prompt: String(f.get('prompt')).trim(),
        ...buildChoices(options, correct),
        explanation: String(f.get('explanation')).trim() || undefined,
      },
    })
  }

  return (
    <form className="stack card" onSubmit={submit}>
      <textarea name="prompt" rows={2} placeholder="Question about the concept (e.g. why replicate data?)" required aria-label="Question" />
      <div className="row">
        <select name="level" defaultValue="recall" aria-label="Level">
          <option value="recall">recall</option>
          <option value="tradeoff">trade-off</option>
          <option value="scenario">scenario</option>
        </select>
        <label className="check">
          <input type="checkbox" checked={multi} onChange={(e) => { setMulti(e.target.checked); setCorrect(correct.slice(0, 1)) }} /> multiple correct
        </label>
      </div>
      {options.map((o, i) => (
        <div key={i} className="row option-row">
          <input
            type={multi ? 'checkbox' : 'radio'}
            name="correct"
            checked={correct.includes(i)}
            onChange={() => toggle(i)}
            aria-label={`Option ${i + 1} is correct`}
          />
          <input
            value={o}
            onChange={(e) => setOptions(options.map((x, j) => (j === i ? e.target.value : x)))}
            placeholder={`Option ${i + 1}`}
            aria-label={`Option ${i + 1}`}
          />
        </div>
      ))}
      <button type="button" className="link" onClick={() => setOptions([...options, ''])}>+ option</button>
      <input name="explanation" placeholder="Explanation (optional, shown after answering)" aria-label="Explanation" />
      <div className="row">
        <button type="submit" disabled={create.isPending}>Save</button>
        <button type="button" className="link" onClick={onDone}>cancel</button>
      </div>
      <ErrorText error={create.error} />
    </form>
  )
}
