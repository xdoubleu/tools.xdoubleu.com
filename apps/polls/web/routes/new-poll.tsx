import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { polls } from '../app'
import { pollsApi } from '../lib/api.server'
import {
  EMPTY_POLL,
  MAX_OPTIONS,
  newPoll,
  readPollFields,
  withMoreDates,
  withoutDate
} from '../lib/newPoll'

/** Asks for the polls only to send someone without access away before they fill in the form. */
export async function loader(visit: LoaderFunctionArgs) {
  answered(visit, await pollsApi(visit).GET('/'))
  return { timeZone: visitorTimeZone(visit.request) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const fields = readPollFields(form)
  const intent = form.get('intent')
  if (intent === 'more-dates') return { fields: withMoreDates(fields), error: '' }
  if (typeof intent === 'string' && intent.startsWith('remove-date:')) {
    const index = Number(intent.slice('remove-date:'.length))
    return { fields: withoutDate(fields, index), error: '' }
  }

  const poll = newPoll(fields, visitorTimeZone(visit.request))
  if ('error' in poll) return data({ fields, error: poll.error }, 400)
  const answer = await pollsApi(visit).POST('/', { body: poll })
  if (answer.response.status === 422) {
    return data(
      { fields, error: 'Could not create the poll. A deadline must be in the future.' },
      400
    )
  }
  return redirect(`/${answered(visit, answer).id}`)
}

export default function NewPollPage() {
  const { timeZone } = useLoaderData<typeof loader>()
  const { fields, error } = useActionData<typeof action>() ?? { fields: EMPTY_POLL, error: '' }

  return (
    <AppFrame app={polls} current="/new">
      <title>New poll</title>
      <PageHeader title="New poll" description="Pick a few dates, then share the link." />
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
            <div key={i} className="flex items-center gap-2">
              <Input
                type="datetime-local"
                name="date"
                aria-label={`Date ${i + 1}`}
                defaultValue={date}
              />
              {fields.dates.length > 1 && (
                <Button
                  type="submit"
                  variant="secondary"
                  name="intent"
                  value={`remove-date:${i}`}
                  formNoValidate
                  aria-label={`Remove date ${i + 1}`}
                >
                  Remove
                </Button>
              )}
            </div>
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
    </AppFrame>
  )
}
