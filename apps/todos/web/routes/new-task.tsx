import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { formatDate } from '@/lib/dates'
import { todos } from '../app'
import { QuickAddPreview } from '../components/QuickAddPreview'
import { isBoardVisit, todosApi, type Schemas } from '../lib/api.server'
import { text } from '../lib/forms'
import { listAt, listBefore } from '../lib/lists'
import { todayIn } from '../lib/today'

interface Attempt {
  line: string
  back: string
  parsed?: Schemas['Parsed']
  error?: string
}

/** Asks for the projects only to send someone without access away before they type. */
export async function loader(visit: LoaderFunctionArgs) {
  answered(visit, await todosApi(visit).GET('/projects'))
  const timeZone = visitorTimeZone(visit.request)
  return { back: listBefore(visit.request).href, today: todayIn(timeZone), timeZone }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const line = text(form, 'line')
  const back = listAt(text(form, 'back')).href
  const refused = (error: string) => data<Attempt>({ line, back, error }, 400)
  if (!line) return refused('Write what needs doing.')

  const api = todosApi(visit, isBoardVisit(visit.request) || back === '/board')
  const body = { text: line, today: todayIn(visitorTimeZone(visit.request)) }
  if (text(form, 'intent') === 'preview') {
    const parsed = answered(visit, await api.POST('/quick-add/preview', { body }))
    return data<Attempt>({ line, back, parsed })
  }
  const answer = await api.POST('/quick-add', { body })
  if (answer.response.status === 422) {
    return refused('Could not add the task. It needs a title next to its shortcuts.')
  }
  accepted(visit, answer)
  return redirect(back)
}

export default function NewTaskPage() {
  const { back, today, timeZone } = useLoaderData<typeof loader>()
  const attempt: Attempt = useActionData<typeof action>() ?? { line: '', back }

  return (
    <AppFrame app={todos} current="/new">
      <title>Add task</title>
      <PageHeader title="Add task" />
      <form method="post" className="space-y-4">
        <Input type="hidden" name="back" value={attempt.back} readOnly />
        <Field label="What needs doing?" htmlFor="line">
          <Input
            id="line"
            name="line"
            defaultValue={attempt.line}
            placeholder="Pay rent tomorrow #home @bills p1"
            autoComplete="off"
            autoFocus
            required
          />
        </Field>
        {attempt.error && <Alert tone="danger">{attempt.error}</Alert>}
        {attempt.parsed && <QuickAddPreview parsed={attempt.parsed} />}
        <div className="flex flex-wrap gap-2">
          {/* The first button is the one Enter presses. */}
          <Button type="submit">Add task</Button>
          <Button type="submit" variant="secondary" name="intent" value="preview">
            Preview
          </Button>
        </div>
      </form>
      <dl className="mt-8 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm text-muted">
        <dt className="font-medium text-fg">#home</dt>
        <dd>Project; a new name adds one.</dd>
        <dt className="font-medium text-fg">@bills</dt>
        <dd>Label; a new name adds one.</dd>
        <dt className="font-medium text-fg">p1 to p4</dt>
        <dd>Priority; p1 is urgent.</dd>
        <dt className="font-medium text-fg">tomorrow</dt>
        <dd>
          Day; also “today”, “next friday”, “2026-12-31” or “every thursday”.{' '}
          {`Today is ${formatDate(today)} in ${timeZone}.`}
        </dd>
        <dt className="font-medium text-fg">!friday</dt>
        <dd>Deadline.</dd>
      </dl>
    </AppFrame>
  )
}
