/**
 * Client for the local kobo-gateway's loopback HTTPS API (HTTPS so Safari
 * allows it from an HTTPS page). The browser makes all authenticated calls
 * and hands only the sync URL to the gateway, which patches the Kobo config.
 */

import { getKoboGatewayRelease } from '@/lib/env'

const GATEWAY_PORT = 41132
// common/web/server/app/root.tsx allows this in the CSP connect-src.
const GATEWAY_URL = `https://127.0.0.1:${GATEWAY_PORT}`

/**
 * Minimum gateway protocol version; older triggers a self-update. Bump only
 * for HTTP API/file-handling breaks — gatewayNeedsUpdate's release check
 * catches routine releases.
 */
export const REQUIRED_GATEWAY_VERSION = 2

export interface GatewayKobo {
  volumePath: string
  serial: string
  currentEndpoint: string
}

export interface GatewayStatus {
  version: number
  release: string
  kobos: GatewayKobo[]
  updateKey?: boolean
}

async function gatewayFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${GATEWAY_URL}${path}`, init)
  const body: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const message =
      body && typeof body === 'object' && 'error' in body && typeof body.error === 'string'
        ? body.error
        : `Gateway request failed (${res.status})`
    throw new Error(message)
  }
  // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion
  return body as T
}

function gatewayPost<T>(path: string, payload: Record<string, unknown>): Promise<T> {
  return gatewayFetch<T>(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  })
}

/** Detects a running gateway; resolves to null on any failure. */
export async function probeGateway(timeoutMs = 1500): Promise<GatewayStatus | null> {
  try {
    return await gatewayFetch<GatewayStatus>('/status', {
      signal: AbortSignal.timeout(timeoutMs)
    })
  } catch {
    return null
  }
}

type ConfigureGatewayResult = { serial: string; originalEndpoint: string }

export function configureGateway(
  syncUrl: string,
  volumePath?: string
): Promise<ConfigureGatewayResult> {
  return gatewayPost('/configure', { syncUrl, ...(volumePath ? { volumePath } : {}) })
}

type RevertGatewayResult = { serial: string }

export function revertGateway(
  targetEndpoint: string,
  volumePath?: string
): Promise<RevertGatewayResult> {
  return gatewayPost('/revert', { targetEndpoint, ...(volumePath ? { volumePath } : {}) })
}

/**
 * True when the gateway is below the required protocol version or its release
 * differs from the bundled artifact's (getKoboGatewayRelease(), which can lag
 * web's own release when its build cache-hit).
 */
export function gatewayNeedsUpdate(status: GatewayStatus): boolean {
  if (status.version < REQUIRED_GATEWAY_VERSION) return true
  // Native gateways update through Sparkle with their own key.
  if (gatewaySupportsUpdateKey(status)) return false

  const current = getKoboGatewayRelease()
  if (current === 'dev' || status.release === 'dev') return false

  return status.release !== current
}

/** Whether the helper keeps its update key and updates through Sparkle. */
export function gatewaySupportsUpdateKey(status: GatewayStatus): boolean {
  return status.version >= 3
}

type UpdateKeyResult = { updateKey: boolean }

/** Hands the helper its Pocket ID key, which it keeps in the Keychain. */
export function setGatewayKey(token: string): Promise<UpdateKeyResult> {
  return gatewayPost('/key', { token })
}

/** Removes the helper's Pocket ID key from the Keychain. */
export function clearGatewayKey(): Promise<UpdateKeyResult> {
  return gatewayFetch('/key', { method: 'DELETE' })
}
