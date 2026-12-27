import { redirect, type LoaderFunctionArgs } from 'react-router'
import { movedVote } from '../lib/voteCookie.server'
import { votingPage } from '../lib/votes'

/** Links to the voting page from before it moved: they keep working, with the vote someone cast. */
async function moved({ request, params }: LoaderFunctionArgs) {
  const token = String(params.token)
  const headers = new Headers()
  for (const cookie of await movedVote(request, token)) headers.append('Set-Cookie', cookie)
  // 307, so that a form someone still had open arrives too.
  return redirect(votingPage(token) + new URL(request.url).search, { status: 307, headers })
}

export const loader = (visit: LoaderFunctionArgs) => moved(visit)
export const action = (visit: LoaderFunctionArgs) => moved(visit)
