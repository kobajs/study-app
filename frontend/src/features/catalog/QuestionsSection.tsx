import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { ErrorText, Section } from '../../ui'

const statusLabel: Record<Schema<'QuestionStatus'>, string> = {
  suggested: 'sugerida',
  active: 'ativa',
  rejected: 'rejeitada',
}

export function QuestionsSection({ conceptId }: { conceptId: number }) {
  const questions = $api.useQuery('get', '/concepts/{id}/questions', { params: { path: { id: conceptId } } })
  const update = $api.useMutation('patch', '/questions/{id}')
  const del = $api.useMutation('delete', '/questions/{id}')
  const [adding, setAdding] = useState(false)

  const setStatus = (id: number, status: Schema<'QuestionStatus'>) =>
    update.mutate({ params: { path: { id } }, body: { status } })

  const list = (questions.data ?? []).filter((q) => q.status !== 'rejected')

  return (
    <Section title="Perguntas" action={!adding && <button className="link" onClick={() => setAdding(true)}>+ escrever</button>}>
      {questions.isSuccess && list.length === 0 && !adding && (
        <p className="muted small">Sem perguntas ativas: depois da lição não haverá quiz deste conceito.</p>
      )}
      <ul className="list">
        {list.map((q) => (
          <li key={q.id} className={`question ${q.status}`}>
            <div className="row spread">
              <span className="small muted">{q.level} · {q.format === 'multi' ? 'várias corretas' : 'uma correta'}</span>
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
                  <button onClick={() => setStatus(q.id, 'active')}>Aprovar</button>
                  <button className="link danger" onClick={() => setStatus(q.id, 'rejected')}>rejeitar</button>
                </>
              )}
              {q.status === 'active' && (
                <button className="link danger" onClick={() => confirm('Apagar a pergunta?') && del.mutate({ params: { path: { id: q.id } } })}>
                  apagar
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {adding && <QuestionForm conceptId={conceptId} onDone={() => setAdding(false)} />}
      <ErrorText error={questions.error ?? update.error ?? del.error} />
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
    // Remove opções vazias e reindexa o gabarito.
    const kept = options.map((o, i) => ({ o: o.trim(), i })).filter((x) => x.o)
    create.mutate({
      params: { path: { id: conceptId } },
      body: {
        level: f.get('level') as Schema<'QuestionLevel'>,
        format: multi ? 'multi' : 'single',
        prompt: String(f.get('prompt')).trim(),
        options: kept.map((x) => x.o),
        correct_options: kept.flatMap((x, idx) => (correct.includes(x.i) ? [idx] : [])),
        explanation: String(f.get('explanation')).trim() || undefined,
      },
    })
  }

  return (
    <form className="stack card" onSubmit={submit}>
      <textarea name="prompt" rows={2} placeholder="Pergunta sobre o conceito (ex.: por que replicar dados?)" required aria-label="Pergunta" />
      <div className="row">
        <select name="level" defaultValue="recall" aria-label="Nível">
          <option value="recall">recall</option>
          <option value="tradeoff">trade-off</option>
          <option value="scenario">cenário</option>
        </select>
        <label className="check">
          <input type="checkbox" checked={multi} onChange={(e) => { setMulti(e.target.checked); setCorrect(correct.slice(0, 1)) }} /> várias corretas
        </label>
      </div>
      {options.map((o, i) => (
        <div key={i} className="row option-row">
          <input
            type={multi ? 'checkbox' : 'radio'}
            name="correct"
            checked={correct.includes(i)}
            onChange={() => toggle(i)}
            aria-label={`Opção ${i + 1} correta`}
          />
          <input
            value={o}
            onChange={(e) => setOptions(options.map((x, j) => (j === i ? e.target.value : x)))}
            placeholder={`Opção ${i + 1}`}
            aria-label={`Opção ${i + 1}`}
          />
        </div>
      ))}
      <button type="button" className="link" onClick={() => setOptions([...options, ''])}>+ opção</button>
      <input name="explanation" placeholder="Explicação (opcional, aparece depois de responder)" aria-label="Explicação" />
      <div className="row">
        <button type="submit" disabled={create.isPending}>Salvar</button>
        <button type="button" className="link" onClick={onDone}>cancelar</button>
      </div>
      <ErrorText error={create.error} />
    </form>
  )
}
