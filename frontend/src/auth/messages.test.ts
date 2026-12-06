import { describe, expect, it } from 'vitest'
import { authErrorMessage } from './messages'

describe('authErrorMessage', () => {
  it('reports rate limiting and a missing provider', () => {
    expect(authErrorMessage({ status: 429, message: 'Too many requests' })).toMatch(/Too many attempts/)
    expect(authErrorMessage({ code: 'PROVIDER_NOT_FOUND', message: 'Provider not found' })).toMatch(/not enabled/)
    expect(authErrorMessage({ status: 404, message: 'no matching operation was found' })).toMatch(/NEON_AUTH_BASE_URL/)
  })

  it('falls back to the message, then to a generic text', () => {
    expect(authErrorMessage({ code: 'SOMETHING_NEW', message: 'Server said no' })).toBe('Server said no')
    expect(authErrorMessage(new Error('Failed to fetch'))).toBe('Failed to fetch')
    expect(authErrorMessage({})).toBe('Something went wrong. Try again.')
    expect(authErrorMessage(null)).toBe('Something went wrong. Try again.')
    expect(authErrorMessage('oops')).toBe('Something went wrong. Try again.')
  })
})
