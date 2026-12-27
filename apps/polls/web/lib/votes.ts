import { Answer } from '@/lib/gen/polls/v1/polls_pb'

/** What a browser keeps of its own vote; the secret is the only way to edit it. */
export interface StoredVote {
  voteId: string
  secret: string
}

export const ANSWERS = [
  { value: Answer.YES, label: 'Yes' },
  { value: Answer.MAYBE, label: 'Maybe' },
  { value: Answer.NO, label: 'No' }
] as const

type CountAnswersVoteAnswer = { optionId: string; answer: Answer }

type CountAnswersVote = { answers: CountAnswersVoteAnswer[] }

export function countAnswers(
  votes: CountAnswersVote[],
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
