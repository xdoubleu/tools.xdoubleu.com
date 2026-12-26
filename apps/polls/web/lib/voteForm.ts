import { Answer, type PollOption, type Vote } from '@/lib/gen/polls/v1/polls_pb'

export const MAX_NAME = 50

/** What the form holds: answers by option id, as the radio buttons send them. */
export interface VoteFields {
  name: string
  answers: Record<string, string | undefined>
}

type AnswerInput = { optionId: string; answer: Answer }

const VALID = new Set([Answer.YES, Answer.MAYBE, Answer.NO].map(String))

export const answerField = (optionId: string) => `answer-${optionId}`

export function voteFields(vote: Vote | undefined): VoteFields {
  return {
    name: vote?.name ?? '',
    answers: Object.fromEntries((vote?.answers ?? []).map((a) => [a.optionId, String(a.answer)]))
  }
}

export function readFields(form: FormData, options: PollOption[]): VoteFields {
  const text = (key: string) => {
    const value = form.get(key)
    return typeof value === 'string' ? value : ''
  }
  return {
    name: text('name').trim(),
    answers: Object.fromEntries(options.map((o) => [o.id, text(answerField(o.id))]))
  }
}

/** The answers to send, or null when the name or an answer is missing. */
export function completeAnswers(fields: VoteFields, options: PollOption[]): AnswerInput[] | null {
  if (!fields.name) return null
  const answers: AnswerInput[] = []
  for (const { id } of options) {
    const value = fields.answers[id] ?? ''
    if (!VALID.has(value)) return null
    answers.push({ optionId: id, answer: Number(value) as Answer })
  }
  return answers
}
