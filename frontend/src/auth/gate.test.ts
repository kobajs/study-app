import { describe, expect, it } from 'vitest'
import { gateView } from './gate'

describe('gateView', () => {
  it('shows the app whenever there is a user, even while refetching or after a failed refetch', () => {
    expect(gateView({ isPending: false, hasUser: true, failed: false })).toBe('app')
    expect(gateView({ isPending: true, hasUser: true, failed: false })).toBe('app')
    expect(gateView({ isPending: false, hasUser: true, failed: true })).toBe('app')
  })

  it('waits for the first session check', () => {
    expect(gateView({ isPending: true, hasUser: false, failed: false })).toBe('loading')
  })

  it('reports a failed check instead of asking to sign in', () => {
    expect(gateView({ isPending: false, hasUser: false, failed: true })).toBe('error')
  })

  it('asks to sign in when the check succeeded without a user', () => {
    expect(gateView({ isPending: false, hasUser: false, failed: false })).toBe('sign-in')
  })
})
