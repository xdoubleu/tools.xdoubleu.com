import { withScriptNonce } from '../lib/contentSecurity'

describe('withScriptNonce', () => {
  it('adds the page nonce to an existing policy', () => {
    expect(withScriptNonce("default-src 'self'; img-src 'self' data:", 'abc+=')).toBe(
      "default-src 'self'; img-src 'self' data:; script-src 'self' 'nonce-abc+='"
    )
  })

  it('is the whole policy when there is none yet', () => {
    expect(withScriptNonce(null, 'abc+=')).toBe("script-src 'self' 'nonce-abc+='")
  })
})
