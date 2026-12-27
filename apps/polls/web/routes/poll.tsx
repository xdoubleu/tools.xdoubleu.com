import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { fromInput, showDateTime, toInput } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import ResultsGrid from '../components/ResultsGrid'
import { pollsApi } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { request, params } = visit
  const timeZone = visitorTimeZone(request)
  const path = { id: params.id ?? '' }
  const poll = answered(visit, await pollsApi(visit).GET('/polls/{id}', { params: { path } }))
  const shareUrl = new URL(`/polls/vote/${encodeURIComponent(poll.shareToken)}`, request.url)
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') shareUrl.protocol = 'https:'
  return {
    poll,
    shareUrl: shareUrl.href,
    deadline: toInput(poll.closesAt ?? '', timeZone),
    timeZone
  }
}

/** The deadline from the form: undefined for none, null when it is not a date. */
function readDeadline(form: FormData, timeZone: string): string | undefined | null {
  const deadline = form.get('deadline')
  try {
    return fromInput(typeof deadline === 'string' ? deadline : '', timeZone) || undefined
  } catch {
    return null
  }
}

export async function action(visit: ActionFunctionArgs) {
  const path = { id: visit.params.id ?? '' }
  const form = await visit.request.formData()
  const api = pollsApi(visit)
  const back = () => redirect(`/polls/${encodeURIComponent(path.id)}`)
  if (form.get('intent') === 'close') {
    answered(visit, await api.PUT('/polls/{id}/closed', { params: { path } }))
    return back()
  }

  const refused = () =>
    data({ error: 'Could not save the deadline. It must be in the future.' }, 400)
  const closesAt = readDeadline(form, visitorTimeZone(visit.request))
  if (closesAt === null) return refused()
  const answer = await api.PUT('/polls/{id}/deadline', { params: { path }, body: { closesAt } })
  if (answer.response.status === 422) return refused()
  answered(visit, answer)
  return back()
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
            {poll.closesAt && ` Deadline: ${showDateTime(poll.closesAt, timeZone)}.`}
          </Alert>
        ) : (
          <DeadlineForm deadline={deadline} />
        )}
        {poll.votes.length === 0 ? (
          <EmptyState>No votes yet. Share the link to collect some.</EmptyState>
        ) : (
          <ResultsGrid
            options={poll.options}
            votes={poll.votes}
            winners={poll.winners}
            timeZone={timeZone}
          />
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </PageContainer>
  )
}
