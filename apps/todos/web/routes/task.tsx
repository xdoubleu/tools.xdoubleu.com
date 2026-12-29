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
import { PageHeader } from '@/components/ui/page-header'
import { todos } from '../app'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Comments } from '../components/Comments'
import { Subtasks } from '../components/Subtasks'
import { TaskForm } from '../components/TaskForm'
import { todosApi, type Schemas } from '../lib/api.server'
import { anchor, text } from '../lib/forms'
import { listAt } from '../lib/lists'
import { changeSubtask } from '../lib/subtasks.server'
import { fieldsOf, readTaskFields } from '../lib/taskFields'

const listOf = (request: Request) => listAt(new URL(request.url).searchParams.get('from') ?? '')

interface Attempt {
  fields?: Schemas['TaskFields']
  error?: string
  commentBody?: string
  commentError?: string
}

export async function loader(visit: LoaderFunctionArgs) {
  const api = todosApi(visit)
  const path = { id: visit.params.id ?? '' }
  const [taskAnswer, projects, labels, comments] = await Promise.all([
    api.GET('/todos/tasks/{id}', { params: { path } }),
    api.GET('/todos/projects'),
    api.GET('/todos/labels'),
    api.GET('/todos/tasks/{id}/comments', { params: { path } })
  ])
  const task = answered(visit, taskAnswer)
  const sections = task.projectId
    ? answered(
        visit,
        await api.GET('/todos/sections', { params: { query: { projectId: task.projectId } } })
      )
    : []
  return {
    task,
    projects: answered(visit, projects),
    labels: answered(visit, labels),
    comments: answered(visit, comments),
    sections,
    list: listOf(visit.request),
    timeZone: visitorTimeZone(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const id = visit.params.id ?? ''
  const params = { path: { id } }
  const list = listOf(visit.request).href
  const intent = text(form, 'intent')
  const { pathname, search } = new URL(visit.request.url)
  const backToPage = () => redirect(`${pathname}${search}${anchor(form)}`)

  if (intent === 'delete') {
    accepted(visit, await todosApi(visit).DELETE('/todos/tasks/{id}', { params }))
    return redirect(list)
  }
  if (intent === 'add-comment') {
    const body = text(form, 'body')
    if (!body) return data<Attempt>({ commentBody: body, commentError: 'Write a comment.' }, 400)
    const answer = await todosApi(visit).POST('/todos/tasks/{id}/comments', {
      params,
      body: { body }
    })
    if (answer.response.status === 422) {
      return data<Attempt>(
        { commentBody: body, commentError: 'Could not add the comment. Try a shorter one.' },
        400
      )
    }
    accepted(visit, answer)
    return backToPage()
  }
  if (intent) {
    await changeSubtask(visit, id, form)
    return backToPage()
  }

  const fields = readTaskFields(form)
  const answer = await todosApi(visit).PUT('/todos/tasks/{id}', { params, body: fields })
  if (answer.response.status === 422) {
    const error = fields.title
      ? 'Could not save the task. Check what “Repeats” says.'
      : 'Give the task a title.'
    return data<Attempt>({ fields, error }, 400)
  }
  accepted(visit, answer)
  return redirect(`${list}#task-${id}`)
}

export default function TaskPage() {
  const { task, projects, labels, list, sections, comments, timeZone } =
    useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()

  return (
    <AppFrame app={todos}>
      <title>{task.title}</title>
      <PageHeader
        title={task.title}
        description={`#${task.number}`}
        breadcrumb={[list, { label: 'Task' }]}
      />
      <div className="space-y-10">
        <Subtasks subtasks={task.subtasks} />
        <TaskForm
          fields={refused?.fields ?? fieldsOf(task)}
          projects={projects}
          labels={labels}
          sections={sections}
          error={refused?.error}
        />
        <Comments
          comments={comments}
          timeZone={timeZone}
          error={refused?.commentError}
          draft={refused?.commentBody}
        />
        <ConfirmDelete what="task" note="The task and its subtasks are removed for good." />
      </div>
    </AppFrame>
  )
}
