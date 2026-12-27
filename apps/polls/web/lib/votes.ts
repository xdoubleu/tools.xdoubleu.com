import type { Schemas } from './api.server'

export type Answer = Schemas['VoteAnswer']['answer']

/** What a browser keeps of its own vote; the secret is the only way to edit it. */
export interface StoredVote {
  voteId: string
  secret: string
}

export const ANSWERS = [
  { value: 'yes', label: 'Yes' },
  { value: 'maybe', label: 'Maybe' },
  { value: 'no', label: 'No' }
] as const

type Votes = Pick<Schemas['Vote'], 'answers'>[]

export function countAnswers(votes: Votes, optionId: string): Record<Answer, number> {
  const counts = { yes: 0, maybe: 0, no: 0 }
  for (const vote of votes) {
    const answer = vote.answers.find((a) => a.optionId === optionId)?.answer
    if (answer) counts[answer]++
  }
  return counts
}

type Voters = { label: string; names: string[] }

/** Who gave which answer for a date; answers nobody gave are left out. */
export function votersByAnswer(votes: Schemas['Vote'][], optionId: string): Voters[] {
  const answerOf = (vote: Schemas['Vote']) =>
    vote.answers.find((a) => a.optionId === optionId)?.answer
  return [...ANSWERS, { value: undefined, label: 'No answer' }]
    .map(({ value, label }) => ({
      label,
      names: votes.filter((v) => answerOf(v) === value).map((v) => v.name)
    }))
    .filter(({ names }) => names.length > 0)
}

/** Where someone votes, for whoever has the link. */
export const votingPage = (token: string) => `/vote/${encodeURIComponent(token)}`
