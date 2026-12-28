import { allowing } from './contentSecurity'

const policy = (more: Record<string, string[]>, usual?: string) => {
  const parent = new Headers({ 'X-Other': 'kept' })
  if (usual) parent.set('Content-Security-Policy', usual)
  return allowing(parent, more).get('content-security-policy')
}

describe('allowing', () => {
  it('adds to what a page may use already', () => {
    const usual = "default-src 'self'; img-src 'self' data:"
    const allowed = policy({ 'img-src': ['blob:'], 'font-src': ['blob:'] }, usual)
    expect(allowed).toBe("default-src 'self'; img-src 'self' data: blob:; font-src 'self' blob:")
  })

  it("takes 'none' away, which allows nothing else beside it", () => {
    expect(policy({ 'frame-ancestors': ["'self'"] }, "frame-ancestors 'none'")).toBe(
      "frame-ancestors 'self'"
    )
  })

  it('works without a policy, and keeps the other headers', () => {
    expect(policy({ 'img-src': ['blob:'] })).toBe("img-src 'self' blob:")
    expect(allowing(new Headers({ 'X-Other': 'kept' }), {}).get('x-other')).toBe('kept')
  })
})
