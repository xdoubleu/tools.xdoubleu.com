import useSWR, { mutate } from 'swr'
import { createServiceClient } from '@/lib/client'
import {
  PollsService,
  PublicPollsService,
  type Answer,
  type GetPollResponse,
  type GetSharedPollResponse,
  type ListPollsResponse
} from '@/lib/gen/polls/v1/polls_pb'
import { swrKeys } from '@/lib/swrKeys'

export interface AnswerInput {
  optionId: string
  answer: Answer
}

export function usePolls() {
  const client = createServiceClient(PollsService)
  return useSWR<ListPollsResponse, Error>(swrKeys.polls, () => client.listPolls({}))
}

export function usePoll(id: string) {
  const client = createServiceClient(PollsService)
  return useSWR<GetPollResponse, Error>(swrKeys.poll(id), () => client.getPoll({ id }))
}

export function useCreatePoll() {
  const client = createServiceClient(PollsService)
  return async (
    title: string,
    optionStartsAt: string[],
    hideParticipants = false,
    closesAt = ''
  ) => {
    const res = await client.createPoll({ title, optionStartsAt, hideParticipants, closesAt })
    await mutate(swrKeys.polls)
    return res.poll
  }
}

/** Owner actions on one poll; each refreshes the poll and the list. */
export function usePollActions(id: string) {
  const client = createServiceClient(PollsService)
  const refresh = async () => {
    await Promise.all([mutate(swrKeys.poll(id)), mutate(swrKeys.polls)])
  }
  return {
    /** An empty closesAt removes the deadline. */
    setDeadline: async (closesAt: string) => {
      await client.setDeadline({ id, closesAt })
      await refresh()
    },
    close: async () => {
      await client.closePoll({ id })
      await refresh()
    }
  }
}

export function useSharedPoll(token: string) {
  const client = createServiceClient(PublicPollsService)
  return useSWR<GetSharedPollResponse, Error>(swrKeys.sharedPoll(token), () =>
    client.getSharedPoll({ token })
  )
}

export function useVoteActions(token: string) {
  const client = createServiceClient(PublicPollsService)
  return {
    cast: async (name: string, answers: AnswerInput[]) => {
      const res = await client.castVote({ token, name, answers })
      await mutate(swrKeys.sharedPoll(token))
      return res
    },
    update: async (voteId: string, voteSecret: string, name: string, answers: AnswerInput[]) => {
      const res = await client.updateVote({ token, voteId, voteSecret, name, answers })
      await mutate(swrKeys.sharedPoll(token))
      return res
    }
  }
}
