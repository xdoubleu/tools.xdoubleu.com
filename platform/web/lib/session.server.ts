import { createContext, type MiddlewareFunction } from 'react-router'

/**
 * The visitor's cookies during one request. The API may renew the session in any
 * answer; the next call then has to use the new cookies, and so does the browser.
 */
export class CookieJar {
  readonly renewed: string[] = []
  private readonly values = new Map<string, string>()

  constructor(header: string | null) {
    for (const pair of (header ?? '').split(';')) this.put(pair)
  }

  private put(pair: string) {
    const at = pair.indexOf('=')
    if (at > 0) this.values.set(pair.slice(0, at).trim(), pair.slice(at + 1).trim())
  }

  /** Takes over what the API set. */
  renew(setCookies: string[]) {
    for (const cookie of setCookies) {
      this.renewed.push(cookie)
      this.put(cookie.split(';')[0])
    }
  }

  toString(): string {
    return [...this.values].map(([name, value]) => `${name}=${value}`).join('; ')
  }
}

export const cookieJar = createContext<CookieJar>()

/** Hands a renewed session to the browser, whichever page asked the API. */
export const keepSession: MiddlewareFunction<Response> = async ({ request, context }, next) => {
  const jar = new CookieJar(request.headers.get('Cookie'))
  context.set(cookieJar, jar)
  const response = await next()
  for (const cookie of jar.renewed) response.headers.append('Set-Cookie', cookie)
  return response
}
