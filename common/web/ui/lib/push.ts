export interface PushConfig {
  enabled: boolean
  publicKey: string
}

function isConfig(value: unknown): value is PushConfig {
  return (
    typeof value === 'object' &&
    value !== null &&
    'enabled' in value &&
    typeof value.enabled === 'boolean' &&
    'publicKey' in value &&
    typeof value.publicKey === 'string'
  )
}

/** The notification config, or null when it is unavailable or not a config. */
export async function pushConfig(): Promise<PushConfig | null> {
  const answer = await fetch('/push/config')
  if (!answer.ok) return null
  const value: unknown = await answer.json()
  return isConfig(value) ? value : null
}

/** Posts JSON to one of the push endpoints. */
export function pushPost(path: string, body?: unknown) {
  return fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {})
  })
}
