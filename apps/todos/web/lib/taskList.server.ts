import { redirect } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import type { paths } from './api'
import { todosApi } from './api.server'
import { addDays } from './format'
import { anchor, text } from './forms'
import { listAt } from './lists'
import { fieldsOf } from './taskFields'
import { todayIn } from './today'

type ListQuery = NonNullable<paths['/todos/tasks']['get']['parameters']['query']>

/** What just happened to a task, and how to undo it. */
export interface Notice {
  taskId: string
  message: string
  undo: 'reopen' | 'plan'
  /** The day it was planned for before. */
  due: string
}

const tomorrowOf = (visit: Visit) => addDays(todayIn(visitorTimeZone(visit.request)), 1)

/** The change the address tells of, unless it was undone since. */
async function noticeOf(visit: Visit): Promise<Notice | undefined> {
  const search = new URL(visit.request.url).searchParams
  const done = search.get('done')
  const taskId = done ?? search.get('moved')
  if (!taskId) return undefined
  const path = { id: taskId }
  const { data: task } = await todosApi(visit).GET('/todos/tasks/{id}', { params: { path } })
  if (done && task?.done) {
    return { taskId, message: `Completed “${task.title}”`, undo: 'reopen', due: '' }
  }
  if (!done && task?.dueDate === tomorrowOf(visit)) {
    const due = search.get('from') ?? ''
    return { taskId, message: `Moved “${task.title}” to tomorrow`, undo: 'plan', due }
  }
  return undefined
}

/** Everything a page with a list of tasks shows. */
export async function loadTaskList(visit: Visit, query: ListQuery) {
  const api = todosApi(visit)
  const timeZone = visitorTimeZone(visit.request)
  const today = todayIn(timeZone)
  const [tasks, projects, labels, notice] = await Promise.all([
    api.GET('/todos/tasks', { params: { query: { ...query, today } } }),
    api.GET('/todos/projects'),
    api.GET('/todos/labels'),
    noticeOf(visit)
  ])
  return {
    tasks: answered(visit, tasks),
    projects: answered(visit, projects),
    labels: answered(visit, labels),
    notice,
    today,
    timeZone
  }
}

export type TaskListData = Awaited<ReturnType<typeof loadTaskList>>

type Tagged = { id?: string }

/** The open tasks of one project or label, with its name. */
export async function loadTagList(visit: Visit, kind: 'project' | 'label', { id }: Tagged) {
  const api = todosApi(visit)
  const tags = answered(
    visit,
    await (kind === 'project' ? api.GET('/todos/projects') : api.GET('/todos/labels'))
  )
  const tag = tags.find((t) => t.id === id)
  if (!tag) throw new Response(null, { status: 404 })
  const query = kind === 'project' ? { projectId: tag.id } : { labelId: tag.id }
  return { name: tag.name, list: await loadTaskList(visit, query) }
}

/** Plans a task for another day, or none; tells which day it was before. */
async function plan(visit: Visit, id: string, dueDate: string): Promise<string> {
  const api = todosApi(visit)
  const path = { id }
  const task = answered(visit, await api.GET('/todos/tasks/{id}', { params: { path } }))
  const body = { ...fieldsOf(task), dueDate: dueDate || undefined }
  accepted(visit, await api.PUT('/todos/tasks/{id}', { params: { path }, body }))
  return task.dueDate ?? ''
}

/** Handles the buttons in a list of tasks, and goes back to the same place in it. */
export async function changeTask(visit: Visit) {
  const form = await visit.request.formData()
  const list = listAt(new URL(visit.request.url).pathname).href
  const back = (change: Record<string, string> = {}) => {
    const search = new URLSearchParams(change).toString()
    return redirect(`${list}${search && `?${search}`}${anchor(form)}`)
  }
  const id = text(form, 'id')
  const setDone = async (done: boolean) => {
    const params = { path: { id } }
    accepted(visit, await todosApi(visit).PUT('/todos/tasks/{id}/done', { params, body: { done } }))
  }

  switch (text(form, 'intent')) {
    case 'complete':
      await setDone(true)
      return back({ done: id })
    case 'reopen':
      await setDone(false)
      return back()
    case 'tomorrow':
      return back({ moved: id, from: await plan(visit, id, tomorrowOf(visit)) })
    case 'plan':
      await plan(visit, id, text(form, 'due'))
      return back()
    default:
      throw new Response(null, { status: 400 })
  }
}
