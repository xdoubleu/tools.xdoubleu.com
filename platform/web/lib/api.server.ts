import createClient, { type Client } from 'openapi-fetch'
import { redirect, type LoaderFunctionArgs } from 'react-router'
import { cookieJar } from './session.server'

/** The request a page is made for, as its loader and action get it. */
export type Visit = Pick<LoaderFunctionArgs, 'request' | 'context'>

// The API needs to know who is asking: its rate limits count per address, and the
// gateway says who is signed in.
const VISITOR = ['x-forwarded-for', 'x-user-id', 'x-user-groups', 'x-user-email']

function apiUrl(): string {
  const url = process.env.API_URL
  if (!url) throw new Error('API_URL is not set')
  return url
}

/** A client that calls an app's API for the visitor; Paths comes from its description. */
export function apiClient<Paths extends object>({ request, context }: Visit): Client<Paths> {
  const jar = context.get(cookieJar)
  const client = createClient<Paths>({ baseUrl: apiUrl() })
  client.use({
    onRequest({ request: call }) {
      for (const name of VISITOR) {
        const value = request.headers.get(name)
        if (value) call.headers.set(name, value)
      }
      const cookies = jar.toString()
      if (cookies) call.headers.set('cookie', cookies)
    },
    onResponse({ response }) {
      jar.renew(response.headers.getSetCookie())
    }
  })
  return client
}

// Anyone can send something here, so it is never read further than this.
const MAX_PASSED_ON = 1024 * 1024

/** What was sent, or null if it is more than the most that is passed on. */
async function bodyOf(request: Request): Promise<Blob | null> {
  const chunks: Uint8Array<ArrayBuffer>[] = []
  let size = 0
  for await (const chunk of request.body ?? []) {
    size += chunk.byteLength
    if (size > MAX_PASSED_ON) return null
    chunks.push(chunk)
  }
  return new Blob(chunks)
}

/**
 * Passes a request on to the API as it came, with only these headers, for a sender
 * whose signature the API checks itself.
 */
export async function passOn({ request }: Visit, path: string, names: string[]): Promise<Response> {
  const body = await bodyOf(request)
  if (!body) return new Response(null, { status: 413 })
  const headers = names.map((name): [string, string] => [name, request.headers.get(name) ?? ''])
  const answer = await fetch(apiUrl() + path, {
    method: 'POST',
    headers,
    body
  })
  return new Response(await answer.text(), {
    status: answer.status,
    headers: { 'Content-Type': 'text/plain' }
  })
}

/** Gets a file from the API as it is, for the visitor the gateway let in. */
export async function fileOf(visit: Visit, path: string, names: string[]): Promise<Response> {
  const sent = new Headers()
  for (const name of VISITOR) {
    const value = visit.request.headers.get(name)
    if (value) sent.set(name, value)
  }
  const answer = await fetch(apiUrl() + path, { headers: sent })
  const headers = names.map((name): [string, string] => [name, answer.headers.get(name) ?? ''])
  return new Response(await answer.text(), {
    status: answer.status,
    headers: [...headers, ['Cache-Control', 'private, no-store']]
  })
}

type Answer<T> = { data?: T; response: Response }

/**
 * What the API answered. If it refused, shows the page that goes with that: signing
 * in, "no access" or "not found". Anything else is an error.
 */
export function answered<T>({ request }: Visit, { data, response }: Answer<T>): T {
  if (data !== undefined) return data
  switch (response.status) {
    case 401: {
      const { pathname } = new URL(request.url)
      throw redirect(`/auth/sign-in?next=${encodeURIComponent(pathname)}`)
    }
    case 403:
    case 404:
      throw new Response(null, { status: response.status })
    default:
      throw new Error(`the API answered ${response.status}`)
  }
}

type Outcome = { response: Response }

/** For a change whose answer the page doesn't need: like `answered`, when it was refused. */
export function accepted(visit: Visit, { response }: Outcome) {
  if (!response.ok) answered(visit, { response })
}

/** Sends JSON to the API for the visitor, for routes not in an app's description. */
export async function apiJson(
  visit: Visit,
  method: string,
  path: string,
  body?: unknown
): Promise<Response> {
  const jar = visit.context.get(cookieJar)
  const headers = new Headers()
  for (const name of VISITOR) {
    const value = visit.request.headers.get(name)
    if (value) headers.set(name, value)
  }
  const cookies = jar.toString()
  if (cookies) headers.set('cookie', cookies)
  if (body !== undefined) headers.set('content-type', 'application/json')
  const answer = await fetch(apiUrl() + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body)
  })
  jar.renew(answer.headers.getSetCookie())
  return answer
}
