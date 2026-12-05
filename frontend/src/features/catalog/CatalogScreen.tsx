import { useState } from 'react'
import { AreasList } from './AreasList'
import { ConceptScreen } from './ConceptScreen'
import { ImportScreen } from './ImportScreen'

export function CatalogScreen() {
  const [conceptId, setConceptId] = useState<number | null>(null)
  const [importing, setImporting] = useState(false)
  if (importing) return <ImportScreen onBack={() => setImporting(false)} />
  if (conceptId != null) {
    return <ConceptScreen id={conceptId} onBack={() => setConceptId(null)} onOpen={setConceptId} />
  }
  return <AreasList onOpenConcept={setConceptId} onImport={() => setImporting(true)} />
}
