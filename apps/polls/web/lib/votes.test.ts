import { countAnswers, type Answer } from './votes'

describe('countAnswers', () => {
  it('counts each answer for one option', () => {
    const vote = (answer: Answer) => ({ answers: [{ optionId: 'o', answer }] })
    expect(
      countAnswers([vote('yes'), vote('yes'), vote('maybe'), vote('no'), { answers: [] }], 'o')
    ).toEqual({ yes: 2, maybe: 1, no: 1 })
  })
})
