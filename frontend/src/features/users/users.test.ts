import { describe, expect, it } from 'vitest'
import type { Schema } from '../../api/client'
import { sortUsers, userActions } from './users'

const user = (id: string, status: Schema<'UserStatus'>, created_at = '2026-12-01T00:00:00Z'): Schema<'User'> => ({
  id,
  email: `${id}@example.com`,
  role: 'member',
  status,
  created_at,
})

describe('userActions', () => {
  it('activates pending and disabled users and disables active ones', () => {
    expect(userActions(user('a', 'pending'), 'me').map((a) => a.status)).toEqual(['active'])
    expect(userActions(user('a', 'disabled'), 'me').map((a) => a.status)).toEqual(['active'])
    expect(userActions(user('a', 'active'), 'me').map((a) => a.status)).toEqual(['disabled'])
  })

  it('offers nothing on your own row', () => {
    expect(userActions(user('me', 'active'), 'me')).toEqual([])
  })
})

describe('sortUsers', () => {
  it('puts pending users first, oldest first within a status', () => {
    const sorted = sortUsers([
      user('active-old', 'active', '2026-11-01T00:00:00Z'),
      user('disabled', 'disabled', '2026-10-01T00:00:00Z'),
      user('pending-new', 'pending', '2026-12-02T00:00:00Z'),
      user('pending-old', 'pending', '2026-12-01T00:00:00Z'),
    ])
    expect(sorted.map((u) => u.id)).toEqual(['pending-old', 'pending-new', 'active-old', 'disabled'])
  })
})
