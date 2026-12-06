import type { Schema } from '../../api/client'

type User = Schema<'User'>

export type UserAction = { status: Schema<'UserPatch'>['status']; label: string; danger?: boolean }

/**
 * What the admin can do to a user: activate a pending or disabled user,
 * disable an active one. Nobody changes their own status (the API refuses).
 */
export function userActions(u: User, meId: string): UserAction[] {
  if (u.id === meId) return []
  if (u.status === 'active') return [{ status: 'disabled', label: 'Disable', danger: true }]
  return [{ status: 'active', label: 'Activate' }]
}

const statusOrder: Record<Schema<'UserStatus'>, number> = { pending: 0, active: 1, disabled: 2 }

/** Pending users first (they are waiting), then active, then disabled; oldest first within each. */
export function sortUsers(users: User[]): User[] {
  return [...users].sort(
    (a, b) => statusOrder[a.status] - statusOrder[b.status] || a.created_at.localeCompare(b.created_at),
  )
}
