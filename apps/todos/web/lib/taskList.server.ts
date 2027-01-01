import { data, redirect } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import type { paths } from './api'
import { todosApi } from './api.server'
import { addDays } from './format'
import { anchor, text } from './forms'
import { listAt } from './lists'
import { addQuickTask } from './quickAdd.server'
import { fieldsOf } from './taskFields'
import { todayIn } from './today'

type ListQuery = NonNullable<paths['/tasks']['get']['parameters']['query']>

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
  const { data: task } = await todosApi(visit).GET('/tasks/{id}', { params: { path } })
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
    api.GET('/tasks', { params: { query: { ...query, today } } }),
    api.GET('/projects'),
    api.GET('/labels'),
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
    await (kind === 'project' ? api.GET('/projects') : api.GET('/labels'))
  )
  const tag = tags.find((t) => t.id === id)
  if (!tag) throw new Response(null, { status: 404 })
  const query = kind === 'project' ? { projectId: tag.id } : { labelId: tag.id }
  const [list, sections] = await Promise.all([
    loadTaskList(visit, query),
    kind === 'project'
      ? api.GET('/sections', { params: { query: { projectId: tag.id } } })
      : Promise.resolve(undefined)
  ])
  return {
    name: tag.name,
    list,
    sections: sections ? answered(visit, sections) : []
  }
}

/** Plans a task for another day, or none; tells which day it was before. */
async function plan(visit: Visit, id: string, dueDate: string): Promise<string> {
  const api = todosApi(visit)
  const path = { id }
  const task = answered(visit, await api.GET('/tasks/{id}', { params: { path } }))
  const body = { ...fieldsOf(task), dueDate: dueDate || undefined }
  accepted(visit, await api.PUT('/tasks/{id}', { params: { path }, body }))
  return task.dueDate ?? ''
}

/** Handles the buttons in a list of tasks, and goes back to the same place in it. */
export async function changeTask(visit: Visit, given?: FormData) {
  const form = given ?? (await visit.request.formData())
  const url = new URL(visit.request.url)
  const list = listAt(url.pathname).href
  const view = url.searchParams.get('view') === 'board' ? 'board' : ''
  const back = (change: Record<string, string> = {}) => {
    const params = new URLSearchParams()
    if (view) params.set('view', view)
    for (const [name, value] of Object.entries(change)) params.set(name, value)
    const search = params.toString()
    return redirect(`${list}${search && `?${search}`}${anchor(form)}`)
  }
  const intent = text(form, 'intent')
  if (intent === 'quick-add') {
    const line = text(form, 'line')
    const refused = (error: string) => data({ line, error }, 400)
    if (!line) return refused('Write what needs doing.')
    const error = await addQuickTask(visit, line)
    return error ? refused(error) : back()
  }
  const id = text(form, 'id')
  const taskPath = { path: { id } }
  const setDone = async (done: boolean) => {
    accepted(
      visit,
      await todosApi(visit).PUT('/tasks/{id}/done', { params: taskPath, body: { done } })
    )
  }

  switch (intent) {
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
    case 'section': {
      const api = todosApi(visit)
      const task = answered(visit, await api.GET('/tasks/{id}', { params: taskPath }))
      const sectionId = text(form, 'section') || undefined
      accepted(
        visit,
        await api.PUT('/tasks/{id}', {
          params: taskPath,
          body: { ...fieldsOf(task), sectionId }
        })
      )
      return back()
    }
    default:
      throw new Response(null, { status: 400 })
  }
}
