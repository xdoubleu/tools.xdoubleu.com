import { type LoaderFunctionArgs } from 'react-router'

/** What the browser needs to record how someone uses a page. */
export type Analytics = { key: string; host: string; userId: string }

/**
 * Only for a person the gateway has signed in. Without an account nobody agreed to
 * being recorded; without a key, as on a developer's machine, nothing is recorded.
 */
export function analyticsFor({ request }: Pick<LoaderFunctionArgs, 'request'>): Analytics | null {
  const userId = request.headers.get('x-user-id')
  const { POSTHOG_KEY: key, POSTHOG_HOST: host } = process.env
  return userId && key && host ? { key, host, userId } : null
}
