import type { Schemas } from './api.server'
import { ANSWERS } from './votes'

type Option = Schemas['Option']
type VoteAnswer = Schemas['VoteAnswer']

export const MAX_NAME = 50

/** What the form holds: answers by option id, as the radio buttons send them. */
export interface VoteFields {
  name: string
  answers: Record<string, string | undefined>
}

export const answerField = (optionId: string) => `answer-${optionId}`

export function voteFields(vote: Schemas['Vote'] | undefined): VoteFields {
  return {
    name: vote?.name ?? '',
    answers: Object.fromEntries((vote?.answers ?? []).map((a) => [a.optionId, a.answer]))
  }
}

export function readFields(form: FormData, options: Option[]): VoteFields {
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
export function completeAnswers(fields: VoteFields, options: Option[]): VoteAnswer[] | null {
  if (!fields.name) return null
  const answers: VoteAnswer[] = []
  for (const { id } of options) {
    const chosen = ANSWERS.find((a) => a.value === fields.answers[id])
    if (!chosen) return null
    answers.push({ optionId: id, answer: chosen.value })
  }
  return answers
}
