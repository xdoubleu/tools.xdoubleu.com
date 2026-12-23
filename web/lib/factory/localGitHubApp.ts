import { getApiUrl } from '@/lib/env'
import { swrKeys } from '@/lib/swrKeys'

/** What the Wardkeep app reports of its GitHub App; the key is never sent back. */
export interface GitHubAppStatus {
  configured: boolean
  appId?: string
  webhook: boolean
  reason?: string
}

/** Reads or saves the local app's GitHub App. */
export async function sendLocalGitHubApp(method: string, body?: unknown): Promise<GitHubAppStatus> {
  const res = await fetch(`${getApiUrl()}${swrKeys.localGitHubApp}`, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body)
  })
  if (!res.ok) throw new Error((await res.text()).trim() || 'Could not save')
  return res.json()
}
