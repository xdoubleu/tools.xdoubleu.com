import { Code, ConnectError } from '@connectrpc/connect'
import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { apiClient, showRefusal } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { formatDateTime } from '@/lib/dates'
import { PollsService } from '@/lib/gen/polls/v1/polls_pb'
import ResultsGrid from '../components/ResultsGrid'
import { TimeZoneNote } from '../components/TimeZoneNote'
import { deadlineInputValue, deadlineInstant } from '../lib/deadline'
import { timeZone } from '../lib/timeZone.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { request, params } = visit
  const { poll } = await apiClient(PollsService, visit)
    .getPoll({ id: params.id ?? '' })
    .catch(showRefusal(visit))
  if (!poll) throw new Error('the API sent no poll')
  const shareUrl = new URL(`/polls/vote/${encodeURIComponent(poll.shareToken)}`, request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') shareUrl.protocol = 'https:'
  return {
    poll,
    shareUrl: shareUrl.href,
    deadline: deadlineInputValue(poll.closesAt),
    timeZone: timeZone()
  }
}

export async function action(visit: ActionFunctionArgs) {
  const id = visit.params.id ?? ''
  const form = await visit.request.formData()
  const client = apiClient(PollsService, visit)
  try {
    if (form.get('intent') === 'close') {
      await client.closePoll({ id })
    } else {
      const deadline = form.get('deadline')
      await client.setDeadline({
        id,
        closesAt: deadlineInstant(typeof deadline === 'string' ? deadline : '')
      })
    }
    return redirect(`/polls/${encodeURIComponent(id)}`)
  } catch (error) {
    const refused =
      error instanceof RangeError || ConnectError.from(error).code === Code.InvalidArgument
    if (!refused) showRefusal(visit)(error)
    return data({ error: 'Could not save the deadline. It must be in the future.' }, 400)
  }
}

type DeadlineFormProps = { deadline: string }

/** Moves the deadline, or closes the poll right away. */
function DeadlineForm({ deadline }: DeadlineFormProps) {
  return (
    <form method="post" className="space-y-2">
      <Field label="Deadline" htmlFor="deadline">
        <Input id="deadline" name="deadline" type="datetime-local" defaultValue={deadline} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" variant="secondary">
          Save deadline
        </Button>
        <Button type="submit" variant="secondary" name="intent" value="close" formNoValidate>
          Close poll now
        </Button>
      </div>
    </form>
  )
}

export default function PollPage() {
  const { poll, shareUrl, deadline, timeZone } = useLoaderData<typeof loader>()
  const failed = useActionData<typeof action>()

  return (
    <PageContainer size="wide">
      <title>{poll.title}</title>
      <PageHeader
        title={poll.title}
        breadcrumb={[{ label: 'Polls', href: '/polls' }, { label: poll.title }]}
      />
      <div className="space-y-6">
        <Field label="Link to share" htmlFor="share-link">
          <Input id="share-link" value={shareUrl} readOnly />
        </Field>
        <Button asChild variant="secondary">
          <Link href={shareUrl}>Open the voting page</Link>
        </Button>
        {failed && <Alert tone="danger">{failed.error}</Alert>}
        {poll.closed ? (
          <Alert tone="info">
            This poll is closed, so no more votes can be added.
            {poll.closesAt && ` Deadline: ${formatDateTime(poll.closesAt)}.`}
          </Alert>
        ) : (
          <DeadlineForm deadline={deadline} />
        )}
        {poll.votes.length === 0 ? (
          <EmptyState>No votes yet. Share the link to collect some.</EmptyState>
        ) : (
          <ResultsGrid options={poll.options} votes={poll.votes} winners={poll.winnerOptionIds} />
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </PageContainer>
  )
}
