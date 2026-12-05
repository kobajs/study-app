import { useState, type FormEvent } from 'react'
import { $api, type Schema } from '../../api/client'
import { categoryLabel, optNum, optStr } from '../../labels'
import { ErrorText, Section } from '../../ui'

const progressLabel: Record<Schema<'Progress'>, string> = {
  not_started: '',
  in_progress: 'in progress',
  done: 'done',
}

export function ResourcesSection({ concept }: { concept: Schema<'ConceptDetail'> }) {
  const [adding, setAdding] = useState(false)
  const unlink = $api.useMutation('delete', '/concepts/{id}/resources/{resourceId}')

  return (
    <Section
      title="Resources"
      action={!adding && <button className="link" onClick={() => setAdding(true)}>+ add</button>}
    >
      {concept.resources.length === 0 && !adding && <p className="muted small">No resources: this concept will not be picked for lessons.</p>}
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
                {[cr.segment, minutes && `${minutes} min`, !cr.is_primary && 'backup', progressLabel[cr.progress]]
                  .filter(Boolean)
                  .join(' · ')}
              </div>
              <button
                className="link danger"
                aria-label={`Unlink ${cr.resource.title}`}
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
      <select value={existing} onChange={(e) => setExisting(e.target.value)} aria-label="Resource">
        <option value="new">New resource…</option>
        {available.map((r) => (
          <option key={r.id} value={r.id}>{categoryLabel[r.kind]}: {r.title}</option>
        ))}
      </select>

      {existing === 'new' && (
        <>
          <input name="title" placeholder="Title (e.g. Designing Data-Intensive Applications)" required aria-label="Title" />
          <div className="row">
            <select name="kind" defaultValue="reading" aria-label="Category">
              <option value="video">Video</option>
              <option value="reading">Reading</option>
              <option value="practice">Practice</option>
            </select>
            <input name="minutes" type="number" min="1" placeholder="min (total)" aria-label="Minutes for the whole resource" />
          </div>
          <input name="url" type="url" placeholder="URL (optional)" aria-label="URL" />
        </>
      )}

      <div className="row">
        <input name="segment" placeholder='Segment (e.g. "ch. 5", "12:30–25:00")' aria-label="Segment" />
        <input name="segment_minutes" type="number" min="1" placeholder="min" aria-label="Minutes for the segment" />
      </div>
      <label className="check">
        <input type="checkbox" name="is_primary" defaultChecked /> primary (can be picked); unchecked = backup
      </label>
      <div className="row">
        <button type="submit" disabled={busy}>Add</button>
        <button type="button" className="link" onClick={onDone}>cancel</button>
      </div>
      <ErrorText error={create.error ?? link.error} />
    </form>
  )
}
