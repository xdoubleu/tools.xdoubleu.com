import { useRouteParams } from '@/hooks/navigation'
import { useSharedPoll } from '@/hooks/usePolls'
import ResultsGrid from '@/components/polls/ResultsGrid'
import VoteForm from '@/components/polls/VoteForm'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { ErrorState, LoadingState } from '@/components/ui/states'

export default function SharedPollClient() {
  const { token } = useRouteParams<{ token: string }>()
  const { data, error, isLoading } = useSharedPoll(token)
  const poll = data?.poll

  return (
    <PageContainer size="form">
      <PageHeader
        title={poll?.title ?? 'Poll'}
        description="Pick what works for you for each option."
      />
      {isLoading && <LoadingState placement="page" label="poll" />}
      {error && <ErrorState placement="page" what="poll" />}
      {poll && (
        <div className="space-y-6">
          <VoteForm token={token} poll={poll} />
          {poll.votes.length > 0 && <ResultsGrid options={poll.options} votes={poll.votes} />}
        </div>
      )}
    </PageContainer>
  )
}
