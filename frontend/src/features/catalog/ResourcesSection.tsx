import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { categoryLabel, optNum, optStr } from '../../labels'
import { ErrorText, Section } from '../../ui'

const progressLabel: Record<Schema<'Progress'>, string> = {
  not_started: '',
  in_progress: 'em andamento',
  done: 'feito',
}

export function ResourcesSection({ concept }: { concept: Schema<'ConceptDetail'> }) {
  const [adding, setAdding] = useState(false)
  const unlink = $api.useMutation('delete', '/concepts/{id}/resources/{resourceId}')

  return (
    <Section
      title="Recursos"
      action={!adding && <button className="link" onClick={() => setAdding(true)}>+ adicionar</button>}
    >
      {concept.resources.length === 0 && !adding && <p className="muted small">Sem recursos: o conceito não entra no sorteio de lição.</p>}
      <ul className="list">
        {concept.resources.map((cr) => {
          const minutes = cr.minutes ?? cr.resource.minutes
          return (
            <li key={cr.resource.id} className="resource">
              <div>
                <span className="tag">{categoryLabel[cr.resource.kind]}</span>{' '}
                {cr.resource.url ? (
                  <a href={cr.resource.url} target="_blank" rel="noreferrer">{cr.resource.title}</a>
                ) : (
                  cr.resource.title
                )}
              </div>
              <div className="muted small">
                {[cr.segment, minutes && `${minutes} min`, !cr.is_primary && 'reserva', progressLabel[cr.progress]]
                  .filter(Boolean)
                  .join(' · ')}
              </div>
              <button
                className="link danger"
                aria-label={`Desligar ${cr.resource.title}`}
                onClick={() => unlink.mutate({ params: { path: { id: concept.id, resourceId: cr.resource.id } } })}
              >
                ✕
              </button>
            </li>
          )
        })}
      </ul>
      {adding && <LinkResourceForm conceptId={concept.id} linked={concept.resources.map((r) => r.resource.id)} onDone={() => setAdding(false)} />}
      <ErrorText error={unlink.error} />
    </Section>
  )
}

/** Links an existing resource, or creates a new one and links it. */
function LinkResourceForm({ conceptId, linked, onDone }: { conceptId: number; linked: number[]; onDone: () => void }) {
  const resources = $api.useQuery('get', '/resources')
  const create = $api.useMutation('post', '/resources')
  const link = $api.useMutation('post', '/concepts/{id}/resources')
  const [existing, setExisting] = useState('new')

  const available = (resources.data ?? []).filter((r) => !linked.includes(r.id))
  const busy = create.isPending || link.isPending

  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    const s = (k: string) => String(f.get(k) ?? '')
    try {
      let resourceId = Number(existing)
      if (existing === 'new') {
        const r = await create.mutateAsync({
          body: {
            title: s('title').trim(),
            kind: s('kind') as Schema<'Category'>,
            url: optStr(s('url')),
            minutes: optNum(s('minutes')),
          },
        })
        resourceId = r.id
      }
      await link.mutateAsync({
        params: { path: { id: conceptId } },
        body: {
          resource_id: resourceId,
          segment: optStr(s('segment')),
          minutes: optNum(s('segment_minutes')),
          is_primary: f.get('is_primary') === 'on',
        },
      })
      onDone()
    } catch {
      // the error is shown below via create.error / link.error
    }
  }

  return (
    <form className="stack card" onSubmit={submit}>
      <select value={existing} onChange={(e) => setExisting(e.target.value)} aria-label="Recurso">
        <option value="new">Novo recurso…</option>
        {available.map((r) => (
          <option key={r.id} value={r.id}>{categoryLabel[r.kind]}: {r.title}</option>
        ))}
      </select>

      {existing === 'new' && (
        <>
          <input name="title" placeholder="Título (ex.: Designing Data-Intensive Applications)" required aria-label="Título" />
          <div className="row">
            <select name="kind" defaultValue="reading" aria-label="Categoria">
              <option value="video">Vídeo</option>
              <option value="reading">Leitura</option>
              <option value="practice">Prática</option>
            </select>
            <input name="minutes" type="number" min="1" placeholder="min (total)" aria-label="Minutos do recurso inteiro" />
          </div>
          <input name="url" type="url" placeholder="URL (opcional)" aria-label="URL" />
        </>
      )}

      <div className="row">
        <input name="segment" placeholder='Trecho (ex.: "cap. 5", "12:30–25:00")' aria-label="Trecho" />
        <input name="segment_minutes" type="number" min="1" placeholder="min" aria-label="Minutos do trecho" />
      </div>
      <label className="check">
        <input type="checkbox" name="is_primary" defaultChecked /> principal (sorteável); desmarcado = reserva
      </label>
      <div className="row">
        <button type="submit" disabled={busy}>Adicionar</button>
        <button type="button" className="link" onClick={onDone}>cancelar</button>
      </div>
      <ErrorText error={create.error ?? link.error} />
    </form>
  )
}
