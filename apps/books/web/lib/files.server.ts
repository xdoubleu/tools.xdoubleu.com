import { answered, apiClient, type Visit } from '@platform/lib/api.server'

/** Files aren't in the description of the API, so their addresses are here. */
type Content = { '*/*': unknown }
type Answer = { content: Content }
type Answers = { 200: Answer }
type Get = { responses: Answers }
type File = { get: Get }
type FilePaths = Record<`/${string}`, File>

const KEPT = ['content-type', 'content-disposition', 'content-length', 'cache-control', 'etag']

/**
 * Passes on a file the API has. A book's pages come from anywhere, so opened on their
 * own they may do nothing: only the reader shows them.
 */
export async function passFile(visit: Visit, path: `/${string}`): Promise<Response> {
  const answer = await apiClient<FilePaths>(visit).GET(path, { parseAs: 'stream' })
  const body = answered(visit, answer)
  const headers = new Headers({
    'Content-Security-Policy': 'sandbox',
    'X-Content-Type-Options': 'nosniff'
  })
  for (const name of KEPT) {
    const value = answer.response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(body, { headers })
}
