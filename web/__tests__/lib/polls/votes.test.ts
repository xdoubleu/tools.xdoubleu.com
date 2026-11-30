import 'fake-indexeddb/auto'
import { Answer } from '@/lib/gen/polls/v1/polls_pb'
import { countAnswers, loadStoredVote, saveStoredVote } from '@/lib/polls/votes'

describe('stored vote', () => {
  it('round-trips per token', async () => {
    expect(await loadStoredVote('t')).toBeNull()
    await saveStoredVote('t', { voteId: 'v', secret: 's' })
    expect(await loadStoredVote('t')).toEqual({ voteId: 'v', secret: 's' })
    expect(await loadStoredVote('other')).toBeNull()
  })

  it('ignores a malformed entry', async () => {
    await saveStoredVote('bad', { voteId: 'v', secret: '' })
    expect(await loadStoredVote('bad')).toBeNull()
  })

  it('reads nothing when storage is unavailable', async () => {
    vi.stubGlobal('indexedDB', undefined)
    expect(await loadStoredVote('t')).toBeNull()
    await expect(saveStoredVote('t', { voteId: 'v', secret: 's' })).resolves.toBeUndefined()
    vi.unstubAllGlobals()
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
