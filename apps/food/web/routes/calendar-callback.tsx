import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { CopyButton } from '@platform/components/CopyButton'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { food } from '../app'
import { finishCalendarKey } from '../lib/calendar.server'

/** Pocket ID sends the visitor back here with the answer for their calendar key. */
export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams
  const state = query.get('state') ?? ''
  const code = query.get('code') ?? ''
  if (!state || !code) return { url: '', plan: '', error: 'That calendar link could not be made.' }
  const made = await finishCalendarKey(visit, state, code)
  if (!made) return { url: '', plan: '', error: 'That calendar link could not be made.' }
  const url = new URL(
    `/mealplans/ical/${encodeURIComponent(made.token)}/${made.plan}.ics`,
    visit.request.url
  )
  // TLS ends at the proxy, so the server itself is asked over http.
  if (process.env.NODE_ENV === 'production') url.protocol = 'https:'
  return { url: url.href, plan: made.plan, error: '' }
}

export default function CalendarCallbackPage() {
  const { url, plan, error } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={food}>
      <title>Calendar link</title>
      <PageHeader title="Calendar link" />
      {error ? (
        <Alert tone="danger">{error}</Alert>
      ) : (
        <div className="max-w-md space-y-4">
          <Field label="Add this link to your calendar app" htmlFor="calendar-link">
            {/* Whoever has the link can read the plan, so it is never recorded. */}
            <div className="flex flex-wrap gap-2">
              <Input
                id="calendar-link"
                className="ph-no-capture min-w-0 flex-1"
                value={url}
                readOnly
              />
              <CopyButton target="calendar-link" />
            </div>
          </Field>
          <p className="text-sm text-muted">
            Making another link later does not replace this one. To withdraw all your calendar
            links, remove the calendar app in Pocket ID.
          </p>
          <Button asChild variant="secondary">
            <a href={`/?plan=${plan}&calendar=`}>Back to the meal plan</a>
          </Button>
        </div>
      )}
    </AppFrame>
  )
}
