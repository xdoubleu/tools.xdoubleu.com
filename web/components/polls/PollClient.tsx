import { Link2 } from 'lucide-react'
import { useRouteParams } from '@/hooks/navigation'
import { useCopyFeedback } from '@/hooks/useCopyFeedback'
import { usePoll } from '@/hooks/usePolls'
import ResultsGrid from '@/components/polls/ResultsGrid'
import { Button } from '@/components/ui/button'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'

export default function PollClient() {
  const { id } = useRouteParams<{ id: string }>()
  const { data, error, isLoading } = usePoll(id)
  const { copy, copied, failed } = useCopyFeedback()
  const poll = data?.poll

  return (
    <PageContainer size="wide">
      <PageHeader
        title={poll?.title ?? 'Poll'}
        breadcrumb={[{ label: 'Polls', href: '/polls' }, { label: poll?.title ?? 'Poll' }]}
        actions={
          poll && (
            <Button
              variant="secondary"
              onClick={() => void copy(`${window.location.origin}/polls/vote/${poll.shareToken}`)}
            >
              <Link2 aria-hidden className="size-4" />
              {copied ? 'Copied!' : failed ? 'Copy failed' : 'Copy share link'}
            </Button>
          )
        }
      />
      {isLoading && <LoadingState placement="page" label="poll" />}
      {error && <ErrorState placement="page" what="poll" />}
      {poll && poll.votes.length === 0 && (
        <EmptyState placement="page">No votes yet. Share the link to collect some.</EmptyState>
      )}
      {poll && poll.votes.length > 0 && <ResultsGrid options={poll.options} votes={poll.votes} />}
    </PageContainer>
  )
}
