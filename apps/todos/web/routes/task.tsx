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
import { PageHeader } from '@/components/ui/page-header'
import { todos } from '../app'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Subtasks } from '../components/Subtasks'
import { TaskForm } from '../components/TaskForm'
import { todosApi } from '../lib/api.server'
import { anchor, text } from '../lib/forms'
import { listAt } from '../lib/lists'
import { changeSubtask } from '../lib/subtasks.server'
import { fieldsOf, readTaskFields } from '../lib/taskFields'

const listOf = (request: Request) => listAt(new URL(request.url).searchParams.get('from') ?? '')

export async function loader(visit: LoaderFunctionArgs) {
  const api = todosApi(visit)
  const path = { id: visit.params.id ?? '' }
  const [task, projects, labels] = await Promise.all([
    api.GET('/todos/tasks/{id}', { params: { path } }),
    api.GET('/todos/projects'),
    api.GET('/todos/labels')
  ])
  return {
    task: answered(visit, task),
    projects: answered(visit, projects),
    labels: answered(visit, labels),
    list: listOf(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const id = visit.params.id ?? ''
  const params = { path: { id } }
  const list = listOf(visit.request).href
  const intent = text(form, 'intent')

  if (intent === 'delete') {
    accepted(visit, await todosApi(visit).DELETE('/todos/tasks/{id}', { params }))
    return redirect(list)
  }
  if (intent) {
    await changeSubtask(visit, id, form)
    const { pathname, search } = new URL(visit.request.url)
    return redirect(`${pathname}${search}${anchor(form)}`)
  }

  const fields = readTaskFields(form)
  const answer = await todosApi(visit).PUT('/todos/tasks/{id}', { params, body: fields })
  if (answer.response.status === 422) {
    const error = fields.title
      ? 'Could not save the task. Check what “Repeats” says.'
      : 'Give the task a title.'
    return data({ fields, error }, 400)
  }
  accepted(visit, answer)
  return redirect(`${list}#task-${id}`)
}

export default function TaskPage() {
  const { task, projects, labels, list } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()

  return (
    <AppFrame app={todos}>
      <title>{task.title}</title>
      <PageHeader title={task.title} breadcrumb={[list, { label: 'Task' }]} />
      <div className="space-y-10">
        <Subtasks subtasks={task.subtasks} />
        <TaskForm
          fields={refused?.fields ?? fieldsOf(task)}
          projects={projects}
          labels={labels}
          error={refused?.error}
        />
        <ConfirmDelete what="task" note="The task and its subtasks are removed for good." />
      </div>
    </AppFrame>
  )
}
