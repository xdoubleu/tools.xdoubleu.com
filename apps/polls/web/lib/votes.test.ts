import { Answer } from '@/lib/gen/polls/v1/polls_pb'
import { countAnswers } from './votes'

describe('countAnswers', () => {
  it('counts each answer for one option', () => {
    const vote = (answer: Answer) => ({ answers: [{ optionId: 'o', answer }] })
    expect(
      countAnswers(
        [vote(Answer.YES), vote(Answer.YES), vote(Answer.MAYBE), vote(Answer.NO), { answers: [] }],
        'o'
      )
    ).toEqual({ yes: 2, maybe: 1, no: 1 })
  })
})
