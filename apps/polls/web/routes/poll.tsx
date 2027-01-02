import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { CopyButton } from '@platform/components/CopyButton'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { fromInput, showDateTime, toInput } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { polls } from '../app'
import { Results } from '../components/Results'
import { pollsApi } from '../lib/api.server'
import { votingPage } from '../lib/votes'

export async function loader(visit: LoaderFunctionArgs) {
  const { request, params } = visit
  const timeZone = visitorTimeZone(request)
  const path = { id: params.id ?? '' }
  const answer = await pollsApi(visit).GET('/{id}', { params: { path } })
  // An address that can't be a poll's is one that doesn't exist.
  if (answer.response.status === 422) throw new Response(null, { status: 404 })
  const poll = answered(visit, answer)
  const shareUrl = new URL(votingPage(poll.shareToken), request.url)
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
  const back = () => redirect(`/${encodeURIComponent(path.id)}`)
  if (form.get('intent') === 'close') {
    answered(visit, await api.PUT('/{id}/closed', { params: { path } }))
    return back()
  }

  const refused = () =>
    data({ error: 'Could not save the deadline. It must be in the future.' }, 400)
  const closesAt = readDeadline(form, visitorTimeZone(visit.request))
  if (closesAt === null) return refused()
  const answer = await api.PUT('/{id}/deadline', { params: { path }, body: { closesAt } })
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
    <AppFrame app={polls}>
      <title>{poll.title}</title>
      <PageHeader
        title={poll.title}
        description={poll.closed ? 'Closed' : pluralize(poll.votes.length, 'vote')}
      />
      <div className="space-y-8">
        {failed && <Alert tone="danger">{failed.error}</Alert>}
        {poll.closed && (
          <Alert tone="info">
            This poll is closed, so no more votes can be added.
            {poll.closesAt && ` Deadline: ${showDateTime(poll.closesAt, timeZone)}.`}
          </Alert>
        )}
        {poll.votes.length === 0 ? (
          <EmptyState>No votes yet. Share the link to collect some.</EmptyState>
        ) : (
          <Results
            options={poll.options}
            votes={poll.votes}
            winners={poll.winners}
            timeZone={timeZone}
          />
        )}
        <Card className="space-y-3">
          <Field label="Link to share" htmlFor="share-link">
            <Input id="share-link" className="ph-no-capture" value={shareUrl} readOnly />
          </Field>
          <div className="flex flex-wrap gap-2">
            <CopyButton target="share-link" />
            <Button asChild variant="secondary">
              <Link href={shareUrl} className="ph-no-capture">
                Open the voting page
              </Link>
            </Button>
          </div>
        </Card>
        {!poll.closed && (
          <Card>
            <DeadlineForm deadline={deadline} />
          </Card>
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
