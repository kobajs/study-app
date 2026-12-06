import { describe, expect, it } from 'vitest'
import type { Schema } from '../api/client'
import { accessView, tabsFor } from './access'

const user = (status: Schema<'UserStatus'>, role: Schema<'UserRole'> = 'member'): Schema<'User'> => ({
  id: 'u1',
  email: 'u1@example.com',
  role,
  status,
  created_at: '2026-12-01T00:00:00Z',
})

describe('accessView', () => {
  it('shows the app to active users', () => {
    expect(accessView({ isPending: false, me: user('active') })).toBe('app')
  })

  it('keeps showing the last answer while refetching', () => {
    expect(accessView({ isPending: true, me: user('pending') })).toBe('waiting')
  })

  it('tells pending and disabled users apart', () => {
    expect(accessView({ isPending: false, me: user('pending') })).toBe('waiting')
    expect(accessView({ isPending: false, me: user('disabled') })).toBe('disabled')
  })

  it('waits for the first check, then reports a failure', () => {
    expect(accessView({ isPending: true })).toBe('loading')
    expect(accessView({ isPending: false })).toBe('error')
  })
})

describe('tabsFor', () => {
  it('adds Users for admins only', () => {
    expect(tabsFor('admin').map((t) => t.id)).toEqual(['study', 'catalog', 'users'])
    expect(tabsFor('member').map((t) => t.id)).toEqual(['study', 'catalog'])
    expect(tabsFor(undefined).map((t) => t.id)).toEqual(['study', 'catalog'])
  })
})
