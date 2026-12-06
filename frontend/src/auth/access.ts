import type { Schema } from '../api/client'

export type AccessView = 'loading' | 'error' | 'waiting' | 'disabled' | 'app'

/**
 * What the app shows for the caller's GET /me: new users wait until the
 * admin activates them, and disabled users are told so. A failed check is an
 * error to retry, not a lack of access.
 */
export function accessView(s: { isPending: boolean; me?: Schema<'User'> }): AccessView {
  if (s.me) {
    if (s.me.status === 'active') return 'app'
    return s.me.status === 'disabled' ? 'disabled' : 'waiting'
  }
  return s.isPending ? 'loading' : 'error'
}

export type Tab = 'study' | 'catalog' | 'users'

/** The bottom tabs; only admins manage users. */
export function tabsFor(role: Schema<'UserRole'> | undefined): { id: Tab; label: string }[] {
  const tabs: { id: Tab; label: string }[] = [
    { id: 'study', label: 'Study' },
    { id: 'catalog', label: 'Catalog' },
  ]
  if (role === 'admin') tabs.push({ id: 'users', label: 'Users' })
  return tabs
}
