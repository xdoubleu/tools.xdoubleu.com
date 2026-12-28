const POLICY = 'Content-Security-Policy'

/** A page's headers, with these sources allowed besides what every page may use. */
export function allowing(parent: Headers, more: Record<string, string[]>): Headers {
  const directives = new Map(
    (parent.get(POLICY) ?? '')
      .split('; ')
      .filter(Boolean)
      .map((one): [string, string[]] => {
        const [name, ...sources] = one.split(' ')
        return [name, sources]
      })
  )
  for (const [name, sources] of Object.entries(more)) {
    const usual = directives.get(name) ?? ["'self'"]
    directives.set(name, [...usual.filter((source) => source !== "'none'"), ...sources])
  }
  const headers = new Headers(parent)
  headers.set(
    POLICY,
    [...directives].map(([name, sources]) => [name, ...sources].join(' ')).join('; ')
  )
  return headers
}

/** Where the files of books are; the browser gets and puts them there itself. */
export const FILE_STORE = 'https://*.r2.cloudflarestorage.com'
