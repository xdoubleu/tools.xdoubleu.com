import { Answer } from '@/lib/gen/polls/v1/polls_pb'

/** What a browser keeps of its own vote; the secret is the only way to edit it. */
export interface StoredVote {
  voteId: string
  secret: string
}

const key = (token: string) => `polls:vote:${token}`

export function loadStoredVote(token: string): StoredVote | null {
  try {
    const raw = localStorage.getItem(key(token))
    if (raw === null) return null
    const parsed: Partial<StoredVote> = JSON.parse(raw)
    return parsed.voteId && parsed.secret ? { voteId: parsed.voteId, secret: parsed.secret } : null
  } catch {
    return null
  }
}

export function saveStoredVote(token: string, vote: StoredVote): void {
  try {
    localStorage.setItem(key(token), JSON.stringify(vote))
  } catch {
    // Storage full or private browsing: the vote still counts, it just can't be edited later.
  }
}

export const ANSWERS = [
  { value: Answer.YES, label: 'Yes' },
  { value: Answer.MAYBE, label: 'Maybe' },
  { value: Answer.NO, label: 'No' }
] as const

export function countAnswers(
  votes: { answers: { optionId: string; answer: Answer }[] }[],
  optionId: string
): Record<'yes' | 'maybe' | 'no', number> {
  const counts = { yes: 0, maybe: 0, no: 0 }
  for (const vote of votes) {
    const a = vote.answers.find((x) => x.optionId === optionId)?.answer
    if (a === Answer.YES) counts.yes++
    else if (a === Answer.MAYBE) counts.maybe++
    else if (a === Answer.NO) counts.no++
  }
  return counts
}
