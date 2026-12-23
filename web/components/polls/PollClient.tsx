import { useState } from 'react'
import { Link2 } from 'lucide-react'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useRouteParams } from '@/hooks/navigation'
import { useCopyFeedback } from '@/hooks/useCopyFeedback'
import { usePoll, usePollActions } from '@/hooks/usePolls'
import ResultsGrid from '@/components/polls/ResultsGrid'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { formatDateTime } from '@/lib/dates'
import { deadlineInputValue, deadlineInstant } from '@/lib/polls/deadline'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'

type CloseControlsProps = { id: string; closesAt: string }

/** Closes the poll by hand or moves its deadline. */
function CloseControls({ id, closesAt }: CloseControlsProps) {
  const actions = usePollActions(id)
  const { run, pending, error } = useAsyncAction()
  // undefined until edited, so it follows the poll until then.
  const [draft, setDraft] = useState<string>()
  const value = draft ?? deadlineInputValue(closesAt)

  return (
    <div className="space-y-2">
      <Field label="Deadline" htmlFor="poll-deadline">
        <div className="flex items-center gap-2">
          <Input
            id="poll-deadline"
            type="datetime-local"
            value={value}
            onChange={(e) => setDraft(e.target.value)}
          />
          <Button
            variant="secondary"
            disabled={pending || value === deadlineInputValue(closesAt)}
            onClick={() =>
              void run(async () => {
                await actions.setDeadline(deadlineInstant(value))
                setDraft(undefined)
              }, 'Could not save the deadline.')
            }
          >
            Save deadline
          </Button>
        </div>
      </Field>
      <Button
        variant="secondary"
        disabled={pending}
        onClick={() => void run(actions.close, 'Could not close the poll.')}
      >
        Close poll now
      </Button>
      {error && <Alert tone="danger">{error}</Alert>}
    </div>
  )
}

type PollRouteParams = { id: string }

export default function PollClient() {
  const { id } = useRouteParams<PollRouteParams>()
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
      {poll &&
        (poll.closed ? (
          <Alert tone="info">
            {`This poll is closed, so no more votes can be added.${
              poll.closesAt ? ` Deadline: ${formatDateTime(poll.closesAt)}.` : ''
            }`}
          </Alert>
        ) : (
          <CloseControls id={poll.id} closesAt={poll.closesAt} />
        ))}
      {poll && poll.votes.length === 0 && (
        <EmptyState placement="page">No votes yet. Share the link to collect some.</EmptyState>
      )}
      {poll && poll.votes.length > 0 && (
        <ResultsGrid options={poll.options} votes={poll.votes} winners={poll.winnerOptionIds} />
      )}
    </PageContainer>
  )
}
