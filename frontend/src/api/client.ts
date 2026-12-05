import createFetchClient from 'openapi-fetch'
import createClient from 'openapi-react-query'
import type { components, paths } from './schema'

// Em produção, VITE_API_BASE_URL aponta para https://api.<domínio>; em dev o Vite faz proxy de /api.
const baseUrl = `${import.meta.env.VITE_API_BASE_URL ?? ''}/api/v1`

/** Cliente fetch tipado pelo OpenAPI (uso fora de componentes). */
export const fetchClient = createFetchClient<paths>({ baseUrl })

/**
 * Hooks do TanStack Query tipados pelo OpenAPI:
 *   $api.useQuery('get', '/concepts/{id}', { params: { path: { id } } })
 *   $api.useMutation('post', '/lessons/pick')
 *   $api.queryOptions('get', '/areas')  // para prefetch / invalidate
 * Rota, params, body e resposta são checados contra api/openapi.yaml.
 */
export const $api = createClient(fetchClient)

/** Atalho para os schemas: Schema<'Concept'>, Schema<'LessonPickResult'>… */
export type Schema<K extends keyof components['schemas']> = components['schemas'][K]
