import { Code, ConnectError } from '@connectrpc/connect'
import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { apiClient, showRefusal } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { PollsService } from '@/lib/gen/polls/v1/polls_pb'
import { EMPTY_POLL, MAX_OPTIONS, newPoll, readPollFields, withMoreDates } from '../lib/newPoll'

/** Asks for the polls only to send someone without access away before they fill in the form. */
export async function loader(visit: LoaderFunctionArgs) {
  await apiClient(PollsService, visit).listPolls({}).catch(showRefusal(visit))
  return { timeZone: visitorTimeZone(visit.request) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const fields = readPollFields(form)
  if (form.get('intent') === 'more-dates') return { fields: withMoreDates(fields), error: '' }

  const poll = newPoll(fields, visitorTimeZone(visit.request))
  if ('error' in poll) return data({ fields, error: poll.error }, 400)
  try {
    const created = await apiClient(PollsService, visit).createPoll(poll)
    return redirect(`/polls/${created.poll?.id ?? ''}`)
  } catch (error) {
    if (ConnectError.from(error).code !== Code.InvalidArgument) showRefusal(visit)(error)
    return data(
      { fields, error: 'Could not create the poll. A deadline must be in the future.' },
      400
    )
  }
}

export default function NewPollPage() {
  const { timeZone } = useLoaderData<typeof loader>()
  const { fields, error } = useActionData<typeof action>() ?? { fields: EMPTY_POLL, error: '' }

  return (
    <PageContainer size="form">
      <title>New poll</title>
      <PageHeader
        title="New poll"
        breadcrumb={[{ label: 'Polls', href: '/polls' }, { label: 'New poll' }]}
      />
      <form method="post" className="space-y-4">
        <Field label="Title" htmlFor="title">
          <Input
            id="title"
            name="title"
            defaultValue={fields.title}
            maxLength={200}
            placeholder="Board game night"
            required
          />
        </Field>
        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">Dates and times</legend>
          <p className="text-sm text-muted">Leave a date empty to skip it.</p>
          <TimeZoneNote timeZone={timeZone} />
          {fields.dates.map((date, i) => (
            <Input
              key={i}
              type="datetime-local"
              name="date"
              aria-label={`Date ${i + 1}`}
              defaultValue={date}
            />
          ))}
        </fieldset>
        <Field label="Deadline (optional)" htmlFor="closes-at">
          <Input
            id="closes-at"
            name="closes-at"
            type="datetime-local"
            defaultValue={fields.closesAt}
          />
        </Field>
        <Checkbox
          id="hide-participants"
          name="hide-participants"
          label="Hide voters' names from other voters (you still see everyone)"
          defaultChecked={fields.hideParticipants}
        />
        {error && <Alert tone="danger">{error}</Alert>}
        <div className="flex flex-wrap gap-2">
          {/* The first button is the one Enter presses. */}
          <Button type="submit">Create poll</Button>
          {fields.dates.length < MAX_OPTIONS && (
            <Button
              type="submit"
              variant="secondary"
              name="intent"
              value="more-dates"
              formNoValidate
            >
              Add more dates
            </Button>
          )}
        </div>
      </form>
    </PageContainer>
  )
}
