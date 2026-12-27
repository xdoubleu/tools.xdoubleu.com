import { createCookie } from 'react-router'
import { votingPage, type StoredVote } from './votes'

const YEAR = 365 * 24 * 60 * 60

// The secret is the only way to edit a vote, so scripts can't read it, and it is
// sent only to its own poll's page.
const cookie = createCookie('poll-vote', {
  httpOnly: true,
  sameSite: 'lax',
  secure: process.env.NODE_ENV === 'production',
  maxAge: YEAR
})

export async function readVote(request: Request): Promise<StoredVote | null> {
  const found: unknown = await cookie.parse(request.headers.get('Cookie'))
  if (typeof found !== 'object' || found === null) return null
  const { voteId, secret } = found as Partial<StoredVote>
  return voteId && secret ? { voteId, secret } : null
}

export function voteCookie(token: string, vote: StoredVote): Promise<string> {
  return cookie.serialize(vote, { path: votingPage(token) })
}

/** For a vote from before the voting page moved: the browser keeps it for the new address. */
export async function movedVote(request: Request, token: string): Promise<string[]> {
  const vote = await readVote(request)
  if (!vote) return []
  const old = { path: `/polls${votingPage(token)}`, maxAge: 0 }
  return [await voteCookie(token, vote), await cookie.serialize('', old)]
}
