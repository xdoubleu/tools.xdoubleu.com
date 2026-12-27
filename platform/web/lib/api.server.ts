import { Code, ConnectError, createClient, type Client } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import type { DescService } from '@bufbuild/protobuf'
import { redirect, type LoaderFunctionArgs } from 'react-router'
import { cookieJar } from './session.server'

/** The request a page is made for, as its loader and action get it. */
export type Visit = Pick<LoaderFunctionArgs, 'request' | 'context'>

// The API's rate limits count per visitor, so it needs to know who is asking.
const ADDRESS = 'x-forwarded-for'

function apiUrl(): string {
  const url = process.env.API_URL
  if (!url) throw new Error('API_URL is not set')
  return url
}

/** A client that calls the API for the visitor. */
export function apiClient<T extends DescService>(
  service: T,
  { request, context }: Visit
): Client<T> {
  const jar = context.get(cookieJar)
  const transport = createConnectTransport({
    baseUrl: apiUrl(),
    interceptors: [
      (next) => async (req) => {
        const address = request.headers.get(ADDRESS)
        if (address) req.header.set(ADDRESS, address)
        const cookies = jar.toString()
        if (cookies) req.header.set('cookie', cookies)
        try {
          const res = await next(req)
          jar.renew(res.header.getSetCookie())
          return res
        } catch (error) {
          jar.renew(ConnectError.from(error).metadata.getSetCookie())
          throw error
        }
      }
    ]
  })
  return createClient(service, transport)
}

/**
 * Shows the page that goes with the API's refusal: signing in, "no access" or "not
 * found". Other errors stay errors.
 */
export function showRefusal({ request }: Visit): (error: unknown) => never {
  return (error) => {
    switch (ConnectError.from(error).code) {
      case Code.Unauthenticated: {
        const { pathname } = new URL(request.url)
        throw redirect(`/auth/sign-in?next=${encodeURIComponent(pathname)}`)
      }
      case Code.PermissionDenied:
        throw new Response(null, { status: 403 })
      case Code.NotFound:
        throw new Response(null, { status: 404 })
      default:
        throw error
    }
  }
}
