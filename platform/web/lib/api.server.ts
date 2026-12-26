import { Code, ConnectError, createClient, type Client } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import type { DescService } from '@bufbuild/protobuf'

// The API's rate limits count per visitor, so it needs to know who is asking.
const FORWARDED = ['cookie', 'x-forwarded-for']

function apiUrl(): string {
  const url = process.env.API_URL
  if (!url) throw new Error('API_URL is not set')
  return url
}

/** A client that calls the API for the visitor who sent `request`. */
export function apiClient<T extends DescService>(service: T, request: Request): Client<T> {
  const transport = createConnectTransport({
    baseUrl: apiUrl(),
    interceptors: [
      (next) => (req) => {
        for (const name of FORWARDED) {
          const value = request.headers.get(name)
          if (value) req.header.set(name, value)
        }
        return next(req)
      }
    ]
  })
  return createClient(service, transport)
}

/** Shows the "not found" page when the API has no such thing; other errors stay errors. */
export function notFoundPage(error: unknown): never {
  if (ConnectError.from(error).code === Code.NotFound) {
    throw new Response(null, { status: 404 })
  }
  throw error
}
