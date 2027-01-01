import { randomBytes } from 'node:crypto'
import { PassThrough } from 'node:stream'
import { createReadableStreamFromReadable } from '@react-router/node'
import type { EntryContext } from 'react-router'
import { ServerRouter } from 'react-router'
import { isbot } from 'isbot'
import { renderToPipeableStream, type RenderToPipeableStreamOptions } from 'react-dom/server'
import { POLICY, withScriptNonce } from '../lib/contentSecurity'

export const streamTimeout = 5_000

/** Hydration needs inline scripts, so each page answers with a nonce of its own. */
export default function handleRequest(
  request: Request,
  responseStatusCode: number,
  responseHeaders: Headers,
  routerContext: EntryContext
) {
  // https://httpwg.org/specs/rfc9110.html#HEAD
  if (request.method.toUpperCase() === 'HEAD') {
    return new Response(null, { status: responseStatusCode, headers: responseHeaders })
  }

  const nonce = randomBytes(16).toString('base64')
  responseHeaders.set(POLICY, withScriptNonce(responseHeaders.get(POLICY), nonce))

  return new Promise((resolve, reject) => {
    const userAgent = request.headers.get('user-agent')

    // Bots wait for the whole page so they index it completely.
    const waitForAll = userAgent !== null && isbot(userAgent)
    const readyOption: keyof RenderToPipeableStreamOptions = waitForAll
      ? 'onAllReady'
      : 'onShellReady'

    // Abort the rendering stream after the streamTimeout so it has time to flush down rejected boundaries.
    const timeoutId: ReturnType<typeof setTimeout> = setTimeout(() => abort(), streamTimeout + 1000)

    const { pipe, abort } = renderToPipeableStream(
      <ServerRouter context={routerContext} url={request.url} nonce={nonce} />,
      {
        nonce,
        [readyOption]() {
          const body = new PassThrough({
            final(callback) {
              clearTimeout(timeoutId)
              callback()
            }
          })
          const stream = createReadableStreamFromReadable(body)

          responseHeaders.set('Content-Type', 'text/html')

          pipe(body)

          resolve(new Response(stream, { headers: responseHeaders, status: responseStatusCode }))
        },
        onShellError(error: unknown) {
          reject(error)
        },
        onError(error: unknown) {
          responseStatusCode = 500
          console.error(error)
        }
      }
    )
  })
}
