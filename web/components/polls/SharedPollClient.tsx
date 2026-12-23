import { useEffect, useState } from 'react'
import { useRouteParams } from '@/hooks/navigation'
import { useSharedPoll } from '@/hooks/usePolls'
import ResultsGrid, { TallyTable } from '@/components/polls/ResultsGrid'
import VoteForm from '@/components/polls/VoteForm'
import { Alert } from '@/components/ui/alert'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { loadStoredVote, type StoredVote } from '@/lib/polls/votes'
import { ErrorState, LoadingState } from '@/components/ui/states'

type SharedPollRouteParams = { token: string }

export default function SharedPollClient() {
  const { token } = useRouteParams<SharedPollRouteParams>()
  const { data, error, isLoading } = useSharedPoll(token)
  const poll = data?.poll
  // undefined until read, so the form starts with this browser's vote filled in.
  const [stored, setStored] = useState<StoredVote | null>()

  useEffect(() => {
    let live = true
    void loadStoredVote(token).then((v) => live && setStored(v))
    return () => {
      live = false
    }
  }, [token])

  return (
    <PageContainer size="form">
      <PageHeader
        title={poll?.title ?? 'Poll'}
        description={poll?.closed ? undefined : 'Pick what works for you for each option.'}
      />
      {isLoading && <LoadingState placement="page" label="poll" />}
      {error && <ErrorState placement="page" what="poll" />}
      {poll && stored !== undefined && (
        <div className="space-y-6">
          {poll.closed ? (
            <Alert tone="info">This poll is closed, so no more votes can be added.</Alert>
          ) : (
            <VoteForm token={token} poll={poll} stored={stored} />
          )}
          {poll.hideParticipants ? (
            <TallyTable
              options={poll.options}
              tallies={poll.tallies}
              winners={poll.winnerOptionIds}
            />
          ) : (
            poll.votes.length > 0 && (
              <ResultsGrid
                options={poll.options}
                votes={poll.votes}
                winners={poll.winnerOptionIds}
              />
            )
          )}
        </div>
      )}
    </PageContainer>
  )
}
