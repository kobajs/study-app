import { describe, expect, it } from 'vitest'
import { authErrorMessage } from './messages'

describe('authErrorMessage', () => {
  it('maps Better Auth codes', () => {
    expect(authErrorMessage({ code: 'INVALID_EMAIL_OR_PASSWORD', message: 'Invalid email or password', status: 401 })).toBe(
      'Wrong email or password.',
    )
    expect(authErrorMessage({ code: 'USER_ALREADY_EXISTS_USE_ANOTHER_EMAIL' })).toMatch(/already exists/)
    expect(authErrorMessage({ code: 'PASSWORD_TOO_SHORT' })).toMatch(/too short/)
  })

  it('reports rate limiting', () => {
    expect(authErrorMessage({ status: 429, message: 'Too many requests' })).toMatch(/Too many attempts/)
  })

  it('falls back to the message, then to a generic text', () => {
    expect(authErrorMessage({ code: 'SOMETHING_NEW', message: 'Server said no' })).toBe('Server said no')
    expect(authErrorMessage(new Error('Failed to fetch'))).toBe('Failed to fetch')
    expect(authErrorMessage({})).toBe('Something went wrong. Try again.')
    expect(authErrorMessage(null)).toBe('Something went wrong. Try again.')
    expect(authErrorMessage('oops')).toBe('Something went wrong. Try again.')
  })
})
