import { Answer } from '@/lib/gen/polls/v1/polls_pb'
import { countAnswers, loadStoredVote, saveStoredVote } from '@/lib/polls/votes'

describe('stored vote', () => {
  beforeEach(() => localStorage.clear())

  it('round-trips per token', () => {
    expect(loadStoredVote('t')).toBeNull()
    saveStoredVote('t', { voteId: 'v', secret: 's' })
    expect(loadStoredVote('t')).toEqual({ voteId: 'v', secret: 's' })
    expect(loadStoredVote('other')).toBeNull()
  })

  it('ignores malformed storage', () => {
    localStorage.setItem('polls:vote:t', 'nope')
    expect(loadStoredVote('t')).toBeNull()
    localStorage.setItem('polls:vote:t', '{"voteId":"v"}')
    expect(loadStoredVote('t')).toBeNull()
  })

  it('survives a failing store', () => {
    const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('full')
    })
    expect(() => saveStoredVote('t', { voteId: 'v', secret: 's' })).not.toThrow()
    spy.mockRestore()
  })
})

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
