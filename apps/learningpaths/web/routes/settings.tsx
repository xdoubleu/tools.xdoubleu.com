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
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { showDateTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection } from '@/components/ui/settings-section'
import { learningPaths } from '../app'
import { TodoistConnection } from '../components/TodoistConnection'
import { pathsApi } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const todoist = answered(visit, await pathsApi(visit).GET('/learningpaths/todoist'))
  const timeZone = visitorTimeZone(visit.request)
  return {
    todoist,
    timeZone,
    connectedAt: todoist.connectedAt ? showDateTime(todoist.connectedAt, timeZone) : '',
    failed: new URL(visit.request.url).searchParams.has('todoist_error')
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = pathsApi(visit)
  if (text(form, 'intent') === 'disconnect') {
    accepted(visit, await api.DELETE('/learningpaths/todoist/connection'))
    return redirect('/settings')
  }
  // Not a redirect: the pages' security rules don't let a form lead to another site.
  const { url } = answered(visit, await api.POST('/learningpaths/todoist/connection'))
  return data({ url })
}

export default function SettingsPage() {
  const { todoist, connectedAt, timeZone, failed } = useLoaderData<typeof loader>()
  const started = useActionData<typeof action>()
  return (
    <AppFrame app={learningPaths} current="/settings">
      <title>Learning paths settings</title>
      <PageHeader title="Settings" />
      <SettingsSection
        title="Todoist"
        description="Reminders in your own Todoist: every path gets a section in one “Learning paths” project, holding only its next step, and only one task of each type is open at a time. Completing a task there doesn’t check the step off here."
      >
        {failed && <Alert tone="danger">Connecting Todoist failed. Please try again.</Alert>}
        {todoist.available ? (
          <TodoistConnection todoist={todoist} connectedAt={connectedAt} url={started?.url} />
        ) : (
          <p className="text-sm text-muted">
            Todoist can’t be reached from here yet. Connect or disconnect it on the current Learning
            paths pages.
          </p>
        )}
        {connectedAt && <TimeZoneNote timeZone={timeZone} />}
      </SettingsSection>
    </AppFrame>
  )
}
