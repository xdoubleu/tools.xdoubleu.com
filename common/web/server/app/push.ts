import { apiJson, type Visit } from '@platform/lib/api.server'

function json(status: number, body?: unknown) {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', 'Cache-Control': 'private, no-store' }
  })
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

async function readBody(visit: Visit): Promise<Record<string, unknown> | null> {
  try {
    const data: unknown = await visit.request.json()
    return isRecord(data) ? data : null
  } catch {
    return null
  }
}

/** The push configuration: whether it is on and the VAPID public key. */
export async function loader(visit: Visit) {
  const answer = await apiJson(visit, 'GET', '/push/config')
  return json(answer.status, await answer.json().catch(() => null))
}

/** Subscribe, unsubscribe or send a test notification for the signed-in person. */
export async function action(visit: Visit) {
  const path = new URL(visit.request.url).pathname
  const body = await readBody(visit)
  if (!body) return json(400, { detail: 'invalid body' })

  if (path === '/push/subscriptions') {
    const keys = isRecord(body.keys) ? body.keys : {}
    const answer = await apiJson(visit, 'POST', '/push/subscriptions', {
      endpoint: body.endpoint,
      p256dh: keys.p256dh,
      auth: keys.auth
    })
    return json(answer.status, answer.status === 204 ? undefined : { detail: answer.statusText })
  }
  if (path === '/push/unsubscribe') {
    const answer = await apiJson(visit, 'POST', '/push/unsubscribe', {
      endpoint: body.endpoint
    })
    return json(answer.status, answer.status === 204 ? undefined : { detail: answer.statusText })
  }
  if (path === '/push/test') {
    const answer = await apiJson(visit, 'POST', '/push/test')
    return json(answer.status, await answer.json().catch(() => null))
  }
  return json(404)
}
