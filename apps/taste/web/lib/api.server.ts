import { answered, apiClient, type Visit } from '@platform/lib/api.server'
import { isSharedList, LIST_PARAM } from '@/lib/listScope'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Taste for the visitor. */
export const tasteApi = (visit: Visit) => apiClient<paths>(visit)

/** Whether a page is about the family's list, which its address says. */
export const isShared = ({ request }: Visit) =>
  isSharedList(new URL(request.url).searchParams.get(LIST_PARAM))

/** How the API calls that list. */
export const listQuery = (shared: boolean) => ({ list: shared ? 'family' : 'mine' }) as const

type Outcome = { response: Response }

const PROBLEMS: Record<number, string | undefined> = {
  409: 'There is no profile to write picks from yet.',
  429: 'This was refreshed less than six hours ago. Try again later.',
  503: 'Profiles and picks can’t be written here yet.'
}

/** Why a refresh didn't start; nothing when it did. */
export function refreshProblem(visit: Visit, outcome: Outcome): string | undefined {
  const problem = PROBLEMS[outcome.response.status]
  if (!problem) saveProblem(visit, outcome)
  return problem
}

/**
 * What to say when another app or iTunes was away during a change; nothing when it worked.
 * A refusal shows the page that goes with it.
 */
export function saveProblem(visit: Visit, { response }: Outcome): string | undefined {
  if (response.ok) return undefined
  if (response.status >= 500) return 'That didn’t save. Try again.'
  return answered<undefined>(visit, { response })
}
