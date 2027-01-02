const POLICY = 'Content-Security-Policy'

/** Adds the page's nonce for the inline scripts hydration emits. */
export function withScriptNonce(policy: string | null, nonce: string): string {
  const script = `script-src 'self' 'nonce-${nonce}'`
  return policy ? `${policy}; ${script}` : script
}

export { POLICY }
